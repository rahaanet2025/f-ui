package dnstunnel

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/soar"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

const TypeSoar = "soar"

// SoarOptions is a Soar tunnel (github.com/getlantern/soar, Apache-2.0):
// the zone delegated to this server and its Ed25519 key. Clients hold the
// public key, which the panel derives from the private one.
type SoarOptions struct {
	option.ListenOptions
	Domain       string `json:"domain"`
	PrivateKey   string `json:"private_key"`
	AllowPorts   string `json:"allow_ports,omitempty"`
	AllowPrivate bool   `json:"allow_private,omitempty"`
	MaxSessions  int    `json:"max_sessions,omitempty"`
	Fallback     string `json:"fallback,omitempty"`
	// Link-only settings: written into the client link, unused by the server.
	Resolvers string `json:"resolvers,omitempty"`
	Country   string `json:"country,omitempty"`
}

// ParseSoarKey reads a private key written as the base64 32-byte seed that
// soar-server keygen prints, or a whole 64-byte key.
func ParseSoarKey(text string) (ed25519.PrivateKey, error) {
	text = strings.TrimSpace(text)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		raw, err := encoding.DecodeString(text)
		if err != nil {
			continue
		}
		switch len(raw) {
		case ed25519.SeedSize:
			return ed25519.NewKeyFromSeed(raw), nil
		case ed25519.PrivateKeySize:
			return ed25519.PrivateKey(raw), nil
		}
	}
	return nil, E.New("soar: the private key must be a base64 32-byte seed")
}

func RegisterSoar(registry *inbound.Registry) {
	inbound.Register[SoarOptions](registry, TypeSoar, NewSoar)
}

type Soar struct {
	inbound.Adapter
	ctx     context.Context
	cancel  context.CancelFunc
	logger  log.ContextLogger
	options SoarOptions
	zone    string
	addr    string
	key     ed25519.PrivateKey
	egress  *egress
	conn    *virtualConn
	shared  *shared
	done    chan struct{}
}

func NewSoar(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options SoarOptions) (adapter.Inbound, error) {
	zone := normalizeZone(options.Domain)
	if zone == "" {
		return nil, E.New("soar: a tunnel domain is required")
	}
	key, err := ParseSoarKey(options.PrivateKey)
	if err != nil {
		return nil, err
	}
	h := &Soar{
		Adapter: inbound.NewAdapter(TypeSoar, tag),
		logger:  logger,
		options: options,
		zone:    zone,
		key:     key,
		done:    make(chan struct{}),
	}
	var listen *netip.Addr
	if options.Listen != nil {
		addr := netip.Addr(*options.Listen)
		listen = &addr
	}
	h.addr = listenAddress(listen, options.ListenPort)
	h.ctx, h.cancel = context.WithCancel(ctx)
	h.egress, err = newEgress(h.ctx, router, logger, tag, TypeSoar, options.AllowPrivate, options.AllowPorts)
	if err != nil {
		return nil, E.Cause(err, "soar")
	}
	return h, nil
}

func (h *Soar) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(h.close)
	var err error
	h.shared, err = acquire(h.addr, []string{h.zone}, h, strings.TrimSpace(h.options.Fallback), h.logger)
	if err != nil {
		return E.Cause(err, "soar: listen on ", h.addr)
	}
	h.conn = newVirtualConn(h.shared.udp)
	go func() {
		defer close(h.done)
		err := soar.Serve(h.ctx, h.conn, soar.ServerConfig{
			Zone:        h.zone,
			PrivateKey:  h.key,
			Dial:        h.egress.DialContext,
			MaxSessions: h.options.MaxSessions,
		})
		if err != nil && h.ctx.Err() == nil {
			h.logger.Error("soar stopped: ", err)
		}
	}()
	h.logger.Info("soar serving ", h.zone, " on ", h.addr)
	return nil
}

func (h *Soar) close() error {
	h.cancel()
	if h.conn != nil {
		h.conn.Close()
	}
	if h.shared != nil {
		h.shared.release(h)
		h.shared = nil
		select {
		case <-h.done:
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}

func (h *Soar) handleUDP(query []byte, from *net.UDPAddr, _ func([]byte)) {
	// Soar answers through the virtual connection, which writes to the shared
	// socket; a held query is answered when data arrives.
	if conn := h.conn; conn != nil {
		conn.push(query, from)
	}
}

func (h *Soar) handleTCP(query []byte) []byte {
	conn := h.conn
	if conn == nil {
		return nil
	}
	addr := &tcpReplyAddr{answer: make(chan []byte, 1)}
	conn.push(query, addr)
	select {
	case answer := <-addr.answer:
		return answer
	case <-time.After(10 * time.Second):
		return nil
	case <-h.ctx.Done():
		return nil
	}
}

// virtualConn is the net.PacketConn Soar serves on. Queries arrive from the
// shared listener; answers go out on its UDP socket, or back to the TCP
// stream a query came in on.
type virtualConn struct {
	udp      *net.UDPConn
	queue    chan packet
	closed   chan struct{}
	once     sync.Once
	deadline struct {
		sync.Mutex
		read time.Time
	}
}

type packet struct {
	data []byte
	from net.Addr
}

// tcpReplyAddr stands for a query that came over TCP.
type tcpReplyAddr struct {
	answer chan []byte
}

func (*tcpReplyAddr) Network() string { return "tcp" }
func (*tcpReplyAddr) String() string  { return "tcp-client" }

func newVirtualConn(udp *net.UDPConn) *virtualConn {
	return &virtualConn{udp: udp, queue: make(chan packet, 2048), closed: make(chan struct{})}
}

func (c *virtualConn) push(data []byte, from net.Addr) {
	select {
	case c.queue <- packet{data: data, from: from}:
	case <-c.closed:
	default: // full: drop, the resolver retries
	}
}

func (c *virtualConn) ReadFrom(p []byte) (int, net.Addr, error) {
	c.deadline.Lock()
	deadline := c.deadline.read
	c.deadline.Unlock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case pkt := <-c.queue:
		return copy(p, pkt.data), pkt.from, nil
	case <-c.closed:
		return 0, nil, net.ErrClosed
	case <-timeout:
		return 0, nil, timeoutError{}
	}
}

func (c *virtualConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	switch a := addr.(type) {
	case *tcpReplyAddr:
		select {
		case a.answer <- append([]byte(nil), p...):
		default:
		}
		return len(p), nil
	case *net.UDPAddr:
		return c.udp.WriteToUDP(p, a)
	}
	return 0, E.New("soar: unexpected address ", addr)
}

func (c *virtualConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *virtualConn) LocalAddr() net.Addr { return c.udp.LocalAddr() }

func (c *virtualConn) SetDeadline(t time.Time) error { return c.SetReadDeadline(t) }

func (c *virtualConn) SetReadDeadline(t time.Time) error {
	c.deadline.Lock()
	c.deadline.read = t
	c.deadline.Unlock()
	return nil
}

func (c *virtualConn) SetWriteDeadline(time.Time) error { return nil }

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }
