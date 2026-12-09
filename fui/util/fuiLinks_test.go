package util

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"

	mierupb "github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"google.golang.org/protobuf/proto"
)

func TestMieruLink(t *testing.T) {
	inbound := map[string]interface{}{"listen_port": float64(28400), "protocol": "udp", "port_range": "30000-30010", "multiplexing": "high"}
	user := map[string]interface{}{"username": "ali", "password": "p@ss word"}
	addrs := []map[string]interface{}{{"server": "de.example.com", "remark": "ali-mieru"}}
	links := mieruLink(user, inbound, addrs)
	if len(links) != 1 {
		t.Fatalf("links = %v", links)
	}
	u, err := url.Parse(links[0])
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "mierus" || u.Hostname() != "de.example.com" || u.User.Username() != "ali" {
		t.Fatalf("bad link %s", links[0])
	}
	if pw, _ := u.User.Password(); pw != "p@ss word" {
		t.Fatalf("password = %q", pw)
	}
	q := u.Query()
	if got := strings.Join(q["port"], ","); got != "28400,30000-30010" {
		t.Errorf("ports = %s", got)
	}
	if got := strings.Join(q["protocol"], ","); got != "UDP,UDP" {
		t.Errorf("protocols = %s", got)
	}
	if q.Get("multiplexing") != "MULTIPLEXING_HIGH" || q.Get("profile") != "ali-mieru" {
		t.Errorf("query = %v", q)
	}
	if mieruLink(map[string]interface{}{"username": "x"}, inbound, addrs) != nil {
		t.Error("a link without a password")
	}
}

func TestCottenDNSLink(t *testing.T) {
	inbound := map[string]interface{}{"domains": []interface{}{"T.Example.com.", "u.example.com"}, "key": "0123456789abcdef0123456789abcdef"}
	links := cottenDNSLink(inbound, "dns")
	if len(links) != 1 {
		t.Fatal(links)
	}
	u, _ := url.Parse(links[0])
	q := u.Query()
	if u.Scheme != "masterdns" || u.Host != "T.Example.com" || q.Get("encryption") != "aes-256-gcm" || q.Get("resolvers") != "auto" {
		t.Fatalf("bad link %s", links[0])
	}
	if q.Get("domains") != "T.Example.com,u.example.com" {
		t.Errorf("domains = %s", q.Get("domains"))
	}
}

func TestSoarLinkAndKey(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	private := base64.StdEncoding.EncodeToString(seed)
	want := base64.RawURLEncoding.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	if got := SoarPublicKey(private); got != want {
		t.Fatalf("public key %s, want %s", got, want)
	}
	if SoarPublicKey("not a key") != "" {
		t.Fatal("garbage accepted")
	}
	links := soarLink(map[string]interface{}{"domain": "s.example.com", "private_key": private, "resolvers": "8.8.8.8, 1.1.1.1", "country": "IR"}, "soar")
	u, _ := url.Parse(links[0])
	q := u.Query()
	if u.Scheme != "soar" || u.Host != "s.example.com" || q.Get("pk") != want || q.Get("resolvers") != "8.8.8.8,1.1.1.1" || q.Get("country") != "ir" {
		t.Fatalf("bad link %s", links[0])
	}
}

func TestFuiOutAndFix(t *testing.T) {
	out := map[string]interface{}{"type": "cottendns", "tag": "dns", "server": "h", "server_port": 53, "tls": map[string]interface{}{}}
	fuiOut(&out, "cottendns", map[string]interface{}{"domains": []interface{}{"t.example.com"}, "key": "k"})
	if out["type"] != "masterdns" || out["server"] != nil || out["tls"] != nil || out["smart_pool"] != true {
		t.Fatalf("cottendns out = %v", out)
	}
	mieru := map[string]interface{}{"type": "mieru", "server": "h", "server_port": 1}
	fuiOut(&mieru, "mieru", map[string]interface{}{"listen_port": float64(443)})
	b, _ := mieru["portBindings"].([]map[string]interface{})
	if len(b) != 1 || b[0]["port"] != 443 || b[0]["protocol"] != "TCP" || mieru["server_port"] != nil {
		t.Fatalf("mieru out = %v", mieru)
	}
	soar := map[string]interface{}{"type": "soar", "server": "h", "server_port": 53}
	FuiFixOutbound(soar)
	if soar["server"] != nil || soar["server_port"] != nil {
		t.Fatal("soar kept a server")
	}
}

func TestMieruTrafficPattern(t *testing.T) {
	inbound := map[string]interface{}{
		"listen_port": float64(28400),
		"protocol":    "TCP",
		"trafficPattern": map[string]interface{}{
			"seed":       float64(7),
			"nonce":      map[string]interface{}{"type": "NONCE_TYPE_PRINTABLE", "minLen": float64(6), "maxLen": float64(8)},
			"lowEntropy": map[string]interface{}{"mode": "LOW_ENTROPY_MODE_48", "maskRotation": "LOW_ENTROPY_MASK_ROTATE_RIGHT_7"},
		},
	}
	user := map[string]interface{}{"username": "ali", "password": "secret"}
	links := mieruLink(user, inbound, []map[string]interface{}{{"server": "de.example.com", "remark": "m"}})
	if len(links) != 1 {
		t.Fatalf("links = %v", links)
	}
	u, err := url.Parse(links[0])
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(u.Query().Get("traffic-pattern"))
	if err != nil || len(raw) == 0 {
		t.Fatalf("traffic-pattern = %q (%v)", u.Query().Get("traffic-pattern"), err)
	}
	pattern := &mierupb.TrafficPattern{}
	if err := proto.Unmarshal(raw, pattern); err != nil {
		t.Fatal(err)
	}
	if pattern.GetSeed() != 7 || pattern.GetNonce().GetType() != mierupb.NonceType_NONCE_TYPE_PRINTABLE ||
		pattern.GetLowEntropy().GetMode() != mierupb.LowEntropyMode_LOW_ENTROPY_MODE_48 {
		t.Errorf("pattern = %v", pattern)
	}

	// no pattern, or one mieru refuses: no parameter, and the link still works
	for _, tp := range []interface{}{nil, map[string]interface{}{}, map[string]interface{}{"nonce": map[string]interface{}{"maxLen": float64(99)}}} {
		inbound["trafficPattern"] = tp
		links = mieruLink(user, inbound, []map[string]interface{}{{"server": "de.example.com"}})
		if len(links) != 1 || strings.Contains(links[0], "traffic-pattern") {
			t.Errorf("pattern %v gave %v", tp, links)
		}
	}
}
