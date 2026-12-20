package api

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strconv"
	"strings"
)

//go:embed pages/*.html
var pageFiles embed.FS
var layouts = template.Must(template.ParseFS(pageFiles, "pages/*.html"))

// html/template removes literal HTML comments. Preserve Cloudflare’s opt-out
// markers around both the mailto URL and its text with a fixed, trusted fragment.
const contactLink template.HTML = `<!--email_off--><a href="mailto:lky02@icloud.com">lky02@icloud.com</a><!--/email_off-->`

// Render only embedded text at startup. No request fields, identifiers or
// session state may enter the support or privacy pages.
func publicPage(name, chineseTitle, englishTitle string) http.HandlerFunc {
	render := func(lang, title string) []byte {
		var buf bytes.Buffer
		err := layouts.ExecuteTemplate(&buf, name+"."+lang+".html", struct {
			Title   string
			Chinese bool
			Privacy bool
			Contact template.HTML
		}{title, lang == "zh", name == "privacy", contactLink})
		if err != nil {
			panic(err)
		}
		return buf.Bytes()
	}
	zh, en := render("zh", chineseTitle), render("en", englishTitle)
	return func(w http.ResponseWriter, r *http.Request) {
		body, lang := en, "en"
		if wantsChinese(r) {
			body, lang = zh, "zh-Hans"
		}
		// Keep the address readable without client-side decoding.
		w.Header().Set("Cache-Control", "private, no-store, no-transform")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Language", lang)
		w.Header().Add("Vary", "Accept-Language")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	}
}

func wantsChinese(r *http.Request) bool {
	switch r.URL.Query().Get("lang") {
	case "zh":
		return true
	case "en":
		return false
	}
	// Prefer the first supported locale at the highest positive quality.
	var best float64
	var zh bool
	for item := range strings.SplitSeq(strings.ToLower(r.Header.Get("Accept-Language")), ",") {
		tag, param, hasParam := strings.Cut(item, ";")
		base, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
		if base != "zh" && base != "en" {
			continue
		}
		q := 1.0
		if hasParam {
			v, ok := strings.CutPrefix(strings.TrimSpace(param), "q=")
			weight, err := strconv.ParseFloat(v, 64)
			if !ok || err != nil || weight > 1 {
				continue
			}
			q = weight
		}
		if q > best {
			best, zh = q, base == "zh"
		}
	}
	return zh
}
