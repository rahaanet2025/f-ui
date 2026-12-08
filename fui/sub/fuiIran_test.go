package sub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alireza0/s-ui/core"
	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"

	"github.com/sagernet/sing-box/option"
	"gopkg.in/yaml.v3"
)

const fuiTestJSON = `{
  "log": {"disabled": true},
  "inbounds": [{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 0}],
  "outbounds": [
    {"type": "selector", "tag": "proxy", "outbounds": ["auto", "direct"]},
    {"type": "urltest", "tag": "auto", "outbounds": ["direct"]},
    {"type": "direct", "tag": "direct"}
  ],
  "route": {"rules": [{"action": "sniff"}, {"protocol": "dns", "action": "hijack-dns"}, {"clash_mode": "Direct", "outbound": "direct"}], "final": "proxy"}
}`

func TestFuiIranJSONVariant(t *testing.T) {
	for _, mode := range []string{fuiIranDirect, fuiIranBlock} {
		out, err := fuiIranJSON(fuiTestJSON, mode)
		if err != nil {
			t.Fatal(err)
		}
		var cfg map[string]interface{}
		if err = json.Unmarshal([]byte(out), &cfg); err != nil {
			t.Fatal(err)
		}
		rules := cfg["route"].(map[string]interface{})["rules"].([]interface{})
		third := rules[2].(map[string]interface{})
		if _, ok := third["rule_set"]; !ok {
			t.Errorf("%s: Iran rule not right after sniff and DNS: %v", mode, rules)
		}
		// sing-box itself accepts the result.
		ctx := core.Context(context.Background(), core.InboundRegistry(), core.OutboundRegistry(),
			core.EndpointRegistry(), core.DNSTransportRegistry(), core.ServiceRegistry(), core.CertificateProviderRegistry())
		var opts option.Options
		if err = opts.UnmarshalJSONContext(ctx, []byte(out)); err != nil {
			t.Fatalf("%s: sing-box rejects the config: %v\n%s", mode, err, out)
		}
	}
	same, _ := fuiIranJSON(fuiTestJSON, fuiIranNone)
	if same != fuiTestJSON {
		t.Error("the plain variant changed the config")
	}
}

func TestFuiIranClashVariant(t *testing.T) {
	base := "proxies:\n  - name: a\n    type: ss\nproxy-groups:\n  - name: Proxy\n    type: select\n    proxies: [a]\nrules:\n  - GEOIP,Private,DIRECT\n  - MATCH,Proxy\n"
	out, err := fuiIranClash(base, fuiIranBlock)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Rules         []string                          `yaml:"rules"`
		RuleProviders map[string]map[string]interface{} `yaml:"rule-providers"`
	}
	if err = yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Rules) != 4 || cfg.Rules[0] != "RULE-SET,fui-ir,REJECT" || cfg.Rules[1] != "RULE-SET,fui-ircidr,REJECT,no-resolve" || cfg.Rules[3] != "MATCH,Proxy" {
		t.Errorf("rules: %v", cfg.Rules)
	}
	if p := cfg.RuleProviders["fui-ir"]; p["behavior"] != "domain" || p["proxy"] != "Proxy" {
		t.Errorf("provider: %v", p)
	}
}

func TestFuiIranHappRouting(t *testing.T) {
	value := fuiIranHappRouting(fuiIranDirect)
	encoded := strings.TrimPrefix(value, "happ://routing/onadd/")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var profile map[string]interface{}
	if err = json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	if sites := profile["DirectSites"].([]interface{}); len(sites) != 1 || sites[0] != "geosite:ir" {
		t.Errorf("DirectSites: %v", sites)
	}
	if fuiIranHappRouting(fuiIranNone) != "happ://routing/off" {
		t.Error("plain variant should turn Happ routing off")
	}
}

func TestFuiJalali(t *testing.T) {
	for _, c := range []struct{ gy, gm, gd, jy, jm, jd int }{
		{2026, 12, 8, 1405, 9, 17},
		{2025, 3, 21, 1404, 1, 1},
		{2024, 3, 20, 1403, 1, 1},
	} {
		jy, jm, jd := fuiJalali(c.gy, c.gm, c.gd)
		if jy != c.jy || jm != c.jm || jd != c.jd {
			t.Errorf("%d-%d-%d: got %d-%d-%d", c.gy, c.gm, c.gd, jy, jm, jd)
		}
	}
}

func fuiPageGet(t *testing.T, url string, browser bool) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if browser {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) Mobile Safari/537.36")
		req.Header.Set("Accept-Language", "fa-IR,fa;q=0.9")
	} else {
		req.Header.Set("User-Agent", "v2rayNG/1.9")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(body)
}

func TestFuiClientPage(t *testing.T) {
	antiProbingDB(t)
	db := database.GetDB()
	links := `[{"type":"local","remark":"in","uri":"vless://uuid@1.2.3.4:443?security=reality#amy-vless"},
		{"type":"local","remark":"tg","uri":"https://t.me/proxy?port=443&secret=ee00112233445566778899aabbccddeeff6578616d706c652e636f6d&server=1.2.3.4"}]`
	for _, c := range []model.Client{
		{Name: "amy", Remark: "Amy", Enable: true, Volume: 10 << 30, Up: 1 << 30, Down: 2 << 30, Expiry: 4102444800},
		{Name: "old", Enable: false, Expiry: 1000},
	} {
		c.Config = json.RawMessage(`{}`)
		c.Inbounds = json.RawMessage(`[]`)
		c.Links = json.RawMessage(links)
		if err := db.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
	engine, subPath := antiProbingSubEngine(t)
	srv := httptest.NewServer(engine)
	defer srv.Close()

	status, header, body := fuiPageGet(t, srv.URL+subPath+"amy", true)
	if status != 200 || !strings.HasPrefix(header.Get("Content-Type"), "text/html") {
		t.Fatalf("browser: status %d, type %s", status, header.Get("Content-Type"))
	}
	for _, want := range []string{"Amy", "amy-vless", "tg://proxy?port=443", "?format=json&amp;iran=direct", "hiddify://import/", "<svg class=\"qr\"", "۳٫۰ GB", "data-lang=\"fa\""} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(body, "ZgotmplZ") {
		t.Error("a link was blanked by the template")
	}

	// An app fetching the same link still gets the subscription, with the
	// page's address and, when asked, Happ's routing.
	status, header, body = fuiPageGet(t, srv.URL+subPath+"amy?iran=direct", false)
	if status != 200 || strings.Contains(body, "<html") {
		t.Fatalf("app: status %d, body %.80s", status, body)
	}
	if strings.Contains(body, "t.me/proxy") {
		t.Error("the Telegram proxy link went into the subscription")
	}
	if !strings.HasSuffix(header.Get("Profile-Web-Page-Url"), subPath+"amy") {
		t.Errorf("profile-web-page-url: %q", header.Get("Profile-Web-Page-Url"))
	}
	if !strings.HasPrefix(header.Get("Routing"), "happ://routing/onadd/") {
		t.Errorf("routing header: %q", header.Get("Routing"))
	}

	// A disabled client sees why; an unknown name gets the generic answer.
	status, _, body = fuiPageGet(t, srv.URL+subPath+"old", true)
	if status != 200 || strings.Contains(body, "amy-vless") {
		t.Errorf("disabled client page: status %d", status)
	}
	status, _, body = fuiPageGet(t, srv.URL+subPath+"nobody", true)
	if status != 400 || body != "Error!" {
		t.Errorf("unknown client: status %d body %q", status, body)
	}
}
