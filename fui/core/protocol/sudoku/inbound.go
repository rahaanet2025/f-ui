// Package sudoku runs a Sudoku server inside F-UI's sing-box core.
//
// The inbound and the transport under ./transport come from hiddify-sing-box
// (GPL-3.0), which took them from sing-box-extended. Using the same code as
// the Hiddify client keeps both ends of the connection identical: Hiddify's
// Sudoku is only tested against its own implementation.
package sudoku

import (
	"context"
	"net"
	"strings"

	st "github.com/alireza0/s-ui/core/protocol/sudoku/transport"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const TypeSudoku = "sudoku"

// InboundOptions matches hiddify-sing-box's Sudoku inbound, field for field,
// so a config written for one works on the other.
type InboundOptions struct {
	option.ListenOptions
	Key                string   `json:"key"`
	AEADMethod         string   `json:"aead_method,omitempty"`
	PaddingMin         *int     `json:"padding_min,omitempty"`
	PaddingMax         *int     `json:"padding_max,omitempty"`
	TableType          string   `json:"table_type,omitempty"`
	HandshakeTimeout   *int     `json:"handshake_timeout,omitempty"`
	EnablePureDownlink *bool    `json:"enable_pure_downlink,omitempty"`
	CustomTable        string   `json:"custom_table,omitempty"`
	CustomTables       []string `json:"custom_tables,omitempty"`
	DisableHTTPMask    bool     `json:"disable_http_mask,omitempty"`
	HTTPMaskMode       string   `json:"http_mask_mode,omitempty"`
	PathRoot           string   `json:"path_root,omitempty"`
	Fallback           string   `json:"fallback,omitempty"`
}

func RegisterInbound(registry *inbound.Registry) {
	inbound.Register[InboundOptions](registry, TypeSudoku, NewInbound)
}

type Inbound struct {
	inbound.Adapter
	router         adapter.ConnectionRouterEx
	logger         logger.ContextLogger
	listener       *listener.Listener
	protoConf      st.ProtocolConfig
	tunnelSrv      *st.HTTPMaskTunnelServer
	fallback       string
	fallbackDialer N.Dialer
}

func NewInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options InboundOptions) (adapter.Inbound, error) {
	if strings.TrimSpace(options.Key) == "" {
		return nil, E.New("sudoku: a key is required")
	}
	defaultConf := st.DefaultConfig()
	tableType, err := st.NormalizeTableType(options.TableType)
	if err != nil {
		return nil, err
	}
	paddingMin, paddingMax := st.ResolvePadding(options.PaddingMin, options.PaddingMax, defaultConf.PaddingMin, defaultConf.PaddingMax)
	enablePureDownlink := st.DerefBool(options.EnablePureDownlink, defaultConf.EnablePureDownlink)
	handshakeTimeout := st.DerefInt(options.HandshakeTimeout, defaultConf.HandshakeTimeoutSeconds)

	tables, err := st.NewServerTablesWithCustomPatterns(st.ServerAEADSeed(options.Key), tableType, options.CustomTable, options.CustomTables)
	if err != nil {
		return nil, err
	}
	protoConf := st.ProtocolConfig{
		Key:                     options.Key,
		AEADMethod:              defaultConf.AEADMethod,
		PaddingMin:              paddingMin,
		PaddingMax:              paddingMax,
		EnablePureDownlink:      enablePureDownlink,
		HandshakeTimeoutSeconds: handshakeTimeout,
		DisableHTTPMask:         options.DisableHTTPMask,
		HTTPMaskMode:            options.HTTPMaskMode,
		HTTPMaskPathRoot:        strings.TrimSpace(options.PathRoot),
	}
	if len(tables) == 1 {
		protoConf.Table = tables[0]
	} else {
		protoConf.Tables = tables
	}
	if options.AEADMethod != "" {
		protoConf.AEADMethod = options.AEADMethod
	}
	if err := protoConf.Validate(); err != nil {
		return nil, E.Cause(err, "sudoku")
	}
	in := &Inbound{
		Adapter:        inbound.NewAdapter(TypeSudoku, tag),
		router:         router,
		logger:         logger,
		protoConf:      protoConf,
		fallback:       strings.TrimSpace(options.Fallback),
		fallbackDialer: N.SystemDialer,
	}
	if in.fallback != "" {
		in.tunnelSrv = st.NewHTTPMaskTunnelServerWithFallback(&in.protoConf)
	} else {
		in.tunnelSrv = st.NewHTTPMaskTunnelServer(&in.protoConf)
	}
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
	scope.Add(h.listener.Close)
	return nil
}

func (h *Inbound) NewConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	metadata.Inbound = h.Tag()
	metadata.InboundType = h.Type()
	var recorder *recordingConn
	if h.fallback != "" {
		recorder = newRecordingConn(conn)
		conn = recorder
	}
	handshakeConn := conn
	handshakeCfg := &h.protoConf

	if h.tunnelSrv != nil {
		c, cfg, done, err := h.tunnelSrv.WrapConn(conn)
		if err != nil {
			conn.Close()
			return
		}
		if done {
			return
		}
		if c != nil {
			handshakeConn = c
		}
		if cfg != nil {
			handshakeCfg = cfg
		}
	}

	cConn, meta, err := st.ServerHandshake(handshakeConn, handshakeCfg)
	if err != nil {
		h.logger.DebugContext(ctx, "sudoku handshake: ", err)
		if recorder != nil && handshakeConn == conn {
			h.serveFallback(ctx, recorder)
			return
		}
		conn.Close()
		if handshakeConn != conn {
			handshakeConn.Close()
		}
		return
	}
	if recorder != nil {
		recorder.stop()
	}
	session, err := st.ReadServerSession(cConn, meta)
	if err != nil {
		h.logger.DebugContext(ctx, "sudoku session: ", err)
		cConn.Close()
		return
	}

	switch session.Type {
	case st.SessionTypeUoT:
		h.logger.InfoContext(ctx, "inbound packet connection")
		packetConn := st.NewUoTPacketConn(session.Conn)
		h.router.RoutePacketConnectionEx(ctx, bufio.NewPacketConn(packetConn), metadata, onClose)
	case st.SessionTypeMultiplex:
		mux, err := st.AcceptMultiplexServer(session.Conn)
		if err != nil {
			session.Conn.Close()
			return
		}
		defer mux.Close()
		for {
			stream, target, err := mux.AcceptTCP()
			if err != nil {
				return
			}
			go h.routeTCP(ctx, stream, target, metadata)
		}
	default:
		h.routeTCP(ctx, session.Conn, session.Target, metadata)
	}
}

func (h *Inbound) routeTCP(ctx context.Context, conn net.Conn, target string, metadata adapter.InboundContext) {
	metadata.Destination = M.ParseSocksaddr(target)
	h.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	h.router.RouteConnectionEx(ctx, conn, metadata, nil)
}
