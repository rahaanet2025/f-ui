package util

// F-UI: links and client configs for the protocols F-UI adds (mieru, Sudoku,
// CottenDNS and Soar; TrustTunnel's are in fuiTrustTunnel.go). The formats are
// the ones the Hiddify app reads (hiddify/ray2sing): mierus://, masterdns://
// and soar://. Sudoku has no link format in any client, so it reaches clients
// through the JSON subscription.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	fuiMieru "github.com/alireza0/s-ui/core/protocol/mieru"
	"google.golang.org/protobuf/proto"
)

func fuiString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func fuiPort(m map[string]interface{}, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// mieruBindings lists the transport/port pairs of a mieru inbound, the way
// core/protocol/mieru reads them.
func mieruBindings(inbound map[string]interface{}) (protocols []string, ports []string) {
	if raw, ok := inbound["portBindings"].([]interface{}); ok && len(raw) > 0 {
		for _, item := range raw {
			b, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			protocol := strings.ToUpper(fuiString(b, "protocol"))
			if protocol == "" {
				protocol = "TCP"
			}
			port := fuiString(b, "portRange")
			if port == "" {
				if p := fuiPort(b, "port"); p > 0 {
					port = fmt.Sprint(p)
				}
			}
			if port != "" {
				protocols = append(protocols, protocol)
				ports = append(ports, port)
			}
		}
		return
	}
	protocol := strings.ToUpper(fuiString(inbound, "protocol"))
	if protocol == "" {
		protocol = "TCP"
	}
	if p := fuiPort(inbound, "listen_port"); p > 0 {
		protocols = append(protocols, protocol)
		ports = append(ports, fmt.Sprint(p))
	}
	if pr := fuiString(inbound, "port_range"); pr != "" {
		protocols = append(protocols, protocol)
		ports = append(ports, pr)
	}
	return
}

// mieruTrafficPattern encodes the inbound's traffic pattern the way mieru's
// own links carry it (base64 of the protobuf, as `mita export
// traffic-pattern` prints it). mieru clients then shape what they send the
// same way; client and server patterns need not match, so clients that do not
// read it (Hiddify) still connect.
func mieruTrafficPattern(inbound map[string]interface{}) string {
	raw, ok := inbound["trafficPattern"]
	if !ok || raw == nil {
		return ""
	}
	text, err := json.Marshal(raw)
	if err != nil {
		return ""
	}
	pattern, err := fuiMieru.ParseTrafficPattern(text)
	if err != nil || pattern == nil {
		return ""
	}
	encoded, err := proto.Marshal(pattern)
	if err != nil || len(encoded) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(encoded)
}

func mieruMultiplexing(inbound map[string]interface{}) string {
	level := strings.ToUpper(fuiString(inbound, "multiplexing"))
	switch level {
	case "", "DEFAULT":
		return ""
	case "LOW", "MIDDLE", "HIGH", "OFF":
		return "MULTIPLEXING_" + level
	}
	return level
}

// mieruLink writes mieru's own sharing link, which Hiddify reads.
// https://github.com/enfein/mieru/blob/main/docs/client-install.md
func mieruLink(user map[string]interface{}, inbound map[string]interface{}, addrs []map[string]interface{}) []string {
	username, _ := user["username"].(string)
	password, _ := user["password"].(string)
	if username == "" || password == "" {
		return nil
	}
	protocols, ports := mieruBindings(inbound)
	if len(ports) == 0 {
		return nil
	}
	var links []string
	for _, addr := range addrs {
		server, _ := addr["server"].(string)
		remark, _ := addr["remark"].(string)
		// An address entry with its own port replaces the first binding's
		// port, as for every other protocol.
		addrPorts := append([]string(nil), ports...)
		if p := fuiPort(addr, "server_port"); p > 0 && !strings.Contains(addrPorts[0], "-") {
			addrPorts[0] = fmt.Sprint(p)
		}
		params := url.Values{}
		for i := range addrPorts {
			params.Add("port", addrPorts[i])
			params.Add("protocol", protocols[i])
		}
		params.Set("profile", remark)
		if m := mieruMultiplexing(inbound); m != "" {
			params.Set("multiplexing", m)
		}
		if tp := mieruTrafficPattern(inbound); tp != "" {
			params.Set("traffic-pattern", tp)
		}
		u := url.URL{
			Scheme:   "mierus",
			User:     url.UserPassword(username, password),
			Host:     server,
			RawQuery: params.Encode(),
			Fragment: remark,
		}
		links = append(links, u.String())
	}
	return links
}

// cottenDNSLink writes a masterdns:// link: CottenDNS serves MasterDnsVPN
// clients, and the Hiddify app's masterdns outbound is one. The embedded
// CottenDNS account always uses AES-256-GCM.
func cottenDNSLink(inbound map[string]interface{}, remark string) []string {
	domains := fuiDomains(inbound)
	key := fuiString(inbound, "key")
	if len(domains) == 0 || key == "" {
		return nil
	}
	params := url.Values{}
	params.Set("key", key)
	params.Set("encryption", "aes-256-gcm")
	params.Set("resolvers", fuiResolvers(inbound))
	if len(domains) > 1 {
		params.Set("domains", strings.Join(domains, ","))
	}
	u := url.URL{
		Scheme:   "masterdns",
		Host:     domains[0],
		RawQuery: params.Encode(),
		Fragment: remark,
	}
	return []string{u.String()}
}

// SoarPublicKey derives the public key clients pin from the inbound's
// private key (a base64 Ed25519 seed).
func SoarPublicKey(privateKey string) string {
	privateKey = strings.TrimSpace(privateKey)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		raw, err := encoding.DecodeString(privateKey)
		if err != nil {
			continue
		}
		var key ed25519.PrivateKey
		switch len(raw) {
		case ed25519.SeedSize:
			key = ed25519.NewKeyFromSeed(raw)
		case ed25519.PrivateKeySize:
			key = ed25519.PrivateKey(raw)
		default:
			continue
		}
		return base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	}
	return ""
}

func soarLink(inbound map[string]interface{}, remark string) []string {
	domain := strings.Trim(fuiString(inbound, "domain"), ".")
	publicKey := SoarPublicKey(fuiString(inbound, "private_key"))
	if domain == "" || publicKey == "" {
		return nil
	}
	params := url.Values{}
	params.Set("pk", publicKey)
	params.Set("resolvers", fuiResolvers(inbound))
	if country := strings.ToLower(fuiString(inbound, "country")); country != "" {
		params.Set("country", country)
	}
	u := url.URL{
		Scheme:   "soar",
		Host:     domain,
		RawQuery: params.Encode(),
		Fragment: remark,
	}
	return []string{u.String()}
}

func fuiDomains(inbound map[string]interface{}) []string {
	var domains []string
	switch v := inbound["domains"].(type) {
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.Trim(strings.TrimSpace(s), "."); s != "" {
					domains = append(domains, s)
				}
			}
		}
	case string:
		for _, s := range strings.Split(v, ",") {
			if s = strings.Trim(strings.TrimSpace(s), "."); s != "" {
				domains = append(domains, s)
			}
		}
	}
	return domains
}

// fuiResolvers is the resolver list written into DNS-tunnel links; "auto"
// lets the Hiddify app find working resolvers itself.
func fuiResolvers(inbound map[string]interface{}) string {
	resolvers := strings.Join(strings.Fields(strings.ReplaceAll(fuiString(inbound, "resolvers"), ",", " ")), ",")
	if resolvers == "" {
		return "auto"
	}
	return resolvers
}

// fuiOut fills the client outbound (out_json) of the F-UI protocols, in the
// field names of hiddify-sing-box, which the Hiddify app runs.
func fuiOut(out *map[string]interface{}, inboundType string, inbound map[string]interface{}) {
	for key := range *out {
		switch key {
		case "type", "tag", "server", "server_port":
		default:
			delete(*out, key)
		}
	}
	switch inboundType {
	case "mieru":
		delete(*out, "server_port")
		protocols, ports := mieruBindings(inbound)
		var bindings []map[string]interface{}
		for i := range ports {
			b := map[string]interface{}{"protocol": protocols[i]}
			if strings.Contains(ports[i], "-") {
				b["portRange"] = ports[i]
			} else {
				var p int
				fmt.Sscan(ports[i], &p)
				b["port"] = p
			}
			bindings = append(bindings, b)
		}
		(*out)["portBindings"] = bindings
		if m := mieruMultiplexing(inbound); m != "" {
			(*out)["multiplexing"] = m
		}
	case "sudoku":
		for _, key := range []string{"key", "aead_method", "padding_min", "padding_max", "table_type", "enable_pure_downlink", "custom_table", "custom_tables"} {
			if v, ok := inbound[key]; ok {
				(*out)[key] = v
			}
		}
		if disabled, _ := inbound["disable_http_mask"].(bool); !disabled {
			mask := map[string]interface{}{"enabled": true}
			if mode := fuiString(inbound, "http_mask_mode"); mode != "" && mode != "auto" {
				mask["mode"] = mode
			}
			if root := fuiString(inbound, "path_root"); root != "" {
				mask["path_root"] = root
			}
			(*out)["http_mask"] = mask
		}
	case "cottendns":
		delete(*out, "server")
		delete(*out, "server_port")
		(*out)["type"] = "masterdns"
		(*out)["domains"] = fuiDomains(inbound)
		(*out)["key"] = fuiString(inbound, "key")
		(*out)["encryption"] = "aes-256-gcm"
		(*out)["resolvers"] = strings.Split(fuiResolvers(inbound), ",")
		// Hiddify's masterdns outbound accepts "auto", DoT and DoH resolvers
		// only through its smart pool, which is off unless set (Soar's is on
		// by default). The masterdns:// link turns it on by itself.
		(*out)["smart_pool"] = true
	case "soar":
		delete(*out, "server")
		delete(*out, "server_port")
		(*out)["domain"] = strings.Trim(fuiString(inbound, "domain"), ".")
		(*out)["public_key"] = SoarPublicKey(fuiString(inbound, "private_key"))
		(*out)["resolvers"] = strings.Split(fuiResolvers(inbound), ",")
	}
}

// FuiFixOutbound removes the fields the JSON subscription adds to every
// outbound but these F-UI ones must not carry.
func FuiFixOutbound(out map[string]interface{}) {
	switch out["type"] {
	case "masterdns", "soar":
		delete(out, "server")
		delete(out, "server_port")
		delete(out, "tls")
	case "mieru":
		delete(out, "server_port")
	}
}
