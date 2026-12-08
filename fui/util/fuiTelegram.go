package util

// F-UI: the Telegram proxy's link. It opens in Telegram itself, so it is kept
// out of subscriptions, which no proxy app could use it from.

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// TelegramProxyPrefix starts every Telegram proxy link.
const TelegramProxyPrefix = "https://t.me/proxy?"

// IsTelegramProxyLink tells a Telegram proxy link from a proxy app's link.
func IsTelegramProxyLink(uri string) bool {
	return strings.HasPrefix(uri, TelegramProxyPrefix) || strings.HasPrefix(uri, "tg://proxy?")
}

// mtprotoLink is the Telegram proxy link of a client: the server, the port
// and the fake-TLS secret, which is ee, the client's key and the posed-as
// domain in hex.
func mtprotoLink(user map[string]interface{}, inbound map[string]interface{}, addrs []map[string]interface{}) []string {
	secret, _ := user["secret"].(string)
	secret = strings.ToLower(strings.TrimSpace(secret))
	domain := strings.ToLower(fuiString(inbound, "domain"))
	if len(secret) != 32 || domain == "" {
		return nil
	}
	if _, err := hex.DecodeString(secret); err != nil {
		return nil
	}
	full := "ee" + secret + hex.EncodeToString([]byte(domain))
	var links []string
	for _, addr := range addrs {
		server, _ := addr["server"].(string)
		port := fuiPort(addr, "server_port")
		if port == 0 {
			port = fuiPort(inbound, "listen_port")
		}
		if server == "" || port == 0 {
			continue
		}
		params := url.Values{}
		params.Set("server", strings.Trim(server, "[]"))
		params.Set("port", fmt.Sprint(port))
		params.Set("secret", full)
		links = append(links, TelegramProxyPrefix+params.Encode())
	}
	return links
}
