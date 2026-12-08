package util

import "testing"

func TestMTProtoLink(t *testing.T) {
	user := map[string]interface{}{"name": "amy", "secret": "00112233445566778899AABBCCDDEEFF"}
	inbound := map[string]interface{}{"domain": "Example.com", "listen_port": float64(443)}
	addrs := []map[string]interface{}{{"server": "203.0.113.10", "remark": "amy-tg"}, {"server": "[2001:db8::1]", "server_port": float64(8443)}}
	links := mtprotoLink(user, inbound, addrs)
	want := []string{
		"https://t.me/proxy?port=443&secret=ee00112233445566778899aabbccddeeff6578616d706c652e636f6d&server=203.0.113.10",
		"https://t.me/proxy?port=8443&secret=ee00112233445566778899aabbccddeeff6578616d706c652e636f6d&server=2001%3Adb8%3A%3A1",
	}
	if len(links) != 2 || links[0] != want[0] || links[1] != want[1] {
		t.Fatalf("got %v", links)
	}
	if !IsTelegramProxyLink(links[0]) || IsTelegramProxyLink("vless://x") {
		t.Fatal("IsTelegramProxyLink")
	}
	if mtprotoLink(map[string]interface{}{"secret": "short"}, inbound, addrs) != nil {
		t.Fatal("a bad secret made a link")
	}
}
