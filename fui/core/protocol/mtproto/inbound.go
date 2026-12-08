// Package mtproto runs a Telegram proxy (MTProto with fake TLS) inside
// F-UI's sing-box core.
//
// The proxy itself is mtg v2 (github.com/9seconds/mtg, MIT): fake TLS only,
// replay protection, TLS dynamic record sizing and traffic shaped after a real
// website, and anything that is not a Telegram client -- a browser, a scanner,
// a censor's probe -- handed over to a real website. mtg serves one secret per
// proxy; this inbound gives every client its own secret, finds whose secret a
// ClientHello was made with, and passes the connection to that client's mtg
// instance. The connections mtg opens to Telegram go through sing-box's router
// under the client's name, so routing rules apply and traffic is counted per
// client like any other protocol.
package mtproto

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/9seconds/mtg/v2/antireplay"
	"github.com/9seconds/mtg/v2/essentials"
	"github.com/9seconds/mtg/v2/events"
	"github.com/9seconds/mtg/v2/ipblocklist"
	mtglogger "github.com/9seconds/mtg/v2/logger"
	"github.com/9seconds/mtg/v2/mtglib"
	mtgnet "github.com/9seconds/mtg/v2/network/v2"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const TypeMTProto = "mtproto"

// User is one client: its name, for routing and traffic counting, and its
// 16-byte secret in hex.
type User struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

type InboundOptions struct {
	option.ListenOptions
	Users []User `json:"users,omitempty"`
	// Domain is the website the proxy poses as: the SNI in every client's
	// fake TLS handshake, and the site visitors who are not Telegram see.
	Domain string `json:"domain"`
	// FrontingHost and FrontingPort are where that site is reached. Empty
	// means Domain itself on port 443. Point them at a web server on this
	// machine when Domain resolves to this server, which is the setup that
	// is hardest to tell from a real website.
	FrontingHost string `json:"fronting_host,omitempty"`
	FrontingPort uint16 `json:"fronting_port,omitempty"`
	// PreferIP chooses how Telegram is reached: prefer-ipv4 (default),
	// prefer-ipv6, only-ipv4 or only-ipv6.
	PreferIP string `json:"prefer_ip,omitempty"`
	// DoppelgangerURLs are pages of the posed-as site that mtg fetches now and
	// then to shape its traffic like that site's. Empty uses mtg's built-in
	// statistics.
	DoppelgangerURLs []string `json:"doppelganger_urls,omitempty"`
	// DisableDRS turns off TLS dynamic record sizing, which real web servers
	// do and mtg imitates.
	DisableDRS bool `json:"disable_drs,omitempty"`
	// TolerateTimeSkew is how far, in seconds, a client's clock may be off.
	TolerateTimeSkew int `json:"tolerate_time_skew,omitempty"`
}

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[InboundOptions](registry, TypeMTProto, NewInbound)
}

type userProxy struct {
	name  string
	key   [mtglib.SecretKeyLength]byte
	proxy *mtglib.Proxy
}

type Inbound struct {
	inbound.Adapter
	ctx      context.Context
	router   adapter.ConnectionRouterEx
	logger   logger.ContextLogger
	listener *listener.Listener

	users    []*userProxy
	fallback *mtglib.Proxy
	timeout  time.Duration
	closed   sync.Once
}

// ParseSecret reads a client's secret: 32 hex digits, or a whole ee secret
// (ee, the key, then the domain in hex).
func ParseSecret(s string) ([mtglib.SecretKeyLength]byte, error) {
	var key [mtglib.SecretKeyLength]byte
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "ee") && len(s) > 2*mtglib.SecretKeyLength+2 {
		s = s[2 : 2+2*mtglib.SecretKeyLength]
	}
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != mtglib.SecretKeyLength {
		return key, E.New("mtproto: a secret is 32 hex digits")
	}
	copy(key[:], raw)
	return key, nil
}

func NewInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options InboundOptions) (adapter.Inbound, error) {
	domain := strings.ToLower(strings.TrimSpace(options.Domain))
	if domain == "" {
		return nil, E.New("mtproto: a domain is required")
	}
	preferIP := options.PreferIP
	switch preferIP {
	case "":
		preferIP = "prefer-ipv4"
	case "prefer-ipv4", "prefer-ipv6", "only-ipv4", "only-ipv6":
	default:
		return nil, E.New("mtproto: unknown prefer_ip ", preferIP)
	}
	skew := mtglib.DefaultTolerateTimeSkewness
	if options.TolerateTimeSkew > 0 {
		skew = time.Duration(options.TolerateTimeSkew) * time.Second
	}

	// Lookups and the occasional HTTP fetch (doppelganger, fronting) use
	// mtg's own network; connections to Telegram go through sing-box.
	base := mtgnet.New(nil, "", 0, 0, 0, net.KeepAliveConfig{Enable: true})
	mtgLog := mtglogger.NewNoopLogger()
	shared := struct {
		replay    mtglib.AntiReplayCache
		blocklist mtglib.IPBlocklist
		events    mtglib.EventStream
	}{
		replay:    antireplay.NewStableBloomFilter(antireplay.DefaultStableBloomFilterMaxSize, antireplay.DefaultStableBloomFilterErrorRate),
		blocklist: ipblocklist.NewNoop(),
		events:    events.NewNoopStream(),
	}

	in := &Inbound{
		Adapter: inbound.NewAdapter(TypeMTProto, tag),
		ctx:     ctx,
		router:  router,
		logger:  logger,
		timeout: mtglib.DefaultHandshakeTimeout,
	}

	newProxy := func(key [mtglib.SecretKeyLength]byte, network mtglib.Network, urls []string) (*mtglib.Proxy, error) {
		return mtglib.NewProxy(mtglib.ProxyOpts{
			Secret:               mtglib.Secret{Key: key, Host: domain},
			Network:              network,
			AntiReplayCache:      shared.replay,
			IPBlocklist:          shared.blocklist,
			IPAllowlist:          shared.blocklist,
			EventStream:          shared.events,
			Logger:               mtgLog,
			Concurrency:          64,
			PreferIP:             preferIP,
			DomainFrontingPort:   uint(options.FrontingPort),
			DomainFrontingHost:   strings.TrimSpace(options.FrontingHost),
			TolerateTimeSkewness: skew,
			DoppelGangerURLs:     urls,
			DoppelGangerPerRaid:  2,
			DoppelGangerEach:     12 * time.Hour,
			DoppelGangerDRS:      !options.DisableDRS,
		})
	}

	seen := map[[mtglib.SecretKeyLength]byte]string{}
	for i, user := range options.Users {
		key, err := ParseSecret(user.Secret)
		if err != nil {
			in.Close()
			return nil, E.Cause(err, "user ", user.Name)
		}
		if other, dup := seen[key]; dup {
			in.Close()
			return nil, E.New("mtproto: ", user.Name, " and ", other, " have the same secret")
		}
		seen[key] = user.Name
		// Only one client's instance studies the site; the rest use mtg's
		// built-in statistics instead of each fetching the same pages.
		var urls []string
		if i == 0 {
			urls = options.DoppelgangerURLs
		}
		proxy, err := newProxy(key, &routedNetwork{Network: base, inbound: in, user: user.Name}, urls)
		if err != nil {
			in.Close()
			return nil, E.Cause(err, "mtproto")
		}
		in.users = append(in.users, &userProxy{name: user.Name, key: key, proxy: proxy})
	}

	// Connections no client's secret opens go to the website: an instance
	// with a secret nobody has does exactly that.
	fallback, err := newProxy(mtglib.GenerateSecret(domain).Key, base, nil)
	if err != nil {
		in.Close()
		return nil, E.Cause(err, "mtproto")
	}
	in.fallback = fallback

	in.listener = listener.New(listener.Options{
		Context:           ctx,
		Logger:            logger,
		Network:           []string{N.NetworkTCP},
		Listen:            options.ListenOptions,
		ConnectionHandler: in,
	})
	return in, nil
}

func (h *Inbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	if err := h.listener.Start(); err != nil {
		return err
	}
	scope.Add(h.Close)
	return nil
}

func (h *Inbound) Close() error {
	h.closed.Do(func() {
		if h.listener != nil {
			h.listener.Close()
		}
		var wg sync.WaitGroup
		for _, u := range h.users {
			wg.Add(1)
			go func(p *mtglib.Proxy) { defer wg.Done(); p.Shutdown() }(u.proxy)
		}
		if h.fallback != nil {
			wg.Add(1)
			go func() { defer wg.Done(); h.fallback.Shutdown() }()
		}
		wg.Wait()
	})
	return nil
}

func (h *Inbound) NewConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	defer func() {
		if onClose != nil {
			onClose(nil)
		}
	}()
	_ = conn.SetReadDeadline(time.Now().Add(h.timeout))
	raw, hello, err := readHello(conn)
	_ = conn.SetReadDeadline(time.Time{})
	replay := &replayConn{Conn: conn, reader: io.MultiReader(bytes.NewReader(raw), conn)}
	if err != nil {
		// Not a ClientHello: the website answers whatever it was.
		h.fallback.ServeConn(replay)
		return
	}
	if user := h.match(hello); user != nil {
		h.logger.InfoContext(ctx, "[", user.name, "] inbound connection from ", metadata.Source)
		user.proxy.ServeConn(replay)
		return
	}
	h.fallback.ServeConn(replay)
}

// match finds the client whose secret signed this ClientHello, given as one
// record. In fake TLS the client random is an HMAC-SHA256 of that record
// (with the random zeroed) under the secret, XORed with a timestamp in its
// last four bytes; mtg checks the timestamp and replays after this.
func (h *Inbound) match(record []byte) *userProxy {
	const randomOffset = 11 // record header 5, handshake header 4, version 2
	const randomLen = 32
	if len(record) < randomOffset+randomLen || record[0] != 0x16 || record[5] != 0x01 {
		return nil
	}
	random := record[randomOffset : randomOffset+randomLen]
	var zero [randomLen]byte
	for _, u := range h.users {
		mac := hmac.New(sha256.New, u.key[:])
		mac.Write(record[:randomOffset])
		mac.Write(zero[:])
		mac.Write(record[randomOffset+randomLen:])
		sum := mac.Sum(nil)
		for i := 0; i < randomLen-4; i++ {
			sum[i] ^= random[i]
		}
		if subtle.ConstantTimeCompare(sum[:randomLen-4], zero[:randomLen-4]) == 1 {
			return u
		}
	}
	return nil
}

// readHello reads a ClientHello, which may come split over several TLS
// records, as newer Telegram clients do. raw is every byte read, returned
// even on error so the connection can be handed on intact; hello is the
// ClientHello as one record, the form the fake-TLS signature is made over.
func readHello(conn net.Conn) (raw []byte, hello []byte, err error) {
	var handshake []byte
	need := -1
	for need < 0 || len(handshake) < need {
		header := make([]byte, 5)
		n, err := io.ReadFull(conn, header)
		raw = append(raw, header[:n]...)
		if err != nil {
			return raw, nil, err
		}
		if header[0] != 0x16 || header[1] != 3 || header[2] != 1 {
			return raw, nil, errors.New("not a TLS ClientHello")
		}
		length := int(header[3])<<8 | int(header[4])
		if length == 0 || length > 1<<14 {
			return raw, nil, errors.New("bad TLS record length")
		}
		payload := make([]byte, length)
		n, err = io.ReadFull(conn, payload)
		raw = append(raw, payload[:n]...)
		if err != nil {
			return raw, nil, err
		}
		handshake = append(handshake, payload...)
		if need < 0 && len(handshake) >= 4 {
			if handshake[0] != 0x01 {
				return raw, nil, errors.New("not a ClientHello")
			}
			need = 4 + (int(handshake[1])<<16 | int(handshake[2])<<8 | int(handshake[3]))
			if need > 1<<16 {
				return raw, nil, errors.New("ClientHello too long")
			}
		}
		if len(raw) > 1<<17 {
			return raw, nil, errors.New("ClientHello too long")
		}
	}
	handshake = handshake[:need]
	hello = append([]byte{0x16, 3, 1, byte(need >> 8), byte(need)}, handshake...)
	return raw, hello, nil
}

// replayConn gives back the bytes already read before the rest of the
// connection.
type replayConn struct {
	net.Conn
	reader io.Reader
}

func (c *replayConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

// RemoteAddr is always a TCP address: mtg logs the client's IP and takes the
// address to be one.
func (c *replayConn) RemoteAddr() net.Addr {
	if addr, ok := c.Conn.RemoteAddr().(*net.TCPAddr); ok {
		return addr
	}
	if remote := c.Conn.RemoteAddr(); remote != nil {
		if addr := M.SocksaddrFromNet(remote); addr.IsIP() {
			return addr.TCPAddr()
		}
	}
	return &net.TCPAddr{IP: net.IPv4zero}
}

func (c *replayConn) CloseRead() error {
	if cr, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return cr.CloseRead()
	}
	return nil
}

func (c *replayConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}

// routedNetwork is the network a client's mtg instance reaches Telegram
// through: each connection is handed to sing-box's router as if the client
// had asked for that Telegram address, under the client's name.
type routedNetwork struct {
	mtglib.Network
	inbound *Inbound
	user    string
}

func (n *routedNetwork) Dial(network, address string) (essentials.Conn, error) {
	return n.DialContext(n.inbound.ctx, network, address)
}

func (n *routedNetwork) DialContext(ctx context.Context, network, address string) (essentials.Conn, error) {
	destination := M.ParseSocksaddr(address)
	if !destination.IsValid() {
		return nil, E.New("mtproto: bad address ", address)
	}
	local, remote := net.Pipe()
	var metadata adapter.InboundContext
	metadata.Inbound = n.inbound.Tag()
	metadata.InboundType = n.inbound.Type()
	metadata.User = n.user
	metadata.Destination = destination
	metadata.Network = N.NetworkTCP
	routeCtx := log.ContextWithNewID(n.inbound.ctx)
	go n.inbound.router.RouteConnectionEx(routeCtx, remote, metadata, func(error) {
		remote.Close()
	})
	return &pipeConn{Conn: local, reader: bufio.NewReaderSize(local, 32*1024)}, nil
}

// pipeConn is the proxy's end of the pipe to the router. A pipe cannot be
// half-closed, so either half closing closes both.
type pipeConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *pipeConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
func (c *pipeConn) CloseRead() error           { return c.Conn.Close() }
func (c *pipeConn) CloseWrite() error          { return c.Conn.Close() }
