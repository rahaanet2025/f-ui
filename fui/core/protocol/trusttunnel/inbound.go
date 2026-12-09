// Package trusttunnel runs a TrustTunnel server inside F-UI's sing-box core.
//
// TrustTunnel (https://trusttunnel.org) carries TCP and UDP inside ordinary
// HTTP/2 or HTTP/3 CONNECT requests with Basic authentication, so on the wire
// a connection is an HTTPS session to the server's own domain.
//
// The inbound follows hiddify-sing-box's (GPL-3.0), which is what the Hiddify
// client is tested against. The protocol itself is Hiddify's branch of
// sing-trusttunnel (GPL-3.0), built in under ./tt by scripts/assemble.sh.
package trusttunnel

import (
	"context"
	"net"

	tt "github.com/alireza0/s-ui/core/protocol/trusttunnel/tt"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/auth"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"golang.org/x/net/http2"
)

const TypeTrustTunnel = "trusttunnel"

// nextProtoH3 is HTTP/3's ALPN name (http3.NextProtoH3), written out so this
// package does not need the QUIC code to build.
const nextProtoH3 = "h3"

// InboundOptions matches hiddify-sing-box's TrustTunnel inbound, plus two
// settings for clients only: the panel reads them when it writes links and
// subscriptions, and the server ignores them.
type InboundOptions struct {
	option.ListenOptions
	Users                 []auth.User        `json:"users,omitempty"`
	QUICCongestionControl string             `json:"quic_congestion_control,omitempty"`
	Network               option.NetworkList `json:"network,omitempty"`
	option.InboundTLSOptionsContainer

	// ClientHTTP3 makes clients connect over HTTP/3 (QUIC) instead of HTTP/2.
	ClientHTTP3 bool `json:"client_http3,omitempty"`
	// ClientAntiDPI turns on the TrustTunnel apps' own anti-DPI (it splits
	// the TLS ClientHello). Only the tt:// link carries it.
	ClientAntiDPI bool `json:"client_anti_dpi,omitempty"`
}

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[InboundOptions](registry, TypeTrustTunnel, NewInbound)
}

type Inbound struct {
	inbound.Adapter
	ctx       context.Context
	logger    log.ContextLogger
	router    adapter.ConnectionRouterEx
	listener  *listener.Listener
	service   *tt.Service
	tlsConfig tls.ServerConfig
	network   []string
}

func NewInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options InboundOptions) (adapter.Inbound, error) {
	// Every TrustTunnel client speaks TLS; without it the server would be
	// plain HTTP/2 that nothing can connect to.
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, E.New("TrustTunnel needs TLS: choose a TLS setting for inbound ", tag)
	}
	network := options.Network.Build()
	var users []auth.User
	for _, user := range options.Users {
		if user.Username != "" && user.Password != "" {
			users = append(users, user)
		}
	}
	if len(users) == 0 {
		// Without users every request is refused, which is what a probe sees
		// anyway; one inbound without clients must not stop the whole core.
		logger.Warn("TrustTunnel inbound ", tag, " has no clients yet")
	}
	in := &Inbound{
		Adapter: inbound.NewAdapter(TypeTrustTunnel, tag),
		ctx:     ctx,
		logger:  logger,
		router:  router,
		listener: listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Listen:  options.ListenOptions,
		}),
		network: network,
	}
	in.service = tt.NewService(tt.ServiceOptions{
		Ctx:                   ctx,
		Logger:                logger,
		Handler:               in,
		QUICCongestionControl: options.QUICCongestionControl,
	})
	tlsConfig, err := tls.NewServer(ctx, logger, common.PtrValueOrDefault(options.TLS))
	if err != nil {
		return nil, err
	}
	in.tlsConfig = tlsConfig
	in.service.UpdateUsers(users)
	return in, nil
}

func (h *Inbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(h.Close)
	if err := h.tlsConfig.Start(); err != nil {
		return E.Cause(err, "start TLS config")
	}
	var (
		tcpListener net.Listener
		udpConn     net.PacketConn
		err         error
	)
	tcp := common.Contains(h.network, N.NetworkTCP)
	udp := common.Contains(h.network, N.NetworkUDP)
	// TrustTunnel clients ask for h2 over TCP and h3 over QUIC. sing-box's TLS
	// server answers every handshake from this config (the copy the HTTP/3
	// server makes is not the one used), so one list names both, as sing-box's
	// naive does, keeping any protocols the TLS setting already lists. Each
	// client gets the one it asks for.
	protos := h.tlsConfig.NextProtos()
	if tcp && !common.Contains(protos, http2.NextProtoTLS) {
		protos = append([]string{http2.NextProtoTLS}, protos...)
	}
	if udp && !common.Contains(protos, nextProtoH3) {
		protos = append(protos, nextProtoH3)
	}
	h.tlsConfig.SetNextProtos(protos)
	if tcp {
		tcpListener, err = h.listener.ListenTCP()
		if err != nil {
			return err
		}
	}
	if udp {
		udpConn, err = h.listener.ListenUDP()
		if err != nil {
			_ = common.Close(tcpListener)
			return err
		}
	}
	if err = h.service.Start(tcpListener, udpConn, h.tlsConfig); err != nil {
		_ = common.Close(tcpListener, udpConn)
		return err
	}
	return nil
}

func (h *Inbound) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	username, _ := auth.UserFromContext[string](ctx)
	metadata := adapter.InboundContext{
		Inbound:     h.Tag(),
		InboundType: h.Type(),
		//nolint:staticcheck
		InboundDetour: h.listener.ListenOptions().Detour,
		Source:        source,
		Destination:   destination,
		User:          username,
	}
	h.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (h *Inbound) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	username, _ := auth.UserFromContext[string](ctx)
	metadata := adapter.InboundContext{
		Inbound:     h.Tag(),
		InboundType: h.Type(),
		//nolint:staticcheck
		InboundDetour: h.listener.ListenOptions().Detour,
		Source:        source,
		Destination:   destination,
		User:          username,
	}
	h.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (h *Inbound) Close() error {
	return common.Close(h.service, h.tlsConfig)
}
