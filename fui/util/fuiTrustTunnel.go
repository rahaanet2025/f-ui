package util

// F-UI: TrustTunnel links and client configs.
//
// Two kinds of app connect to a TrustTunnel inbound:
//   - the TrustTunnel apps, through their own tt:// deep link
//     (https://github.com/TrustTunnel/TrustTunnel/blob/master/DEEP_LINK.md);
//   - the Hiddify app, through the JSON subscription: its link reader has no
//     TrustTunnel format, so the outbound is written in hiddify-sing-box's
//     field names. Hiddify skips the tt:// line in a plain subscription.

import (
	"github.com/alireza0/s-ui/core/protocol/trusttunnel/tt/tturl"

	M "github.com/sagernet/sing/common/metadata"
)

// trustTunnelHTTP3 reports whether clients connect over HTTP/3. An inbound
// that listens on one transport only decides it; otherwise the inbound's
// client_http3 setting does.
func trustTunnelHTTP3(inbound map[string]interface{}) bool {
	switch fuiString(inbound, "network") {
	case "tcp":
		return false
	case "udp":
		return true
	}
	http3, _ := inbound["client_http3"].(bool)
	return http3
}

// trustTunnelLink writes one tt:// link per address of the inbound.
func trustTunnelLink(user map[string]interface{}, inbound map[string]interface{}, addrs []map[string]interface{}) []string {
	username, _ := user["username"].(string)
	password, _ := user["password"].(string)
	if username == "" || password == "" {
		return nil
	}
	upstream := tturl.UpstreamProtocol(tturl.UpstreamProtocolHTTP2)
	if trustTunnelHTTP3(inbound) {
		upstream = tturl.UpstreamProtocolHTTP3
	}
	antiDPI, _ := inbound["client_anti_dpi"].(bool)
	var links []string
	for _, addr := range addrs {
		server := fuiString(addr, "server")
		port := fuiPort(addr, "server_port")
		if server == "" || port < 1 || port > 65535 {
			continue
		}
		tls, _ := addr["tls"].(map[string]interface{})
		// The certificate's name: the TLS setting's server name, else the
		// address itself.
		hostname := fuiString(tls, "server_name")
		if hostname == "" {
			hostname = server
		}
		insecure, _ := tls["insecure"].(bool)
		link := tturl.URL{
			Hostname:         hostname,
			Addresses:        []M.Socksaddr{M.ParseSocksaddrHostPort(server, uint16(port))},
			Username:         username,
			Password:         password,
			SkipVerification: insecure,
			UpstreamProtocol: upstream,
			AntiDPI:          antiDPI,
			Name:             fuiString(addr, "remark"),
		}
		built, err := link.Build()
		if err != nil {
			continue
		}
		links = append(links, built)
	}
	return links
}

// TrustTunnelOut fills the client outbound (out_json) of a TrustTunnel
// inbound in hiddify-sing-box's field names. The TLS part is already there
// (FillOutJson adds it first); its ALPN must name the transport the client
// uses, or hiddify-sing-box refuses the outbound.
func TrustTunnelOut(out *map[string]interface{}, inbound map[string]interface{}) {
	for key := range *out {
		switch key {
		case "type", "tag", "server", "server_port", "tls":
		default:
			delete(*out, key)
		}
	}
	http3 := trustTunnelHTTP3(inbound)
	if http3 {
		(*out)["quic"] = true
		if cc := fuiString(inbound, "quic_congestion_control"); cc != "" {
			(*out)["quic_congestion_control"] = cc
		}
	}
	if tls, ok := (*out)["tls"].(map[string]interface{}); ok {
		if http3 {
			tls["alpn"] = []string{"h3"}
		} else {
			tls["alpn"] = []string{"h2"}
		}
	}
}
