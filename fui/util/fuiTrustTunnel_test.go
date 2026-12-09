package util

import (
	"testing"

	"github.com/alireza0/s-ui/core/protocol/trusttunnel/tt/tturl"
)

func TestTrustTunnelLink(t *testing.T) {
	inbound := map[string]interface{}{"listen_port": float64(443), "client_anti_dpi": true}
	user := map[string]interface{}{"username": "ali", "password": "s3cret"}
	addrs := []map[string]interface{}{
		{"server": "203.0.113.7", "server_port": float64(443), "remark": "ali-tt",
			"tls": map[string]interface{}{"server_name": "vpn.example.com"}},
		{"server": "cdn.example.com", "server_port": float64(8443), "remark": "ali-tt2",
			"tls": map[string]interface{}{"insecure": true}},
	}
	links := trustTunnelLink(user, inbound, addrs)
	if len(links) != 2 {
		t.Fatalf("links = %v", links)
	}
	u, err := tturl.Parse(links[0])
	if err != nil {
		t.Fatal(err)
	}
	if u.Hostname != "vpn.example.com" || u.Username != "ali" || u.Password != "s3cret" || u.Name != "ali-tt" {
		t.Errorf("first link = %+v", u)
	}
	if len(u.Addresses) != 1 || u.Addresses[0].String() != "203.0.113.7:443" {
		t.Errorf("addresses = %v", u.Addresses)
	}
	if u.UpstreamProtocol != tturl.UpstreamProtocolHTTP2 || !u.AntiDPI || u.SkipVerification {
		t.Errorf("first link options = %+v", u)
	}
	u, err = tturl.Parse(links[1])
	if err != nil {
		t.Fatal(err)
	}
	// no server name: the certificate is checked against the address
	if u.Hostname != "cdn.example.com" || !u.SkipVerification || u.Addresses[0].Port != 8443 {
		t.Errorf("second link = %+v", u)
	}

	inbound["client_http3"] = true
	u, _ = tturl.Parse(trustTunnelLink(user, inbound, addrs[:1])[0])
	if u.UpstreamProtocol != tturl.UpstreamProtocolHTTP3 {
		t.Error("client_http3 did not give an HTTP/3 link")
	}
	// an inbound on TCP only cannot be reached over HTTP/3
	inbound["network"] = "tcp"
	u, _ = tturl.Parse(trustTunnelLink(user, inbound, addrs[:1])[0])
	if u.UpstreamProtocol != tturl.UpstreamProtocolHTTP2 {
		t.Error("a TCP-only inbound gave an HTTP/3 link")
	}

	if trustTunnelLink(map[string]interface{}{"username": "ali"}, inbound, addrs) != nil {
		t.Error("a link without a password")
	}
}

func TestTrustTunnelOut(t *testing.T) {
	out := map[string]interface{}{
		"type": "trusttunnel", "tag": "tt", "server": "vpn.example.com", "server_port": 443,
		"tls":   map[string]interface{}{"enabled": true, "server_name": "vpn.example.com", "alpn": []interface{}{"h2", "h3"}},
		"stale": "removed",
	}
	TrustTunnelOut(&out, map[string]interface{}{"network": "udp", "quic_congestion_control": "bbr"})
	if out["quic"] != true || out["quic_congestion_control"] != "bbr" || out["stale"] != nil {
		t.Errorf("out = %v", out)
	}
	if alpn := out["tls"].(map[string]interface{})["alpn"].([]string); len(alpn) != 1 || alpn[0] != "h3" {
		t.Errorf("alpn = %v", alpn)
	}

	TrustTunnelOut(&out, map[string]interface{}{})
	if _, ok := out["quic"]; ok {
		t.Error("HTTP/2 outbound kept quic")
	}
	if alpn := out["tls"].(map[string]interface{})["alpn"].([]string); len(alpn) != 1 || alpn[0] != "h2" {
		t.Errorf("alpn = %v", alpn)
	}
}
