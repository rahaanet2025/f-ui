package dnstunnel

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"

	cotten "cottendns-go/server"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

const TypeCottenDNS = "cottendns"

// CottenOptions is a CottenDNS account: the tunnel domain(s) delegated to
// this server and the AES-256-GCM key. The server side is CottenDNS
// (github.com/WhiteDNS/CottenDNS, MIT), which also serves MasterDnsVPN
// clients, so the Hiddify app connects with a masterdns:// link.
type CottenOptions struct {
	option.ListenOptions
	Domains      []string `json:"domains"`
	Key          string   `json:"key"`
	MaxSessions  int      `json:"max_sessions,omitempty"`
	AllowPorts   string   `json:"allow_ports,omitempty"`
	AllowPrivate bool     `json:"allow_private,omitempty"`
	// Fallback is a DNS server (host:port) that answers queries for any zone
	// no tunnel here serves, such as a standalone MasterDnsVPN moved to a
	// loopback port.
	Fallback string `json:"fallback,omitempty"`
	// Link-only settings: written into the client link, unused by the server.
	Resolvers string `json:"resolvers,omitempty"`
}

func RegisterCottenDNS(registry *inbound.Registry) {
	inbound.Register[CottenOptions](registry, TypeCottenDNS, NewCottenDNS)
}

type CottenDNS struct {
	inbound.Adapter
	ctx     context.Context
	cancel  context.CancelFunc
	logger  log.ContextLogger
	options CottenOptions
	zones   []string
	addr    string
	egress  *egress
	server  atomic.Pointer[cotten.Server]
	shared  *shared
}

func NewCottenDNS(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options CottenOptions) (adapter.Inbound, error) {
	var zones []string
	for _, domain := range options.Domains {
		if zone := normalizeZone(domain); zone != "" {
			zones = append(zones, zone)
		}
	}
	if len(zones) == 0 {
		return nil, E.New("cottendns: a tunnel domain is required")
	}
	if len(zones) > 8 {
		return nil, E.New("cottendns: at most eight domains")
	}
	if len(strings.TrimSpace(options.Key)) < 32 {
		return nil, E.New("cottendns: the key must be at least 32 characters")
	}
	if options.MaxSessions < 0 || options.MaxSessions > 65535 {
		return nil, E.New("cottendns: max sessions must be between 0 and 65535")
	}
	h := &CottenDNS{
		Adapter: inbound.NewAdapter(TypeCottenDNS, tag),
		logger:  logger,
		options: options,
		zones:   zones,
	}
	var listen *netip.Addr
	if options.Listen != nil {
		addr := netip.Addr(*options.Listen)
		listen = &addr
	}
	h.addr = listenAddress(listen, options.ListenPort)
	h.ctx, h.cancel = context.WithCancel(ctx)
	var err error
	h.egress, err = newEgress(h.ctx, router, logger, tag, TypeCottenDNS, options.AllowPrivate, options.AllowPorts)
	if err != nil {
		return nil, E.Cause(err, "cottendns")
	}
	return h, nil
}

func (h *CottenDNS) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(h.close)
	server, err := cotten.New(h.ctx, cotten.Config{
		Domain:            h.zones[0],
		Domains:           h.zones,
		Key:               strings.TrimSpace(h.options.Key),
		DialContext:       h.egress.DialContext,
		ExchangeDNS:       h.egress.ExchangeDNS,
		Allowed:           func() bool { return h.ctx.Err() == nil },
		MaxActiveSessions: h.options.MaxSessions,
	})
	if err != nil {
		return E.Cause(err, "cottendns")
	}
	h.server.Store(server)
	h.shared, err = acquire(h.addr, h.zones, h, strings.TrimSpace(h.options.Fallback), h.logger)
	if err != nil {
		h.server.Store(nil)
		server.Close()
		return E.Cause(err, "cottendns: listen on ", h.addr)
	}
	h.logger.Info("cottendns serving ", strings.Join(h.zones, ", "), " on ", h.addr)
	return nil
}

func (h *CottenDNS) close() error {
	h.cancel()
	if h.shared != nil {
		h.shared.release(h)
		h.shared = nil
	}
	if server := h.server.Swap(nil); server != nil {
		return server.Close()
	}
	return nil
}

func (h *CottenDNS) handleUDP(query []byte, _ *net.UDPAddr, reply func([]byte)) {
	if server := h.server.Load(); server != nil {
		reply(server.HandleDNS(query))
	}
}

func (h *CottenDNS) handleTCP(query []byte) []byte {
	if server := h.server.Load(); server != nil {
		return server.HandleDNSTCP(query)
	}
	return nil
}
