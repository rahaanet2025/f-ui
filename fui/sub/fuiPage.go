package sub

// F-UI: the client's own page. Opening a subscription link in a browser shows
// who the subscription belongs to, how much is used and when it ends, the
// subscription links in each Iran-routing variant with QR codes and one-tap
// import buttons, every config on its own, and the apps to use on each system.
// Apps fetching the same link get the subscription as before.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/util"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
)

//go:embed fuiPage.html
var fuiPageHTML string

var fuiPageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{
	"t": fuiT,
}).Parse(fuiPageHTML))

// fuiIsBrowser tells a person's browser from an app fetching the
// subscription: browsers ask for HTML and call themselves Mozilla.
func fuiIsBrowser(r *http.Request) bool {
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html") && strings.HasPrefix(r.UserAgent(), "Mozilla/")
}

// fuiBaseURL is the subscription link as the user reached it, without query.
func (s *SubHandler) fuiBaseURL(c *gin.Context, subId string) string {
	if subURI, err := s.SettingService.GetSubURI(); err == nil && subURI != "" {
		if !strings.HasSuffix(subURI, "/") {
			subURI += "/"
		}
		return subURI + url.PathEscape(subId)
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := c.GetHeader("X-Forwarded-Proto"); proto == "https" || proto == "http" {
		scheme = proto
	}
	return scheme + "://" + c.Request.Host + c.Request.URL.EscapedPath()
}

// fuiHeaders adds what F-UI sends with every subscription: the page's
// address, which Happ and Hiddify show as the profile's website, and for
// plain links a Happ routing profile when the link asks for one.
func (s *SubHandler) fuiHeaders(c *gin.Context, subId string, format string) {
	c.Writer.Header().Set("Profile-Web-Page-Url", s.fuiBaseURL(c, subId))
	// Without ?format the same link is the page for a browser.
	if _, isFormat := c.GetQuery("format"); !isFormat {
		c.Writer.Header().Add("Vary", "Accept")
	}
	mode, ok := fuiIranVariant(c.GetQuery("iran"))
	if !ok || format == "json" || format == "clash" {
		return
	}
	c.Writer.Header().Set("Routing", fuiIranHappRouting(mode))
}

// fuiApplyVariant adds the Iran rules a JSON or Clash link asks for.
func fuiApplyVariant(c *gin.Context, format string, result *string) (*string, error) {
	mode, ok := fuiIranVariant(c.GetQuery("iran"))
	if !ok || result == nil {
		return result, nil
	}
	var out string
	var err error
	switch format {
	case "json":
		out, err = fuiIranJSON(*result, mode)
	case "clash":
		out, err = fuiIranClash(*result, mode)
	default:
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// fuiServePage answers with the page when a browser opens the link, or for
// ?format=page. It reports whether it answered.
func (s *SubHandler) fuiServePage(c *gin.Context, subId string, format string, isFormat bool) bool {
	if isFormat && format != "page" {
		return false
	}
	if !isFormat && !fuiIsBrowser(c.Request) {
		return false
	}
	client := &model.Client{}
	if err := database.GetDB().Model(model.Client{}).Where("name = ?", subId).First(client).Error; err != nil {
		// The same answer as any subscription that cannot be served, so the
		// page tells a prober nothing about which names exist.
		c.String(http.StatusBadRequest, "Error!")
		return true
	}
	page, err := s.fuiPageData(c, client)
	if err == nil {
		var buf bytes.Buffer
		if err = fuiPageTemplate.Execute(&buf, page); err == nil {
			h := c.Writer.Header()
			h.Set("Cache-Control", "no-store")
			h.Set("Vary", "User-Agent, Accept")
			h.Set("X-Robots-Tag", "noindex, nofollow")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			c.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
			return true
		}
	}
	logger.Error("subscription page: ", err)
	c.String(http.StatusInternalServerError, "Error!")
	return true
}

type fuiPageLink struct {
	URL  string
	QR   template.HTML
	Kind string
}

type fuiPageImport struct {
	App  string
	Link template.URL
}

type fuiPageVariant struct {
	Mode    string
	Main    fuiPageLink
	JSON    fuiPageLink
	Clash   fuiPageLink
	Imports []fuiPageImport
}

type fuiPageConfig struct {
	Name     string
	Protocol string
	URI      string
	QR       template.HTML
}

type fuiPageTelegram struct {
	Name string
	URL  string
	Open template.URL
	QR   template.HTML
}

type fuiPage struct {
	Lang        string
	Title       string
	Name        string
	Status      string
	Used        string
	UsedFa      string
	Total       string
	TotalFa     string
	Left        string
	LeftFa      string
	Percent     int
	Unlimited   bool
	Up          string
	UpFa        string
	Down        string
	DownFa      string
	ExpiryEn    string
	ExpiryFa    string
	DaysLeft    int64
	DaysLeftFa  string
	NoExpiry    bool
	FirstUse    bool
	Default     string
	Variants    []fuiPageVariant
	Configs     []fuiPageConfig
	Telegram    []fuiPageTelegram
	Enabled     bool
	ServerRules bool
}

func (s *SubHandler) fuiPageData(c *gin.Context, client *model.Client) (*fuiPage, error) {
	base := s.fuiBaseURL(c, client.Name)
	title := client.Remark
	if title == "" {
		title = client.Name
	}
	page := &fuiPage{
		Lang:    "en",
		Title:   title,
		Name:    client.Name,
		Enabled: client.Enable,
	}
	if strings.HasPrefix(strings.ToLower(c.GetHeader("Accept-Language")), "fa") {
		page.Lang = "fa"
	}

	// Usage
	used := client.Up + client.Down
	page.Used = fuiBytes(used)
	page.UsedFa = fuiFaDigits(page.Used)
	page.Up = fuiBytes(client.Up)
	page.Down = fuiBytes(client.Down)
	page.UpFa = fuiFaDigits(page.Up)
	page.DownFa = fuiFaDigits(page.Down)
	if client.Volume > 0 {
		page.Total = fuiBytes(client.Volume)
		left := client.Volume - used
		if left < 0 {
			left = 0
		}
		page.Left = fuiBytes(left)
		page.Percent = int(used * 100 / client.Volume)
		if page.Percent > 100 {
			page.Percent = 100
		}
	} else {
		page.Unlimited = true
	}
	page.TotalFa = fuiFaDigits(page.Total)
	page.LeftFa = fuiFaDigits(page.Left)

	// Expiry, in the panel's time zone
	now := time.Now()
	loc, err := s.SettingService.GetTimeLocation()
	if err != nil || loc == nil {
		loc = time.Local
	}
	switch {
	case client.Expiry > 0:
		end := time.Unix(client.Expiry, 0).In(loc)
		page.ExpiryEn = end.Format("2 Jan 2006")
		jy, jm, jd := fuiJalali(end.Year(), int(end.Month()), end.Day())
		page.ExpiryFa = fuiFaDigits(fmt.Sprintf("%d %s %d", jd, fuiJalaliMonths[jm-1], jy))
		if left := client.Expiry - now.Unix(); left > 0 {
			page.DaysLeft = (left + 86399) / 86400
		}
		page.DaysLeftFa = fuiFaDigits(fmt.Sprint(page.DaysLeft))
	case client.DelayStart:
		page.FirstUse = true
	default:
		page.NoExpiry = true
	}

	switch {
	case client.Enable:
		page.Status = "active"
	case client.Expiry > 0 && client.Expiry <= now.Unix():
		page.Status = "expired"
	case client.Volume > 0 && used >= client.Volume:
		page.Status = "depleted"
	default:
		page.Status = "disabled"
	}

	// Iran variants; the one shown first follows the server's own choice.
	page.Default = fuiIranNone
	if all, err := s.SettingService.GetAllSetting(); err == nil {
		switch (*all)["fuiIranDomains"] {
		case fuiIranDirect, fuiIranBlock:
			page.Default = (*all)["fuiIranDomains"]
			page.ServerRules = true
		}
	}
	if !client.Enable {
		return page, nil
	}
	name := url.QueryEscape(title)
	for _, mode := range []string{fuiIranDirect, fuiIranBlock, fuiIranNone} {
		main := base + "?iran=" + mode
		jsonURL := base + "?format=json&iran=" + mode
		clashURL := base + "?format=clash&iran=" + mode
		happURL := base + "?format=happ&iran=" + mode
		v := fuiPageVariant{
			Mode:  mode,
			Main:  fuiPageLink{URL: main, QR: fuiQR(main), Kind: "main"},
			JSON:  fuiPageLink{URL: jsonURL, QR: fuiQR(jsonURL), Kind: "json"},
			Clash: fuiPageLink{URL: clashURL, QR: fuiQR(clashURL), Kind: "clash"},
			Imports: []fuiPageImport{
				{"Hiddify", template.URL("hiddify://import/" + jsonURL + "#" + name)},
				{"Happ", template.URL("happ://add/" + happURL)},
				{"v2rayNG", template.URL("v2rayng://install-config?url=" + url.QueryEscape(main) + "&name=" + name)},
				{"Streisand", template.URL("streisand://import/" + main + "#" + name)},
				{"sing-box", template.URL("sing-box://import-remote-profile?url=" + url.QueryEscape(jsonURL) + "#" + name)},
				{"Clash", template.URL("clash://install-config?url=" + url.QueryEscape(clashURL) + "&name=" + name)},
			},
		}
		page.Variants = append(page.Variants, v)
	}

	// Every config on its own: the panel's own links and external ones, not
	// external subscriptions, which would have to be fetched.
	raw, err := dropDisabledLinks(client.Links)
	if err == nil {
		var links []Link
		if json.Unmarshal(raw, &links) == nil {
			for _, link := range links {
				if link.Type != "local" && link.Type != "external" {
					continue
				}
				uri := strings.TrimSpace(link.Uri)
				if uri == "" {
					continue
				}
				if util.IsTelegramProxyLink(uri) {
					open := "tg://proxy?" + uri[strings.Index(uri, "?")+1:]
					page.Telegram = append(page.Telegram, fuiPageTelegram{
						Name: link.Remark,
						URL:  uri,
						Open: template.URL(open),
						QR:   fuiQR(uri),
					})
					continue
				}
				page.Configs = append(page.Configs, fuiPageConfig{
					Name:     fuiLinkName(uri, link.Remark),
					Protocol: fuiLinkProtocol(uri),
					URI:      uri,
					QR:       fuiQR(uri),
				})
			}
		}
	}
	return page, nil
}

func fuiLinkProtocol(uri string) string {
	if scheme, _, ok := strings.Cut(uri, "://"); ok {
		return strings.ToLower(scheme)
	}
	return ""
}

func fuiLinkName(uri, remark string) string {
	if i := strings.LastIndex(uri, "#"); i >= 0 && i < len(uri)-1 {
		if name, err := url.PathUnescape(uri[i+1:]); err == nil && strings.TrimSpace(name) != "" {
			return name
		}
	}
	if remark != "" {
		return remark
	}
	return fuiLinkProtocol(uri)
}

// fuiQR draws content as an inline SVG QR code, or nothing when it does not
// fit in one.
func fuiQR(content string) template.HTML {
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return ""
	}
	q.DisableBorder = true
	bits := q.Bitmap()
	n := len(bits)
	const quiet = 2
	var path strings.Builder
	for y, row := range bits {
		for x := 0; x < len(row); {
			if !row[x] {
				x++
				continue
			}
			start := x
			for x < len(row) && row[x] {
				x++
			}
			fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start+quiet, y+quiet, x-start, x-start)
		}
	}
	size := n + 2*quiet
	return template.HTML(fmt.Sprintf(
		`<svg class="qr" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="QR"><rect width="%d" height="%d" fill="#fff"/><path d="%s" fill="#15191b"/></svg>`,
		size, size, size, size, path.String()))
}

func fuiBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

var fuiFaDigitReplacer = strings.NewReplacer(
	"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
	"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹", ".", "٫",
)

func fuiFaDigits(s string) string {
	return fuiFaDigitReplacer.Replace(s)
}

var fuiJalaliMonths = []string{
	"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
	"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
}

// fuiJalali converts a Gregorian date to the Persian (Jalali) calendar.
func fuiJalali(gy, gm, gd int) (int, int, int) {
	gdm := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 + gd + gdm[gm-1]
	jy := -1595 + 33*(days/12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	var jm, jd int
	if days < 186 {
		jm = 1 + days/31
		jd = 1 + days%31
	} else {
		jm = 7 + (days-186)/30
		jd = 1 + (days-186)%30
	}
	return jy, jm, jd
}

// fuiT renders a string in both languages; the page shows the one chosen.
func fuiT(key string, args ...interface{}) template.HTML {
	pair, ok := fuiStrings[key]
	if !ok {
		return template.HTML(template.HTMLEscapeString(key))
	}
	fa, en := pair[0], pair[1]
	if len(args) > 0 {
		fa = strings.ReplaceAll(fa, "{n}", fuiFaDigits(fmt.Sprint(args[0])))
		en = strings.ReplaceAll(en, "{n}", fmt.Sprint(args[0]))
	}
	return template.HTML(`<span lang="fa">` + template.HTMLEscapeString(fa) + `</span><span lang="en">` + template.HTMLEscapeString(en) + `</span>`)
}
