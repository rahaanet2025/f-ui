package dnstunnel

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
)

// egress sends a tunnel's outgoing connections and DNS lookups through the
// core, so routing rules, outbounds (WARP and so on) and traffic counting
// apply to DNS-tunnel users exactly as to everyone else.
type egress struct {
	ctx          context.Context
	router       adapter.ConnectionRouterEx
	dnsRouter    adapter.DNSRouter
	logger       log.ContextLogger
	tag          string
	inboundType  string
	allowPrivate bool
	ports        map[uint16]bool // nil: every port
}

func newEgress(ctx context.Context, router adapter.ConnectionRouterEx, logger log.ContextLogger, tag, inboundType string, allowPrivate bool, allowPorts string) (*egress, error) {
	e := &egress{
		ctx:          ctx,
		router:       router,
		dnsRouter:    service.FromContext[adapter.DNSRouter](ctx),
		logger:       logger,
		tag:          tag,
		inboundType:  inboundType,
		allowPrivate: allowPrivate,
	}
	allowPorts = strings.TrimSpace(strings.ToLower(allowPorts))
	if allowPorts != "" && allowPorts != "any" && allowPorts != "*" {
		e.ports = map[uint16]bool{}
		for _, part := range strings.FieldsFunc(allowPorts, func(r rune) bool { return r == ',' || r == ' ' }) {
			if begin, end, isRange := strings.Cut(part, "-"); isRange {
				b, err1 := strconv.ParseUint(begin, 10, 16)
				n, err2 := strconv.ParseUint(end, 10, 16)
				if err1 != nil || err2 != nil || b > n {
					return nil, E.New("invalid port range ", part)
				}
				for p := b; p <= n; p++ {
					e.ports[uint16(p)] = true
				}
				continue
			}
			p, err := strconv.ParseUint(part, 10, 16)
			if err != nil {
				return nil, E.New("invalid port ", part)
			}
			e.ports[uint16(p)] = true
		}
	}
	return e, nil
}

// check refuses destinations a tunnel user must not reach: the server's own
// private and loopback addresses (the panel, databases) unless allowed, SMTP,
// and ports outside the allowed list.
func (e *egress) check(destination M.Socksaddr) error {
	if !destination.IsValid() || destination.Port == 0 {
		return E.New("invalid destination")
	}
	if destination.Port == 25 {
		return E.New("port 25 is blocked")
	}
	if e.ports != nil && !e.ports[destination.Port] {
		return E.New("port ", destination.Port, " is not allowed")
	}
	if e.allowPrivate {
		return nil
	}
	if destination.IsFqdn() {
		host := strings.TrimSuffix(strings.ToLower(destination.Fqdn), ".")
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return E.New("local destination")
		}
		return nil
	}
	if !isPublic(destination.Addr) {
		return E.New("private destination ", destination.Addr)
	}
	return nil
}

func isPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsValid() && !addr.IsLoopback() && !addr.IsPrivate() && !addr.IsUnspecified() &&
		!addr.IsLinkLocalUnicast() && !addr.IsLinkLocalMulticast() && !addr.IsMulticast() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(addr)
}

// DialContext opens a TCP stream to address through the core's router. UDP
// goes straight out: the tunnels carry it rarely, and only for DNS-like use.
func (e *egress) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	destination := M.ParseSocksaddr(address)
	if err := e.check(destination); err != nil {
		return nil, err
	}
	if N.NetworkName(network) == N.NetworkUDP {
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		return dialer.DialContext(ctx, network, address)
	}
	local, remote := net.Pipe()
	var metadata adapter.InboundContext
	metadata.Inbound = e.tag
	metadata.InboundType = e.inboundType
	metadata.Network = N.NetworkTCP
	metadata.Destination = destination
	routeCtx := log.ContextWithNewID(e.ctx)
	e.logger.InfoContext(routeCtx, "inbound connection to ", destination)
	go e.router.RouteConnectionEx(routeCtx, remote, metadata, nil)
	return local, nil
}

// ExchangeDNS answers a DNS query a tunnel user sent, with the core's DNS.
func (e *egress) ExchangeDNS(ctx context.Context, raw []byte) ([]byte, error) {
	if e.dnsRouter == nil {
		return nil, E.New("no DNS router")
	}
	var message dns.Msg
	if err := message.Unpack(raw); err != nil {
		return nil, err
	}
	response, err := e.dnsRouter.Exchange(ctx, &message, adapter.DNSQueryOptions{})
	if err != nil {
		return nil, err
	}
	return response.Pack()
}

// listenAddress is where the shared DNS listener for an inbound binds.
func listenAddress(listen *netip.Addr, port uint16) string {
	if port == 0 {
		port = 53
	}
	host := ""
	if listen != nil && listen.IsValid() && !listen.IsUnspecified() {
		host = listen.String()
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}
