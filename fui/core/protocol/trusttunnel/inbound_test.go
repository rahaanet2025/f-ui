package trusttunnel

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/netip"
	"testing"
	"time"

	tt "github.com/alireza0/s-ui/core/protocol/trusttunnel/tt"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// echoRouter sends every connection back to itself and remembers which user
// it was routed for.
type echoRouter struct{ users chan string }

func (r echoRouter) RouteConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	return nil
}

func (r echoRouter) RoutePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	return nil
}

func (r echoRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.users <- metadata.User
	go func() {
		_, err := io.Copy(conn, conn)
		conn.Close()
		onClose(err)
	}()
}

func (r echoRouter) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	conn.Close()
	onClose(nil)
}

func selfSigned(t *testing.T, name string) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: name},
		DNSNames:     []string{name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return uint16(l.Addr().(*net.TCPAddr).Port)
}

func TestNeedsTLS(t *testing.T) {
	_, err := NewInbound(context.Background(), nil, log.NewNOPFactory().Logger(), "tt", InboundOptions{})
	if err == nil {
		t.Fatal("an inbound without TLS was accepted")
	}
}

// TestRoundTrip runs the inbound and connects with the TrustTunnel client,
// over HTTP/2 and over HTTP/3, with the right password and a wrong one.
func TestRoundTrip(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logger := log.NewNOPFactory().Logger()
	certPEM, keyPEM := selfSigned(t, "tt.test")
	port := freePort(t)
	listen := badoption.Addr(netip.MustParseAddr("127.0.0.1"))
	options := InboundOptions{
		ListenOptions: option.ListenOptions{Listen: &listen, ListenPort: port},
		Users:         []auth.User{{Username: "ali", Password: "right"}, {Username: "", Password: "skipped"}},
		InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{TLS: &option.InboundTLSOptions{
			Enabled:     true,
			ServerName:  "tt.test",
			Certificate: badoption.Listable[string]{certPEM},
			Key:         badoption.Listable[string]{keyPEM},
		}},
	}
	in, err := NewInbound(ctx, nil, logger, "tt-in", options)
	if err != nil {
		t.Fatal(err)
	}
	router := echoRouter{users: make(chan string, 8)}
	inbound := in.(*Inbound)
	inbound.router = router
	scope := adapter.NewScope(ctx, logger)
	if err := inbound.Start(adapter.StartStateStart, scope); err != nil {
		t.Fatal(err)
	}
	defer inbound.Close()

	for _, quic := range []bool{false, true} {
		name := "http2"
		if quic {
			name = "http3"
		}
		t.Run(name, func(t *testing.T) {
			dial := func(password string) (net.Conn, error) {
				tlsConfig, err := tls.NewClient(ctx, logger, "tt.test", option.OutboundTLSOptions{
					Enabled: true, ServerName: "tt.test", Insecure: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				client, err := tt.NewClient(tt.ClientOptions{
					Ctx:       ctx,
					Detour:    N.SystemDialer,
					Server:    M.ParseSocksaddrHostPort("127.0.0.1", port),
					Auth:      auth.User{Username: "ali", Password: password},
					TLSConfig: tlsConfig,
					QUIC:      quic,
				})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { client.Close() })
				dialCtx, dialCancel := context.WithTimeout(ctx, 10*time.Second)
				defer dialCancel()
				return client.Dial(dialCtx, M.ParseSocksaddrHostPort("example.com", 80))
			}

			conn, err := dial("right")
			if err != nil {
				t.Fatal(err)
			}
			conn.SetDeadline(time.Now().Add(10 * time.Second))
			if _, err := conn.Write([]byte("hello")); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, 5)
			if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hello" {
				t.Fatalf("echo = %q, %v", got, err)
			}
			conn.Close()
			select {
			case user := <-router.users:
				if user != "ali" {
					t.Errorf("routed for user %q, want ali", user)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the connection was not routed")
			}

			conn, err = dial("wrong")
			if err == nil {
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				conn.Write([]byte("hello"))
				_, err = io.ReadFull(conn, got)
				conn.Close()
			}
			if err == nil {
				t.Fatal("a wrong password got through")
			}
		})
	}
}
