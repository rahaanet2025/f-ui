package service

// F-UI: Iran routing rules applied by the core itself.
//
// The operator picks, for Iranian domains and for Iranian IP ranges, whether
// the server sends that traffic out directly, blocks it, or leaves it to the
// normal rules. A client can override the server-wide choice. The lists are
// Chocolate4U's Iran rule-sets, downloaded next to the database and refreshed
// daily; sing-box reloads a local rule-set by itself when its file changes, so
// a refresh needs no restart.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/util/common"

	"gorm.io/gorm"
)

const (
	FuiIranNone   = "none"
	FuiIranDirect = "direct"
	FuiIranBlock  = "block"

	fuiIranDomainsKey = "fuiIranDomains"
	fuiIranIpsKey     = "fuiIranIps"

	fuiIranGeositeTag = "fui-geosite-ir"
	fuiIranGeoipTag   = "fui-geoip-ir"

	// A refresh is due once a file is this old. The job runs hourly, so the
	// lists are at most a day and an hour old.
	fuiIranMaxAge = 23 * time.Hour
	// Neither list is anywhere near this; a bigger download is not a rule-set.
	fuiIranMaxSize = 32 << 20
)

type fuiIranSource struct {
	Tag  string
	File string
	URLs []string
}

var fuiIranSources = []fuiIranSource{
	{
		Tag:  fuiIranGeositeTag,
		File: "geosite-ir.srs",
		URLs: []string{
			"https://raw.githubusercontent.com/Chocolate4U/Iran-sing-box-rules/rule-set/geosite-ir.srs",
			"https://cdn.jsdelivr.net/gh/chocolate4u/Iran-sing-box-rules@rule-set/geosite-ir.srs",
		},
	},
	{
		Tag:  fuiIranGeoipTag,
		File: "geoip-ir.srs",
		URLs: []string{
			"https://raw.githubusercontent.com/Chocolate4U/Iran-sing-box-rules/rule-set/geoip-ir.srs",
			"https://cdn.jsdelivr.net/gh/chocolate4u/Iran-sing-box-rules@rule-set/geoip-ir.srs",
		},
	},
}

// FuiIranRulesDir is where the downloaded rule-sets are kept.
func FuiIranRulesDir() string {
	return filepath.Join(config.GetDBFolderPath(), "rules")
}

func fuiIranPath(src fuiIranSource) string {
	return filepath.Join(FuiIranRulesDir(), src.File)
}

// FuiIranMode returns a valid mode, treating anything unknown as "none".
func FuiIranMode(value string) string {
	switch value {
	case FuiIranDirect, FuiIranBlock:
		return value
	}
	return FuiIranNone
}

// fuiIranCheckSetting rejects a bad value for one of the Iran settings.
func fuiIranCheckSetting(key, value string) error {
	if key != fuiIranDomainsKey && key != fuiIranIpsKey {
		return nil
	}
	switch value {
	case FuiIranNone, FuiIranDirect, FuiIranBlock:
		return nil
	}
	return common.NewError("invalid value for ", key, ": ", value)
}

// fuiIranState is everything the generated rules depend on.
type fuiIranState struct {
	Domains string
	Ips     string
	// Client name -> its own mode, for clients that override the server's.
	Overrides map[string]string
}

func fuiIranSettingTx(tx *gorm.DB, key string) string {
	var row model.Setting
	if err := tx.Model(model.Setting{}).Where("key = ?", key).Limit(1).Find(&row).Error; err != nil || row.Id == 0 {
		return FuiIranNone
	}
	return FuiIranMode(strings.TrimSpace(row.Value))
}

func loadFuiIranState(tx *gorm.DB) (*fuiIranState, error) {
	if tx == nil {
		return nil, common.NewError("no database")
	}
	state := &fuiIranState{
		Domains:   fuiIranSettingTx(tx, fuiIranDomainsKey),
		Ips:       fuiIranSettingTx(tx, fuiIranIpsKey),
		Overrides: map[string]string{},
	}
	var rows []struct {
		Name     string
		IranRule string
	}
	err := tx.Model(model.Client{}).Select("name, iran_rule").Where("iran_rule <> ''").Scan(&rows).Error
	if err != nil {
		return state, err
	}
	for _, row := range rows {
		if row.Name == "" {
			continue
		}
		state.Overrides[row.Name] = FuiIranMode(row.IranRule)
	}
	return state, nil
}

// active reports whether any rule would be generated.
func (st *fuiIranState) active() bool {
	if st.Domains != FuiIranNone || st.Ips != FuiIranNone {
		return true
	}
	for _, mode := range st.Overrides {
		if mode != FuiIranNone {
			return true
		}
	}
	return false
}

// fuiIranSignature summarises the state, so a save can tell whether the
// core's rules changed and it has to be restarted.
func fuiIranSignature(tx *gorm.DB) string {
	st, err := loadFuiIranState(tx)
	if err != nil {
		return "error"
	}
	names := make([]string, 0, len(st.Overrides))
	for name := range st.Overrides {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("d=" + st.Domains + ";i=" + st.Ips + ";")
	for _, name := range names {
		b.WriteString(name + "=" + st.Overrides[name] + ";")
	}
	return b.String()
}

// fuiIranRestart brings the rule files and the running core in line with a
// changed setting.
func (s *ConfigService) fuiIranRestart() {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("panic while applying Iran rules: ", r)
		}
	}()
	if st, err := loadFuiIranState(database.GetDB()); err == nil && st.active() {
		if _, err := FuiIranDownload(false); err != nil {
			logger.Warning("Iran rules: ", err)
		}
	}
	if err := s.RestartCore(); err != nil {
		logger.Warning("Iran rules: restart core: ", err)
	}
}

// FuiIranRefresh downloads the lists when they are in use (always when
// forced), and restarts the core when a list appeared that the running config
// could not include yet.
func FuiIranRefresh(force bool) error {
	st, err := loadFuiIranState(database.GetDB())
	if err != nil {
		return err
	}
	if !force && !st.active() {
		return nil
	}
	created, err := FuiIranDownload(force)
	if created && st.active() && corePtr != nil && corePtr.IsRunning() {
		cs := &ConfigService{}
		if rErr := cs.RestartCore(); rErr != nil {
			logger.Warning("Iran rules: restart core: ", rErr)
		}
	}
	return err
}

var (
	fuiIranMu       sync.Mutex
	fuiIranLastRun  time.Time
	fuiIranLastErr  string
	fuiIranLastFail time.Time
)

// FuiIranDownload refreshes the rule-set files that are missing or older than
// a day (all of them when forced). created reports that a file which did not
// exist before is now in place.
func FuiIranDownload(force bool) (created bool, err error) {
	fuiIranMu.Lock()
	defer fuiIranMu.Unlock()

	// After a failure, wait before trying again unless asked to.
	if !force && !fuiIranLastFail.IsZero() && time.Since(fuiIranLastFail) < 30*time.Minute {
		return false, nil
	}
	if err = os.MkdirAll(FuiIranRulesDir(), 0o755); err != nil {
		return false, err
	}
	var errs []string
	for _, src := range fuiIranSources {
		path := fuiIranPath(src)
		info, statErr := os.Stat(path)
		existed := statErr == nil
		if existed && !force && time.Since(info.ModTime()) < fuiIranMaxAge {
			continue
		}
		data, dlErr := fuiIranFetch(src.URLs)
		if dlErr != nil {
			errs = append(errs, src.File+": "+dlErr.Error())
			continue
		}
		if existed {
			if old, rErr := os.ReadFile(path); rErr == nil && bytes.Equal(old, data) {
				// Same list: only mark it as checked.
				now := time.Now()
				_ = os.Chtimes(path, now, now)
				continue
			}
		}
		if wErr := fuiIranWrite(path, data); wErr != nil {
			errs = append(errs, src.File+": "+wErr.Error())
			continue
		}
		logger.Info("Iran rules: updated ", src.File, " (", len(data), " bytes)")
		if !existed {
			created = true
		}
	}
	fuiIranLastRun = time.Now()
	if len(errs) > 0 {
		fuiIranLastErr = strings.Join(errs, "; ")
		fuiIranLastFail = fuiIranLastRun
		return created, common.NewError(fuiIranLastErr)
	}
	fuiIranLastErr = ""
	fuiIranLastFail = time.Time{}
	return created, nil
}

func fuiIranFetch(urls []string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	var lastErr error
	for _, url := range urls {
		resp, err := client.Get(url)
		if err != nil {
			lastErr = err
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, fuiIranMaxSize+1))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
			continue
		}
		if err = fuiIranValid(data); err != nil {
			lastErr = fmt.Errorf("%s: %v", url, err)
			continue
		}
		return data, nil
	}
	return nil, lastErr
}

// fuiIranValid checks that data is a sing-box binary rule-set: anything else
// written in its place would stop the core from starting.
func fuiIranValid(data []byte) error {
	if len(data) > fuiIranMaxSize {
		return fmt.Errorf("too large")
	}
	if len(data) < 8 || string(data[:3]) != "SRS" {
		return fmt.Errorf("not a sing-box rule-set")
	}
	return nil
}

func fuiIranWrite(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dl-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cErr := tmp.Close(); err == nil {
		err = cErr
	}
	if err == nil {
		err = os.Chmod(name, 0o644)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// FuiIranFileInfo describes one downloaded list for the panel.
type FuiIranFileInfo struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Updated int64  `json:"updated"`
}

// FuiIranStatus is what the panel shows on the Rules page.
type FuiIranStatus struct {
	Domains   string            `json:"domains"`
	Ips       string            `json:"ips"`
	Overrides int               `json:"overrides"`
	Files     []FuiIranFileInfo `json:"files"`
	LastRun   int64             `json:"lastRun"`
	LastError string            `json:"lastError"`
}

func GetFuiIranStatus() (*FuiIranStatus, error) {
	st, err := loadFuiIranState(database.GetDB())
	if err != nil {
		return nil, err
	}
	status := &FuiIranStatus{Domains: st.Domains, Ips: st.Ips, Files: []FuiIranFileInfo{}}
	for _, mode := range st.Overrides {
		if mode != "" {
			status.Overrides++
		}
	}
	for _, src := range fuiIranSources {
		file := FuiIranFileInfo{Name: src.File}
		if info, err := os.Stat(fuiIranPath(src)); err == nil {
			file.Size = info.Size()
			file.Updated = info.ModTime().Unix()
		}
		status.Files = append(status.Files, file)
	}
	fuiIranMu.Lock()
	if !fuiIranLastRun.IsZero() {
		status.LastRun = fuiIranLastRun.Unix()
	}
	status.LastError = fuiIranLastErr
	fuiIranMu.Unlock()
	return status, nil
}

// fuiApplyIranRules adds the Iran rule-sets and rules to the generated
// config. Lists that are not downloaded yet are left out, so a missing file
// never keeps the core from starting.
func fuiApplyIranRules(cfg *SingBoxConfig, db *gorm.DB) error {
	if db == nil {
		return nil
	}
	st, err := loadFuiIranState(db)
	if err != nil {
		return err
	}
	if !st.active() {
		return nil
	}
	available := map[string]string{}
	for _, src := range fuiIranSources {
		path := fuiIranPath(src)
		if data, err := os.ReadFile(path); err == nil && fuiIranValid(data) == nil {
			available[src.Tag] = path
		}
	}
	if len(available) == 0 {
		return nil
	}
	return fuiIranRules(cfg, st, available)
}

// fuiIranRules does the work of fuiApplyIranRules; available maps a rule-set
// tag to its file.
func fuiIranRules(cfg *SingBoxConfig, st *fuiIranState, available map[string]string) error {
	route := map[string]json.RawMessage{}
	if len(cfg.Route) > 0 && !isEmptyRawJSON(cfg.Route) {
		if err := json.Unmarshal(cfg.Route, &route); err != nil {
			// A route section the panel cannot read is passed through untouched.
			return nil
		}
	}

	var newRules []map[string]interface{}
	directTag := ""
	action := func(rule map[string]interface{}, mode string) map[string]interface{} {
		if mode == FuiIranBlock {
			rule["action"] = "reject"
			return rule
		}
		if directTag == "" {
			directTag = fuiIranDirectOutbound(cfg)
		}
		rule["action"] = "route"
		rule["outbound"] = directTag
		return rule
	}
	tagsFor := func(domains, ips bool) []string {
		var tags []string
		if _, ok := available[fuiIranGeositeTag]; ok && domains {
			tags = append(tags, fuiIranGeositeTag)
		}
		if _, ok := available[fuiIranGeoipTag]; ok && ips {
			tags = append(tags, fuiIranGeoipTag)
		}
		return tags
	}

	// Clients with their own choice, by mode.
	byMode := map[string][]string{}
	var overridden []string
	for name, mode := range st.Overrides {
		overridden = append(overridden, name)
		if mode != FuiIranNone {
			byMode[mode] = append(byMode[mode], name)
		}
	}
	sort.Strings(overridden)
	for _, mode := range []string{FuiIranBlock, FuiIranDirect} {
		users := byMode[mode]
		tags := tagsFor(true, true)
		if len(users) == 0 || len(tags) == 0 {
			continue
		}
		sort.Strings(users)
		newRules = append(newRules, action(map[string]interface{}{
			"auth_user": users,
			"rule_set":  tags,
		}, mode))
	}

	// The server-wide choice, for everyone without their own. Domains and IPs
	// that share a mode share a rule.
	for _, mode := range []string{FuiIranBlock, FuiIranDirect} {
		tags := tagsFor(st.Domains == mode, st.Ips == mode)
		if len(tags) == 0 {
			continue
		}
		var rule map[string]interface{}
		if len(overridden) == 0 {
			rule = map[string]interface{}{"rule_set": tags}
		} else {
			rule = map[string]interface{}{
				"type": "logical",
				"mode": "and",
				"rules": []interface{}{
					map[string]interface{}{"auth_user": overridden, "invert": true},
					map[string]interface{}{"rule_set": tags},
				},
			}
		}
		newRules = append(newRules, action(rule, mode))
	}
	if len(newRules) == 0 {
		return nil
	}

	// The rule-sets the rules refer to, unless the operator declared the same
	// tags already.
	var ruleSets []json.RawMessage
	if raw, ok := route["rule_set"]; ok && !isEmptyRawJSON(raw) {
		if err := json.Unmarshal(raw, &ruleSets); err != nil {
			return nil
		}
	}
	declared := map[string]bool{}
	for _, raw := range ruleSets {
		var fields struct {
			Tag string `json:"tag"`
		}
		if json.Unmarshal(raw, &fields) == nil {
			declared[fields.Tag] = true
		}
	}
	for _, src := range fuiIranSources {
		path, ok := available[src.Tag]
		if !ok || declared[src.Tag] {
			continue
		}
		def, err := json.Marshal(map[string]string{
			"type":   "local",
			"tag":    src.Tag,
			"format": "binary",
			"path":   path,
		})
		if err != nil {
			return err
		}
		ruleSets = append(ruleSets, def)
	}

	var rules []json.RawMessage
	if raw, ok := route["rules"]; ok && !isEmptyRawJSON(raw) {
		if err := json.Unmarshal(raw, &rules); err != nil {
			return nil
		}
	}
	at := fuiIranInsertAt(rules)
	inserted := make([]json.RawMessage, 0, len(rules)+len(newRules))
	inserted = append(inserted, rules[:at]...)
	for _, rule := range newRules {
		encoded, err := json.Marshal(rule)
		if err != nil {
			return err
		}
		inserted = append(inserted, encoded)
	}
	inserted = append(inserted, rules[at:]...)

	encodedRules, err := json.Marshal(inserted)
	if err != nil {
		return err
	}
	encodedSets, err := json.Marshal(ruleSets)
	if err != nil {
		return err
	}
	route["rules"] = encodedRules
	route["rule_set"] = encodedSets
	encodedRoute, err := json.Marshal(route)
	if err != nil {
		return err
	}
	cfg.Route = encodedRoute
	return nil
}

// fuiIranInsertAt finds where the Iran rules go: after the leading rules that
// only prepare a connection (sniffing, DNS hijacking, resolving), so that
// domains are known when they are matched, and before every routing rule.
func fuiIranInsertAt(rules []json.RawMessage) int {
	for i, raw := range rules {
		var fields struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(raw, &fields) != nil {
			return i
		}
		switch fields.Action {
		case "sniff", "hijack-dns", "resolve", "route-options":
			continue
		}
		return i
	}
	return len(rules)
}

// fuiIranDirectOutbound returns the tag of a direct outbound, adding one when
// the config has none.
func fuiIranDirectOutbound(cfg *SingBoxConfig) string {
	taken := map[string]bool{}
	for _, raw := range cfg.Outbounds {
		var fields struct {
			Type string `json:"type"`
			Tag  string `json:"tag"`
		}
		if json.Unmarshal(raw, &fields) != nil {
			continue
		}
		if fields.Type == "direct" && fields.Tag != "" {
			return fields.Tag
		}
		taken[fields.Tag] = true
	}
	for _, raw := range cfg.Endpoints {
		var fields struct {
			Tag string `json:"tag"`
		}
		if json.Unmarshal(raw, &fields) == nil {
			taken[fields.Tag] = true
		}
	}
	tag := "fui-direct"
	for i := 2; taken[tag]; i++ {
		tag = fmt.Sprintf("fui-direct-%d", i)
	}
	encoded, _ := json.Marshal(map[string]string{"type": "direct", "tag": tag})
	cfg.Outbounds = append(cfg.Outbounds, encoded)
	return tag
}
