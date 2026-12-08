package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alireza0/s-ui/core"
	"github.com/alireza0/s-ui/database/model"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	sjson "github.com/sagernet/sing/common/json"
)

// fuiIranTestLists writes two small rule-sets where the downloaded lists go.
func fuiIranTestLists(t *testing.T) {
	t.Helper()
	dir := FuiIranRulesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lists := map[string]string{
		"geosite-ir.srs": `{"version":3,"rules":[{"domain_suffix":["ir"]}]}`,
		"geoip-ir.srs":   `{"version":3,"rules":[{"ip_cidr":["2.144.0.0/14"]}]}`,
	}
	for name, source := range lists {
		plain, err := sjson.UnmarshalExtended[option.PlainRuleSetCompat]([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		ruleSet, err := plain.Upgrade()
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = srs.Write(f, ruleSet, C.RuleSetVersion3); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func fuiIranTestBox(t *testing.T, cfg *SingBoxConfig) {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.Context(context.Background(), core.InboundRegistry(), core.OutboundRegistry(),
		core.EndpointRegistry(), core.DNSTransportRegistry(), core.ServiceRegistry(), core.CertificateProviderRegistry())
	var opts option.Options
	if err = opts.UnmarshalJSONContext(ctx, data); err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	instance, err := core.NewBox(core.Options{Context: ctx, Options: opts})
	if err != nil {
		t.Fatalf("create box: %v\n%s", err, data)
	}
	if err = instance.Start(); err != nil {
		instance.Close()
		t.Fatalf("start: %v\n%s", err, data)
	}
	instance.Close()
}

func TestFuiIranRulesInCore(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	db := clientTestDB(t)
	fuiIranTestLists(t)

	for key, value := range map[string]string{"fuiIranDomains": "block", "fuiIranIps": "direct"} {
		if err := db.Create(&model.Setting{Key: key, Value: value}).Error; err != nil {
			t.Fatal(err)
		}
	}
	createClient(t, db, &model.Client{Name: "amy", Enable: true, IranRule: "direct"})
	createClient(t, db, &model.Client{Name: "bob", Enable: true, IranRule: "none"})
	createClient(t, db, &model.Client{Name: "carl", Enable: true})

	before := fuiIranSignature(db)
	cfg := &SingBoxConfig{
		Log: json.RawMessage(`{"disabled":true}`),
		Inbounds: []json.RawMessage{json.RawMessage(`{"type":"mixed","tag":"in","listen":"127.0.0.1","listen_port":0,
			"users":[{"username":"amy","password":"a"},{"username":"bob","password":"b"},{"username":"carl","password":"c"}]}`)},
		Outbounds: []json.RawMessage{json.RawMessage(`{"type":"direct","tag":"direct"}`)},
		Route:     json.RawMessage(`{"rules":[{"action":"sniff"},{"protocol":"dns","action":"hijack-dns"},{"domain":["x.example"],"action":"reject"}]}`),
	}
	if err := fuiApplyIranRules(cfg, db); err != nil {
		t.Fatal(err)
	}
	route := string(cfg.Route)
	for _, want := range []string{`"fui-geosite-ir"`, `"fui-geoip-ir"`, `"auth_user":["amy"]`, `"invert":true`, `"action":"reject"`} {
		if !strings.Contains(route, want) {
			t.Errorf("route lacks %s: %s", want, route)
		}
	}
	// The Iran rules come after sniffing and before the operator's own rules.
	first := strings.Index(route, `"rule_set":["fui-geosite-ir"`)
	if first < 0 || first > strings.Index(route, "x.example") || first < strings.Index(route, "hijack-dns") {
		t.Errorf("Iran rules in the wrong place: %s", route)
	}
	fuiIranTestBox(t, cfg)

	// Changing a client's choice changes the signature a save compares.
	if err := db.Model(model.Client{}).Where("name = ?", "carl").Update("iran_rule", "block").Error; err != nil {
		t.Fatal(err)
	}
	if fuiIranSignature(db) == before {
		t.Error("signature did not change with a client's Iran rule")
	}

	// Nothing chosen anywhere: the config is left as it was.
	plain := &SingBoxConfig{Route: json.RawMessage(`{"rules":[]}`)}
	db.Model(model.Setting{}).Where("1 = 1").Update("value", "none")
	db.Model(model.Client{}).Where("1 = 1").Update("iran_rule", "")
	if err := fuiApplyIranRules(plain, db); err != nil {
		t.Fatal(err)
	}
	if string(plain.Route) != `{"rules":[]}` {
		t.Errorf("route changed with Iran rules off: %s", plain.Route)
	}
}

func TestFuiIranMissingListsLeaveConfigAlone(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	db := clientTestDB(t)
	db.Create(&model.Setting{Key: "fuiIranDomains", Value: "block"})
	cfg := &SingBoxConfig{Route: json.RawMessage(`{"final":"direct"}`)}
	if err := fuiApplyIranRules(cfg, db); err != nil {
		t.Fatal(err)
	}
	if string(cfg.Route) != `{"final":"direct"}` {
		t.Errorf("route changed without the lists: %s", cfg.Route)
	}
}

func TestFuiIranCheckSetting(t *testing.T) {
	for _, v := range []string{"none", "direct", "block"} {
		if err := fuiIranCheckSetting("fuiIranIps", v); err != nil {
			t.Errorf("%s rejected: %v", v, err)
		}
	}
	if fuiIranCheckSetting("fuiIranDomains", "proxy") == nil {
		t.Error("bad value accepted")
	}
	if fuiIranCheckSetting("subPath", "anything") != nil {
		t.Error("other settings checked")
	}
	if fuiIranValid([]byte("<html>not a rule-set</html>")) == nil {
		t.Error("HTML accepted as a rule-set")
	}
}
