package sub

// F-UI: Iran routing in what a client downloads. A subscription link with
// ?iran=direct or ?iran=block carries rules that send Iranian sites around the
// proxy, or block them, on the user's own device:
//
//   - JSON (sing-box, Hiddify): Chocolate4U's sing-box rule-sets and a rule;
//   - Clash / mihomo: Chocolate4U's Clash rule providers and two rules;
//   - plain links: a Happ routing profile in the "routing" header (other apps
//     that read plain links have their own routing settings).
//
// Without ?iran the subscription is exactly what it was.

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	fuiIranNone   = "none"
	fuiIranDirect = "direct"
	fuiIranBlock  = "block"
)

// Client-side lists. jsDelivr is reachable from Iran when GitHub is not, and
// the JSON and Clash configs download through the proxy anyway.
const (
	fuiIranSrsGeosite = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-sing-box-rules@rule-set/geosite-ir.srs"
	fuiIranSrsGeoip   = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-sing-box-rules@rule-set/geoip-ir.srs"
	fuiIranClashSites = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-clash-rules@release/ir.txt"
	fuiIranClashIps   = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-clash-rules@release/ircidr.txt"
	fuiIranHappSite   = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-v2ray-rules@release/geosite-lite.dat"
	fuiIranHappIp     = "https://cdn.jsdelivr.net/gh/chocolate4u/Iran-v2ray-rules@release/geoip-lite.dat"
)

// fuiIranVariant reads ?iran; ok is false when the link has none.
func fuiIranVariant(value string, present bool) (mode string, ok bool) {
	if !present {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case fuiIranDirect:
		return fuiIranDirect, true
	case fuiIranBlock:
		return fuiIranBlock, true
	}
	return fuiIranNone, true
}

// fuiIranJSON adds the Iran rule-sets and rule to a sing-box config.
func fuiIranJSON(config string, mode string) (string, error) {
	if mode != fuiIranDirect && mode != fuiIranBlock {
		return config, nil
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal([]byte(config), &cfg); err != nil {
		return "", err
	}
	route, _ := cfg["route"].(map[string]interface{})
	if route == nil {
		route = map[string]interface{}{}
	}

	outboundTags := map[string]string{}
	if outbounds, ok := cfg["outbounds"].([]interface{}); ok {
		for _, entry := range outbounds {
			if out, ok := entry.(map[string]interface{}); ok {
				tag, _ := out["tag"].(string)
				kind, _ := out["type"].(string)
				outboundTags[tag] = kind
			}
		}
	}
	direct := ""
	if outboundTags["direct"] == "direct" {
		direct = "direct"
	} else {
		for tag, kind := range outboundTags {
			if kind == "direct" {
				direct = tag
				break
			}
		}
	}
	if mode == fuiIranDirect && direct == "" {
		direct = "fui-direct"
		outbounds, _ := cfg["outbounds"].([]interface{})
		cfg["outbounds"] = append(outbounds, map[string]interface{}{"type": "direct", "tag": direct})
	}

	ruleSets, _ := route["rule_set"].([]interface{})
	declared := map[string]bool{}
	for _, entry := range ruleSets {
		if rs, ok := entry.(map[string]interface{}); ok {
			tag, _ := rs["tag"].(string)
			declared[tag] = true
		}
	}
	for _, rs := range []struct{ tag, url string }{
		{"fui-geosite-ir", fuiIranSrsGeosite},
		{"fui-geoip-ir", fuiIranSrsGeoip},
	} {
		if declared[rs.tag] {
			continue
		}
		def := map[string]interface{}{
			"type":            "remote",
			"tag":             rs.tag,
			"format":          "binary",
			"url":             rs.url,
			"update_interval": "1d",
		}
		// Downloaded through the proxy: the device may not reach the list
		// directly.
		if _, ok := outboundTags["proxy"]; ok {
			def["download_detour"] = "proxy"
		}
		ruleSets = append(ruleSets, def)
	}
	route["rule_set"] = ruleSets

	rule := map[string]interface{}{"rule_set": []interface{}{"fui-geosite-ir", "fui-geoip-ir"}}
	if mode == fuiIranBlock {
		rule["action"] = "reject"
	} else {
		rule["action"] = "route"
		rule["outbound"] = direct
	}
	rules, _ := route["rules"].([]interface{})
	at := len(rules)
	for i, entry := range rules {
		r, _ := entry.(map[string]interface{})
		action, _ := r["action"].(string)
		if action == "sniff" || action == "hijack-dns" || action == "resolve" || action == "route-options" {
			continue
		}
		at = i
		break
	}
	withRule := make([]interface{}, 0, len(rules)+1)
	withRule = append(withRule, rules[:at]...)
	withRule = append(withRule, rule)
	withRule = append(withRule, rules[at:]...)
	route["rules"] = withRule
	cfg["route"] = route

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// fuiIranClash adds the Iran rule providers and rules to a Clash config.
func fuiIranClash(config string, mode string) (string, error) {
	if mode != fuiIranDirect && mode != fuiIranBlock {
		return config, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(config), &doc); err != nil {
		return "", err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return config, nil
	}
	root := doc.Content[0]

	target := "DIRECT"
	if mode == fuiIranBlock {
		target = "REJECT"
	}
	// The lists are downloaded through the proxy group when there is one.
	via := ""
	if groups := fuiYamlValue(root, "proxy-groups"); groups != nil && groups.Kind == yaml.SequenceNode {
		for _, group := range groups.Content {
			if name := fuiYamlValue(group, "name"); name != nil && name.Value == "Proxy" {
				via = "Proxy"
			}
		}
	}

	providers := fuiYamlValue(root, "rule-providers")
	if providers == nil || providers.Kind != yaml.MappingNode {
		providers = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		fuiYamlSet(root, "rule-providers", providers)
	}
	for _, p := range []struct{ name, behavior, url string }{
		{"fui-ir", "domain", fuiIranClashSites},
		{"fui-ircidr", "ipcidr", fuiIranClashIps},
	} {
		if fuiYamlValue(providers, p.name) != nil {
			continue
		}
		provider := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		fuiYamlSet(provider, "type", fuiYamlString("http"))
		fuiYamlSet(provider, "behavior", fuiYamlString(p.behavior))
		fuiYamlSet(provider, "format", fuiYamlString("text"))
		fuiYamlSet(provider, "url", fuiYamlString(p.url))
		fuiYamlSet(provider, "path", fuiYamlString("./ruleset/"+p.name+".txt"))
		fuiYamlSet(provider, "interval", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "86400"})
		if via != "" {
			fuiYamlSet(provider, "proxy", fuiYamlString(via))
		}
		fuiYamlSet(providers, p.name, provider)
	}

	rules := fuiYamlValue(root, "rules")
	if rules == nil || rules.Kind != yaml.SequenceNode {
		rules = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		rules.Content = append(rules.Content, fuiYamlString("MATCH,Proxy"))
		fuiYamlSet(root, "rules", rules)
	}
	added := []*yaml.Node{
		fuiYamlString("RULE-SET,fui-ir," + target),
		fuiYamlString("RULE-SET,fui-ircidr," + target + ",no-resolve"),
	}
	rules.Content = append(added, rules.Content...)

	out, err := yaml.Marshal(&doc)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func fuiYamlString(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func fuiYamlValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func fuiYamlSet(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value
			return
		}
	}
	mapping.Content = append(mapping.Content, fuiYamlString(key), value)
}

// fuiIranHappRouting is the value of the "routing" header Happ reads: a
// routing profile that sends Iranian sites direct or blocks them, or turns
// Happ's routing off for the plain variant.
func fuiIranHappRouting(mode string) string {
	if mode != fuiIranDirect && mode != fuiIranBlock {
		return "happ://routing/off"
	}
	profile := map[string]interface{}{
		"GlobalProxy":       "true",
		"RemoteDNSType":     "DoH",
		"RemoteDNSDomain":   "https://cloudflare-dns.com/dns-query",
		"RemoteDNSIP":       "1.1.1.1",
		"DomesticDNSType":   "DoU",
		"DomesticDNSDomain": "",
		"DomesticDNSIP":     "8.8.8.8",
		"Geoipurl":          fuiIranHappIp,
		"Geositeurl":        fuiIranHappSite,
		"LastUpdated":       "",
		"DnsHosts":          map[string]string{},
		"DirectSites":       []string{},
		"DirectIp":          []string{"geoip:private"},
		"ProxySites":        []string{},
		"ProxyIp":           []string{},
		"BlockSites":        []string{},
		"BlockIp":           []string{},
		"DomainStrategy":    "IPIfNonMatch",
		"FakeDNS":           "false",
	}
	if mode == fuiIranDirect {
		profile["Name"] = "F-UI Iran direct"
		profile["DirectSites"] = []string{"geosite:ir"}
		profile["DirectIp"] = []string{"geoip:private", "geoip:ir"}
	} else {
		profile["Name"] = "F-UI Iran blocked"
		profile["BlockSites"] = []string{"geosite:ir"}
		profile["BlockIp"] = []string{"geoip:ir"}
	}
	encoded, _ := json.Marshal(profile)
	return "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(encoded)
}
