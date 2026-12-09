package mieru

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/uot"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mierucommon "github.com/enfein/mieru/v3/apis/common"
	mieruconstant "github.com/enfein/mieru/v3/apis/constant"
	mierumodel "github.com/enfein/mieru/v3/apis/model"
	mieruserver "github.com/enfein/mieru/v3/apis/server"
	mierutraffic "github.com/enfein/mieru/v3/apis/trafficpattern"
	mierupb "github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	// A failed Accept is retried after a pause that grows up to the maximum,
	// so a listener that keeps failing does not pin a CPU core.
	acceptBackoffInitial = 100 * time.Millisecond
	acceptBackoffMax     = 5 * time.Second
)

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[InboundOptions](registry, TypeMieru, NewInbound)
}

type Inbound struct {
	inbound.Adapter
	ctx    context.Context
	cancel context.CancelFunc
	router adapter.ConnectionRouterEx
	logger log.ContextLogger
	detour string
	// server is nil when the inbound has no users yet: mieru refuses an
	// empty user list, and one inbound without clients must not stop the
	// whole core from starting.
	server mieruserver.Server
	access sync.Mutex
}

func NewInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options InboundOptions) (adapter.Inbound, error) {
	in := &Inbound{
		Adapter: inbound.NewAdapter(TypeMieru, tag),
		router:  uot.NewRouter(router, logger),
		logger:  logger,
		detour:  options.Detour,
	}
	in.ctx, in.cancel = context.WithCancel(ctx)
	if len(options.Users) == 0 {
		logger.Warn("mieru inbound ", tag, " has no clients yet; it starts once a client is added")
		return in, nil
	}
	config, err := buildServerConfig(options)
	if err != nil {
		return nil, E.Cause(err, "mieru")
	}
	server := mieruserver.NewServer()
	if err := server.Store(config); err != nil {
		return nil, E.Cause(err, "mieru: invalid configuration")
	}
	in.server = server
	return in, nil
}

func (h *Inbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(h.close)
	if h.server == nil {
		return nil
	}
	h.access.Lock()
	defer h.access.Unlock()
	if err := h.server.Start(); err != nil {
		return E.Cause(err, "start mieru server")
	}
	go h.acceptLoop()
	return nil
}

func (h *Inbound) close() error {
	h.cancel()
	h.access.Lock()
	defer h.access.Unlock()
	if h.server != nil && h.server.IsRunning() {
		return h.server.Stop()
	}
	return nil
}

func (h *Inbound) acceptLoop() {
	backoff := acceptBackoffInitial
	for {
		conn, request, err := h.server.Accept()
		if err != nil {
			if !h.server.IsRunning() || h.ctx.Err() != nil {
				return
			}
			h.logger.Debug("mieru accept: ", err)
			timer := time.NewTimer(backoff)
			select {
			case <-timer.C:
			case <-h.ctx.Done():
				timer.Stop()
				return
			}
			backoff = min(backoff*2, acceptBackoffMax)
			continue
		}
		backoff = acceptBackoffInitial
		go h.handleConnection(conn, request)
	}
}

func (h *Inbound) handleConnection(conn net.Conn, request *mierumodel.Request) {
	ctx := log.ContextWithNewID(h.ctx)

	// mieru speaks SOCKS5 inside the tunnel: answer the request first.
	resp := &mierumodel.Response{
		Reply:    mieruconstant.Socks5ReplySuccess,
		BindAddr: mierumodel.AddrSpec{IP: net.IPv4zero, Port: 0},
	}
	if err := resp.WriteToSocks5(conn); err != nil {
		conn.Close()
		h.logger.DebugContext(ctx, "mieru: write response: ", err)
		return
	}

	var metadata adapter.InboundContext
	metadata.Inbound = h.Tag()
	metadata.InboundType = h.Type()
	//nolint:staticcheck
	metadata.InboundDetour = h.detour
	if remoteAddr := conn.RemoteAddr(); remoteAddr != nil {
		metadata.Source = M.SocksaddrFromNet(remoteAddr)
	}
	metadata.Destination = socksaddrFromSpec(request.DstAddr)
	if userCtx, ok := conn.(mierucommon.UserContext); ok {
		metadata.User = userCtx.UserName()
	}

	switch request.Command {
	case mieruconstant.Socks5ConnectCmd:
		h.logger.InfoContext(ctx, "[", metadata.User, "] inbound connection to ", metadata.Destination)
		h.router.RouteConnectionEx(ctx, conn, metadata, nil)
	case mieruconstant.Socks5UDPAssociateCmd:
		h.logger.InfoContext(ctx, "[", metadata.User, "] inbound packet connection")
		packetConn := &packetConn{
			PacketConn:  mierucommon.NewPacketOverStreamTunnel(conn),
			destination: metadata.Destination,
		}
		h.router.RoutePacketConnectionEx(ctx, packetConn, metadata, nil)
	default:
		conn.Close()
		h.logger.WarnContext(ctx, "mieru: unsupported command ", request.Command)
	}
}

func socksaddrFromSpec(addr mierumodel.AddrSpec) M.Socksaddr {
	if addr.FQDN != "" {
		return M.Socksaddr{Fqdn: addr.FQDN, Port: uint16(addr.Port)}
	}
	if addr.IP != nil {
		ip, _ := netip.AddrFromSlice(addr.IP)
		return M.Socksaddr{Addr: ip.Unmap(), Port: uint16(addr.Port)}
	}
	return M.Socksaddr{}
}

// packetConn carries UDP inside the mieru stream, each packet framed with a
// SOCKS5 UDP header.
type packetConn struct {
	net.PacketConn
	destination M.Socksaddr
}

var _ N.PacketConn = (*packetConn)(nil)

func (c *packetConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	n, _, err := c.PacketConn.ReadFrom(buffer.FreeBytes())
	if err != nil {
		return M.Socksaddr{}, err
	}
	buffer.Truncate(n)
	if buffer.Len() < 3 {
		return M.Socksaddr{}, io.ErrShortBuffer
	}
	buffer.Advance(3) // RSV and FRAG
	var addr mierumodel.AddrSpec
	if err := addr.ReadFromSocks5(buffer); err != nil {
		return M.Socksaddr{}, err
	}
	return socksaddrFromSpec(addr), nil
}

func (c *packetConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	defer buffer.Release()
	header := buf.NewSize(3 + M.MaxSocksaddrLength)
	defer header.Release()
	common.Must(header.WriteZeroN(3))
	var addr mierumodel.AddrSpec
	if destination.IsFqdn() {
		addr.FQDN = destination.Fqdn
	} else {
		addr.IP = destination.Addr.AsSlice()
	}
	addr.Port = int(destination.Port)
	if err := addr.WriteToSocks5(header); err != nil {
		return err
	}
	packet := buf.NewSize(header.Len() + buffer.Len())
	defer packet.Release()
	common.Must1(packet.Write(header.Bytes()))
	common.Must1(packet.Write(buffer.Bytes()))
	_, err := c.PacketConn.WriteTo(packet.Bytes(), nil)
	return err
}

// Bindings turns the panel's fields into mieru port bindings. It is also used
// for the share link, so the link always lists what the server listens on.
func Bindings(options InboundOptions) []PortBinding {
	if len(options.PortBindings) > 0 {
		return options.PortBindings
	}
	protocol := strings.ToUpper(strings.TrimSpace(options.Protocol))
	if protocol == "" {
		protocol = "TCP"
	}
	var bindings []PortBinding
	if options.ListenPort != 0 {
		bindings = append(bindings, PortBinding{Protocol: protocol, Port: options.ListenPort})
	}
	if pr := strings.TrimSpace(options.PortRange); pr != "" {
		bindings = append(bindings, PortBinding{Protocol: protocol, PortRange: pr})
	}
	return bindings
}

func buildServerConfig(options InboundOptions) (*mieruserver.ServerConfig, error) {
	bindings := Bindings(options)
	if len(bindings) == 0 {
		return nil, E.New("a port is required")
	}
	var portBindings []*mierupb.PortBinding
	for _, b := range bindings {
		protocol := transportProtocol(b.Protocol)
		if protocol == nil {
			return nil, E.New("transport must be TCP or UDP, not ", b.Protocol)
		}
		binding := &mierupb.PortBinding{Protocol: protocol}
		switch {
		case b.Port != 0 && b.PortRange != "":
			return nil, E.New("a binding takes a port or a port range, not both")
		case b.Port != 0:
			binding.Port = proto.Int32(int32(b.Port))
		case b.PortRange != "":
			var begin, end int
			if _, err := fmt.Sscanf(b.PortRange, "%d-%d", &begin, &end); err != nil || begin < 1 || end > 65535 || begin > end {
				return nil, E.New("invalid port range ", b.PortRange)
			}
			binding.PortRange = proto.String(b.PortRange)
		default:
			return nil, E.New("a binding needs a port or a port range")
		}
		portBindings = append(portBindings, binding)
	}
	var users []*mierupb.User
	for _, user := range options.Users {
		if user.Name == "" || user.Password == "" {
			continue
		}
		users = append(users, &mierupb.User{
			Name:     proto.String(user.Name),
			Password: proto.String(user.Password),
		})
	}
	if len(users) == 0 {
		return nil, E.New("no client has a mieru password")
	}
	config := &mierupb.ServerConfig{
		PortBindings: portBindings,
		Users:        users,
		LoggingLevel: mierupb.LoggingLevel_WARN.Enum(),
	}
	if options.Listen != nil {
		if addr := netip.Addr(*options.Listen); addr.IsValid() && !addr.IsUnspecified() {
			config.ListenIPAddress = proto.String(addr.String())
		}
	}
	pattern, err := ParseTrafficPattern(options.TrafficPattern)
	if err != nil {
		return nil, err
	}
	config.TrafficPattern = pattern
	return &mieruserver.ServerConfig{Config: config}, nil
}

// ParseTrafficPattern reads a trafficPattern object written in mieru's own
// JSON and checks it with mieru's rules. Empty means none.
func ParseTrafficPattern(raw []byte) (*mierupb.TrafficPattern, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" || text == "{}" {
		return nil, nil
	}
	pattern := &mierupb.TrafficPattern{}
	if err := protojson.Unmarshal([]byte(text), pattern); err != nil {
		return nil, E.Cause(err, "traffic pattern")
	}
	if err := mierutraffic.Validate(pattern); err != nil {
		return nil, E.Cause(err, "traffic pattern")
	}
	return pattern, nil
}

func transportProtocol(transport string) *mierupb.TransportProtocol {
	switch strings.ToUpper(transport) {
	case "TCP":
		return mierupb.TransportProtocol_TCP.Enum()
	case "UDP":
		return mierupb.TransportProtocol_UDP.Enum()
	}
	return nil
}
