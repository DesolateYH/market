// Command publishsite renders the daily market-research Markdown reports into a
// standalone static site — one page per report plus a date-ordered index — that
// nginx serves at /reports/. It regenerates everything from scratch on each run,
// so it is safe to re-run after adding a report. Driven by
// scripts/publish-report.sh, which also uploads the output to the server.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// Raw HTML and unsafe URLs in the source are stripped (goldmark's safe default),
// so report Markdown cannot inject markup into the published page.
var mdToHTML = goldmark.New(goldmark.WithExtensions(extension.GFM))

const disclaimer = "本页内容由自动化研究流程生成，仅供参考，不构成投资建议。"

type report struct {
	Slug    string // 20260813, or 20260807-1210 when one day has two reports
	Date    time.Time
	MadeAt  string // 报告生成时间, as written in the report
	Title   string
	Excerpt string
	MDPath  string
	PNGPath string // empty when the day has no summary card
}

func main() {
	src := flag.String("src", "tmp_research_out", "directory holding the stock-research-YYYYMMDD folders")
	out := flag.String("out", "deploy/static/reports", "directory to write the static site into")
	flag.Parse()

	reports, err := collect(*src)
	if err != nil {
		log.Fatalf("collect reports: %v", err)
	}
	if len(reports) == 0 {
		log.Fatalf("no reports found under %s", *src)
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatalf("create output dir: %v", err)
	}
	for _, r := range reports {
		if err := renderReport(r, reports, *out); err != nil {
			log.Fatalf("render %s: %v", r.Slug, err)
		}
	}
	if err := renderIndex(reports, *out); err != nil {
		log.Fatalf("render index: %v", err)
	}
	if err := renderNav(reports, *out); err != nil {
		log.Fatalf("render nav: %v", err)
	}
	log.Printf("wrote %d reports to %s (latest %s)", len(reports), *out, reports[0].Slug)
}

func collect(srcRoot string) ([]report, error) {
	paths, err := filepath.Glob(filepath.Join(srcRoot, "stock-research-*", "市场研判报告-*.md"))
	if err != nil {
		return nil, err
	}
	var reports []report
	for _, p := range paths {
		r, err := parseReport(p)
		if err != nil {
			return nil, err
		}
		reports = append(reports, r)
	}
	// Newest first. Slugs are zero-padded dates (with an optional -HHMM), so a
	// plain string sort orders them correctly.
	sort.Slice(reports, func(i, j int) bool { return reports[i].Slug > reports[j].Slug })
	return reports, nil
}

var (
	titleRe  = regexp.MustCompile(`(?m)^# +(.+?)\s*$`)
	madeAtRe = regexp.MustCompile(`报告生成时间[：:]\s*([0-9]{4}-[0-9]{2}-[0-9]{2}[ T][0-9]{2}:[0-9]{2})`)
	linkRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	inlineRe = regexp.MustCompile("[*`_#>]+")
)

func parseReport(mdPath string) (report, error) {
	raw, err := os.ReadFile(mdPath)
	if err != nil {
		return report{}, err
	}
	base := filepath.Base(mdPath)
	slug := strings.TrimSuffix(strings.TrimPrefix(base, "市场研判报告-"), ".md")
	if len(slug) < 8 {
		return report{}, fmt.Errorf("cannot read a date out of %q", base)
	}
	date, err := time.Parse("20060102", slug[:8])
	if err != nil {
		return report{}, fmt.Errorf("cannot read a date out of %q: %w", base, err)
	}

	r := report{Slug: slug, Date: date, MDPath: mdPath}
	if m := titleRe.FindSubmatch(raw); m != nil {
		r.Title = string(m[1])
	} else {
		r.Title = "市场研判报告 " + date.Format("2006-01-02")
	}
	if m := madeAtRe.FindSubmatch(raw); m != nil {
		r.MadeAt = string(m[1])
	}
	r.Excerpt = excerpt(string(raw))

	png := filepath.Join(filepath.Dir(mdPath), "研判速览-"+slug+".png")
	if _, err := os.Stat(png); err == nil {
		r.PNGPath = png
	}
	return r, nil
}

// excerpt pulls the report's own one-line conclusion — the first quoted
// paragraph under the 一句话结论 heading — and flattens it to plain text.
func excerpt(md string) string {
	body := md
	if i := strings.Index(md, "一句话结论"); i >= 0 {
		// Start after the heading's own line, not in the middle of it.
		if j := strings.IndexByte(md[i:], '\n'); j >= 0 {
			body = md[i+j+1:]
		}
	}
	var para []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		text := strings.TrimSpace(strings.TrimPrefix(line, ">"))
		if text == "" || strings.HasPrefix(line, "#") {
			if len(para) > 0 {
				break // end of the first paragraph
			}
			continue
		}
		para = append(para, text)
	}
	flat := inlineRe.ReplaceAllString(linkRe.ReplaceAllString(strings.Join(para, " "), "$1"), "")
	flat = strings.Join(strings.Fields(flat), " ")

	const limit = 180
	if runes := []rune(flat); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return flat
}

var weekdays = [...]string{"日", "一", "二", "三", "四", "五", "六"}

func (r report) dateLabel() string {
	return r.Date.Format("2006-01-02") + " 周" + weekdays[int(r.Date.Weekday())]
}

// navLabel is the short form used in the sidebar: 08-13 周四, or 08-07 12:10 for
// the second report of a day.
func (r report) navLabel() string {
	if _, suffix, ok := strings.Cut(r.Slug, "-"); ok && len(suffix) == 4 {
		return r.Date.Format("01-02") + " " + suffix[:2] + ":" + suffix[2:]
	}
	return r.Date.Format("01-02") + " 周" + weekdays[int(r.Date.Weekday())]
}

const baseCSS = `*{box-sizing:border-box}body{font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",Segoe UI,sans-serif;
line-height:1.75;color:#0f172a;background:#f6f7f9;margin:0;-webkit-text-size-adjust:100%}
a{color:#1d4ed8}main{max-width:880px;margin:0 auto;padding:1.5rem 1rem 4rem}
footer{max-width:880px;margin:0 auto;padding:1.5rem 1rem 3rem;color:#94a3b8;font-size:13px;border-top:1px solid #e2e8f0}`

// navScript pulls in the shared sidebar; see renderNav.
const navScript = `<script src="/reports/nav.js"></script>`

const reportCSS = baseCSS + `
article{background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:1.5rem}
article h1{font-size:24px;line-height:1.4;border-bottom:2px solid #e2e8f0;padding-bottom:.6rem;margin-top:0}
article h2{font-size:20px;margin-top:2.2rem;padding-top:.6rem;border-top:1px solid #f1f5f9}
article h3{font-size:17px;margin-top:1.6rem}article h4{font-size:15px;color:#334155}
blockquote{margin:1rem 0;padding:.6rem 1rem;background:#f8fafc;border-left:3px solid #cbd5e1;color:#334155}
blockquote p{margin:.5rem 0}
table{display:block;overflow-x:auto;white-space:nowrap;border-collapse:collapse;margin:1rem 0;font-size:13px}
th,td{border:1px solid #e2e8f0;padding:.4rem .6rem;text-align:left}th{background:#f8fafc}
code{background:#f1f5f9;padding:.1rem .3rem;border-radius:4px;font-size:.9em}
pre{background:#f8fafc;padding:1rem;overflow-x:auto;border-radius:8px}
img{max-width:100%;height:auto}figure{margin:0 0 1.5rem}
figure img{border:1px solid #e2e8f0;border-radius:8px;display:block}
hr{border:0;border-top:1px solid #e2e8f0;margin:2rem 0}
@media(max-width:600px){article{padding:1rem;border-radius:0;border-left:0;border-right:0}main{padding:0}}`

const indexCSS = baseCSS + `
header{max-width:880px;margin:0 auto;padding:1rem 1rem 1.5rem}
header h1{font-size:26px;margin:0 0 .4rem}header p{margin:0;color:#64748b;font-size:14px}
.row{display:flex;gap:1rem;align-items:flex-start;background:#fff;border:1px solid #e2e8f0;border-radius:12px;
padding:1rem;margin-bottom:.85rem;text-decoration:none;color:inherit;transition:border-color .15s,transform .15s}
.row:hover{border-color:#1d4ed8;transform:translateY(-1px)}
.thumb{flex:0 0 108px}.thumb img{width:108px;border:1px solid #e2e8f0;border-radius:6px;display:block}
.date{font-size:13px;color:#64748b;font-variant-numeric:tabular-nums}
.badge{display:inline-block;background:#1d4ed8;color:#fff;border-radius:4px;padding:0 .35rem;margin-left:.4rem;font-size:11px}
.title{font-weight:600;margin:.2rem 0 .35rem;font-size:16px;line-height:1.45}
.excerpt{margin:0;color:#475569;font-size:13.5px;line-height:1.65}
@media(max-width:600px){.thumb{display:none}}`

// navSystems are the other things running on this host. Keep in sync with the
// cards in deploy/static/hub/index.html — the sidebar and the hub page are the
// only two places the system list is written down.
var navSystems = []navItem{
	{"/", "股票投研系统"},
	{"/sg-furniture/", "家园家具规划器"},
	{"http://example.com:3002", "拼豆点阵图"},
	{"/wolf/", "狼毛调色器"},
}

type navItem struct {
	Href  string `json:"href"`
	Label string `json:"label"`
}

const navCSS = `html.sn-open body{padding-left:236px}
/* Painted from the stylesheet, so the sidebar strip is there on the first paint
   instead of appearing when the script finishes building #sitenav — a report
   page is ~145KB and DOMContentLoaded is late enough to read as a flicker. */
html.sn-open::before{content:'';position:fixed;top:0;left:0;bottom:0;width:236px;background:#0f172a;z-index:49}
#sitenav{position:fixed;top:0;left:0;bottom:0;width:236px;background:#0f172a;color:#cbd5e1;
display:flex;flex-direction:column;font-size:13.5px;z-index:50;transition:transform .18s ease}
html.sn-closed #sitenav{transform:translateX(-236px)}
.sn-head{display:flex;align-items:center;gap:.5rem;padding:.85rem 1rem;border-bottom:1px solid #1e293b;flex:0 0 auto}
.sn-brand{color:#fff;font-weight:600;text-decoration:none;font-size:15px;flex:1}
.sn-toggle{background:transparent;border:1px solid #334155;color:#94a3b8;border-radius:6px;
width:26px;height:26px;line-height:1;cursor:pointer;font-size:15px;padding:0;flex:0 0 auto}
.sn-toggle:hover{color:#fff;border-color:#64748b}
.sn-body{overflow-y:auto;padding:.3rem 0 2rem;flex:1 1 auto}
.sn-group{color:#64748b;font-size:11.5px;letter-spacing:.06em;padding:.9rem 1rem .35rem}
.sn-grp{display:flex;align-items:center;gap:.4rem;width:100%;background:transparent;border:0;cursor:pointer;
font:inherit;color:#64748b;font-size:11.5px;letter-spacing:.06em;padding:.9rem 1rem .35rem;text-align:left}
.sn-grp:hover{color:#cbd5e1}
.sn-caret{margin-left:auto;font-size:10px;transition:transform .15s}
.sn-grp[aria-expanded="true"] .sn-caret{transform:rotate(90deg)}
#sitenav a.sn-item{display:block;padding:.34rem 1rem;color:#cbd5e1;text-decoration:none;
border-left:2px solid transparent;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
#sitenav a.sn-item:hover{background:#1e293b;color:#fff}
#sitenav a.sn-item.on{background:#1d4ed8;color:#fff;border-left-color:#93b4fd}
.sn-open-btn{position:fixed;top:.7rem;left:.7rem;z-index:49;width:34px;height:34px;border-radius:8px;
background:#0f172a;color:#e2e8f0;border:0;cursor:pointer;font-size:16px;line-height:34px;padding:0;
box-shadow:0 1px 4px rgba(15,23,42,.25);display:none}
html.sn-closed .sn-open-btn{display:block}
/* Keep the floating open button off the first heading. */
html.sn-closed main{padding-top:3.4rem}
@media(max-width:900px){html.sn-open body{padding-left:0}#sitenav{box-shadow:0 0 24px rgba(15,23,42,.35)}}`

// navJS complements the sidebar markup that every page ships inline (see
// navMarkup): it injects the stylesheet, restores the collapsed states, wires the
// two toggles, and fills the folded report list on pages that ship it empty.
// Building the sidebar from script instead would leave its links missing until
// DOMContentLoaded, which on a ~145KB report page reads as the nav flickering out.
const navJS = `// Generated by backend/tools/publishsite — do not edit by hand.
(function () {
  var REPORTS = __REPORTS__;
  var KEY = 'sitenav:collapsed', RKEY = 'sitenav:reports';
  var root = document.documentElement;

  var stored = null;
  try { stored = localStorage.getItem(KEY); } catch (e) {}
  // Narrow screens start collapsed; a stored choice always wins.
  setCollapsed(stored === null ? window.innerWidth < 900 : stored === '1');

  var style = document.createElement('style');
  style.textContent = __CSS__;
  document.head.appendChild(style);

  function setCollapsed(v) {
    root.classList.toggle('sn-closed', v);
    root.classList.toggle('sn-open', !v);
    try { localStorage.setItem(KEY, v ? '1' : '0'); } catch (e) {}
  }

  function setReports(v) {
    var box = document.getElementById('sn-reports');
    var btn = document.getElementById('sn-rtoggle');
    if (!box || !btn) return;
    btn.setAttribute('aria-expanded', v ? 'true' : 'false');
    box.hidden = !v;
  }

  // Delegated so the toggles work from the moment this script runs, before the
  // rest of the document has been parsed.
  document.addEventListener('click', function (e) {
    for (var el = e.target; el && el !== document; el = el.parentNode) {
      if (el.id === 'sn-close') return setCollapsed(true);
      if (el.id === 'sn-open') return setCollapsed(false);
      if (el.id === 'sn-rtoggle') {
        var box = document.getElementById('sn-reports');
        if (!box) return;
        var open = box.hidden;
        setReports(open);
        try { localStorage.setItem(RKEY, open ? '1' : '0'); } catch (e2) {}
        return;
      }
    }
  });

  function ready() {
    var box = document.getElementById('sn-reports');
    // The report pages bake the list in; the hub page ships the box empty.
    if (box && !box.children.length) {
      [{href: '/reports/', label: '全部报告'}].concat(REPORTS).forEach(function (it) {
        var a = document.createElement('a');
        a.className = 'sn-item';
        a.href = it.href;
        a.textContent = it.label;
        box.appendChild(a);
      });
    }
    var here = location.pathname;
    var items = document.querySelectorAll('#sitenav a.sn-item');
    for (var i = 0; i < items.length; i++) {
      if (items[i].getAttribute('href') === here) items[i].classList.add('on');
    }
    var open = false;
    try { open = localStorage.getItem(RKEY) === '1'; } catch (e) {}
    if (open) setReports(true);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', ready);
  } else {
    ready();
  }
})();
`

// navMarkup is the sidebar itself, inlined into every generated page so it paints
// with the document. The hub page carries a hand-maintained copy — keep the two in
// step (deploy/static/hub/index.html).
func navMarkup(reports []report, active string) string {
	var b strings.Builder
	b.WriteString(`<aside id="sitenav"><div class="sn-head">` +
		`<a class="sn-brand" href="/hub/">服务总览</a>` +
		`<button class="sn-toggle" type="button" id="sn-close" title="收起导航">‹</button></div>` +
		`<nav class="sn-body">`)
	b.WriteString(navLink(navItem{"/hub/", "首页 · 服务总览"}, active))
	b.WriteString(`<button class="sn-grp" type="button" id="sn-rtoggle" aria-expanded="false">` +
		`<span>市场研判报告</span><span class="sn-caret">▶</span></button><div id="sn-reports" hidden>`)
	b.WriteString(navLink(navItem{"/reports/", "全部报告"}, active))
	for _, r := range reports {
		b.WriteString(navLink(navItem{"/reports/" + r.Slug + "/", r.navLabel()}, active))
	}
	b.WriteString(`</div><div class="sn-group">其它系统</div>`)
	for _, s := range navSystems {
		b.WriteString(navLink(s, active))
	}
	return b.String() + `</nav></aside>` +
		`<button class="sn-open-btn" type="button" id="sn-open" title="展开导航">☰</button>`
}

func navLink(it navItem, active string) string {
	cls := "sn-item"
	if it.Href == active {
		cls += " on"
	}
	return fmt.Sprintf(`<a class="%s" href="%s">%s</a>`,
		cls, html.EscapeString(it.Href), html.EscapeString(it.Label))
}

func renderNav(reports []report, outRoot string) error {
	items := make([]navItem, 0, len(reports))
	for _, r := range reports {
		items = append(items, navItem{Href: "/reports/" + r.Slug + "/", Label: r.navLabel()})
	}
	reportsJSON, err := json.Marshal(items)
	if err != nil {
		return err
	}
	cssJSON, err := json.Marshal(navCSS)
	if err != nil {
		return err
	}
	js := strings.NewReplacer(
		"__REPORTS__", string(reportsJSON),
		"__CSS__", string(cssJSON),
	).Replace(navJS)
	return os.WriteFile(filepath.Join(outRoot, "nav.js"), []byte(js), 0o644)
}

func renderReport(r report, all []report, outRoot string) error {
	dir := filepath.Join(outRoot, r.Slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	raw, err := os.ReadFile(r.MDPath)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := mdToHTML.Convert(raw, &body); err != nil {
		return err
	}

	var card string
	if r.PNGPath != "" {
		png, err := os.ReadFile(r.PNGPath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "card.png"), png, 0o644); err != nil {
			return err
		}
		card = `<figure><img src="card.png" alt="研判速览"></figure>`
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html lang="zh"><head><meta charset="utf-8">`+
		`<meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<title>%s</title>%s<style>%s</style></head><body>`,
		html.EscapeString(r.Title), navScript, reportCSS)
	b.WriteString(navMarkup(all, "/reports/"+r.Slug+"/"))
	fmt.Fprintf(&b, `<main><article>%s%s</article></main>`, card, body.String())
	fmt.Fprintf(&b, `<footer>%s</footer></body></html>`, html.EscapeString(disclaimer))
	return os.WriteFile(filepath.Join(dir, "index.html"), []byte(b.String()), 0o644)
}

func renderIndex(reports []report, outRoot string) error {
	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html lang="zh"><head><meta charset="utf-8">`+
		`<meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<title>市场研判报告</title>%s<style>%s</style></head><body>`, navScript, indexCSS)
	b.WriteString(navMarkup(reports, "/reports/"))
	fmt.Fprintf(&b, `<header><h1>市场研判报告</h1><p>A股 / 港股 / 美股 / 公募基金与 ETF，共 %d 期，最新在最前。</p></header><main>`,
		len(reports))

	for i, r := range reports {
		badge := ""
		if i == 0 {
			badge = `<span class="badge">最新</span>`
		}
		thumb := ""
		if r.PNGPath != "" {
			thumb = fmt.Sprintf(`<div class="thumb"><img src="%s/card.png" loading="lazy" alt=""></div>`, r.Slug)
		}
		madeAt := ""
		if r.MadeAt != "" {
			madeAt = " · 生成于 " + r.MadeAt
		}
		fmt.Fprintf(&b, `<a class="row" href="%s/">%s<div><div class="date">%s%s%s</div>`+
			`<div class="title">%s</div><p class="excerpt">%s</p></div></a>`,
			r.Slug, thumb,
			html.EscapeString(r.dateLabel()), html.EscapeString(madeAt), badge,
			html.EscapeString(r.Title), html.EscapeString(r.Excerpt))
	}

	fmt.Fprintf(&b, `</main><footer>%s</footer></body></html>`, html.EscapeString(disclaimer))
	return os.WriteFile(filepath.Join(outRoot, "index.html"), []byte(b.String()), 0o644)
}
