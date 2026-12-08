package mtproto

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
)

// fakeHello builds a fake-TLS ClientHello the way Telegram does, signed with
// key, for host.
func fakeHello(key []byte, host string) []byte {
	sni := []byte(host)
	ext := []byte{0x00, 0x00} // server_name
	list := append([]byte{0x00}, byte(len(sni)>>8), byte(len(sni)))
	list = append(list, sni...)
	extData := append([]byte{byte(len(list) >> 8), byte(len(list))}, list...)
	ext = append(ext, byte(len(extData)>>8), byte(len(extData)))
	ext = append(ext, extData...)

	body := []byte{0x03, 0x03}
	body = append(body, make([]byte, 32)...) // random, filled in below
	body = append(body, 32)
	body = append(body, make([]byte, 32)...)                // session id
	body = append(body, 0x00, 0x04, 0x0a, 0x0a, 0x13, 0x01) // GREASE, TLS_AES_128_GCM_SHA256
	body = append(body, 0x01, 0x00)                         // compression
	body = append(body, byte(len(ext)>>8), byte(len(ext)))
	body = append(body, ext...)

	handshake := append([]byte{0x01, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}, body...)
	record := append([]byte{0x16, 0x03, 0x01, byte(len(handshake) >> 8), byte(len(handshake))}, handshake...)

	mac := hmac.New(sha256.New, key)
	mac.Write(record)
	sum := mac.Sum(nil)
	var ts [4]byte
	binary.LittleEndian.PutUint32(ts[:], uint32(time.Now().Unix()))
	for i := 0; i < 4; i++ {
		sum[28+i] ^= ts[i]
	}
	copy(record[11:43], sum)
	return record
}

func testInbound(t *testing.T, frontPort int, secrets map[string]string) *Inbound {
	t.Helper()
	var opts InboundOptions
	opts.Domain = "example.com"
	opts.FrontingHost = "127.0.0.1"
	opts.FrontingPort = uint16(frontPort)
	for name, secret := range secrets {
		opts.Users = append(opts.Users, User{Name: name, Secret: secret})
	}
	in, err := NewInbound(context.Background(), nil, log.NewNOPFactory().Logger(), "mtproto-in", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.(*Inbound).Close() })
	return in.(*Inbound)
}

func TestMatchFindsTheClient(t *testing.T) {
	amy := "00112233445566778899aabbccddeeff"
	bob := "ffeeddccbbaa99887766554433221100"
	in := testInbound(t, 1, map[string]string{"amy": amy, "bob": bob})
	bobKey, _ := hex.DecodeString(bob)
	if u := in.match(fakeHello(bobKey, "example.com")); u == nil || u.name != "bob" {
		t.Fatalf("matched %v, want bob", u)
	}
	other, _ := hex.DecodeString("0123456789abcdef0123456789abcdef")
	if u := in.match(fakeHello(other, "example.com")); u != nil {
		t.Fatalf("a stranger's secret matched %s", u.name)
	}
}

func TestParseSecret(t *testing.T) {
	key, err := ParseSecret("ee00112233445566778899aabbccddeeff" + hex.EncodeToString([]byte("example.com")))
	if err != nil || hex.EncodeToString(key[:]) != "00112233445566778899aabbccddeeff" {
		t.Fatalf("full secret: %x %v", key, err)
	}
	if _, err := ParseSecret("short"); err == nil {
		t.Fatal("bad secret accepted")
	}
	if _, err := NewInbound(context.Background(), nil, log.NewNOPFactory().Logger(), "x", InboundOptions{}); err == nil {
		t.Fatal("an inbound without a domain was accepted")
	}
}

// Anyone without a client's secret -- here a browser, then a ClientHello
// signed with an unknown key -- is handed to the website.
func TestStrangersReachTheWebsite(t *testing.T) {
	site, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	go func() {
		for {
			conn, err := site.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 4096)
				n, _ := c.Read(buf)
				if strings.HasPrefix(string(buf[:n]), "GET ") {
					c.Write([]byte("HTTP/1.0 200 OK\r\n\r\nwebsite"))
				} else {
					c.Write([]byte("tls:" + hex.EncodeToString(buf[:1])))
				}
			}(conn)
		}
	}()
	in := testInbound(t, site.Addr().(*net.TCPAddr).Port, map[string]string{"amy": "00112233445566778899aabbccddeeff"})

	ask := func(payload []byte) string {
		client, server := net.Pipe()
		defer client.Close()
		go in.NewConnection(context.Background(), server, adapter.InboundContext{}, nil)
		client.SetDeadline(time.Now().Add(10 * time.Second))
		if _, err := client.Write(payload); err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(client)
		return string(got)
	}
	if got := ask([]byte("GET / HTTP/1.0\r\nHost: example.com\r\n\r\n")); !strings.Contains(got, "website") {
		t.Errorf("browser got %q", got)
	}
	stranger, _ := hex.DecodeString("0123456789abcdef0123456789abcdef")
	if got := ask(fakeHello(stranger, "example.com")); got != "tls:16" {
		t.Errorf("unknown secret got %q", got)
	}
}

// Newer Telegram clients split the ClientHello over several records; it is
// matched all the same, and every byte read is kept for the hand-over.
func TestSplitHello(t *testing.T) {
	key, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	record := fakeHello(key, "example.com")
	body := record[5:]
	wire := append([]byte{0x16, 3, 1, 0, 40}, body[:40]...)
	wire = append(wire, 0x16, 3, 1, byte((len(body)-40)>>8), byte(len(body)-40))
	wire = append(wire, body[40:]...)

	client, server := net.Pipe()
	go func() { client.Write(append(wire, 'X')) }()
	server.SetDeadline(time.Now().Add(5 * time.Second))
	raw, hello, err := readHello(server)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(wire) || string(hello) != string(record) {
		t.Fatal("split ClientHello not put back together")
	}
	in := testInbound(t, 1, map[string]string{"amy": "00112233445566778899aabbccddeeff"})
	if u := in.match(hello); u == nil || u.name != "amy" {
		t.Fatal("split ClientHello not matched")
	}
}
