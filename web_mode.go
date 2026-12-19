package main

// ---- Web mode: a textual web browser for .website files and the internet -----------------------
//
// Web mode (the owner asked, 19 Dec 2026) lists the websites in the web
// folder (~/web: .website files, and folders of HTML pages, which become a
// .website file when opened), and shows a site as text, in Emberistal
// colours, every line centred. A link to another page of the site just
// switches to that page; a link to the internet opens that page here as
// text; a video (YouTube and other sites) plays in a small floating window
// over sy (web_video.go).
//
// A .website file can be edited completely from here (web_edit.go): E the
// page's markup, S its CSS (the site's and the page's own, as one text), A the
// whole .website file. The CSS of the page showing is beside it (C hides it).
// Every change is saved, and the site's web pages are written again.
//
// No function keys (the owner asked, 19 Dec 2026).
//
//	The list   ↑↓ choose · Enter open · type to search · Ctrl+L address · Ctrl+N new website · Ctrl+R look again
//	A page     ↑↓ PgUp PgDn Space scroll · Tab / Shift+Tab links · Enter follow · Backspace or Alt+← back · Alt+→ forward
//	           [ ] the site's pages · P all pages · E markup · S CSS · A the whole file · N new page · D delete page
//	           C the CSS beside it · V play the chosen link as a video · R load again · Ctrl+L address · Esc the list
//	           W edit on the page: no markup or CSS to type (web_page.go, web_look.go)
//	A video    Alt+P pause · Alt+, Alt+. 10 s back / on · Alt+- Alt+= quieter / louder · Alt+F full screen · Alt+X stop

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"
)

const webMode = 11 // its place in modes

func (m *Model) inWeb() bool { return m.mode == webMode }

type webEntry struct {
	path   string
	name   string
	folder bool
	pages  int
	at     time.Time
}

type webPlace struct {
	path, addr, page string
	scroll           int
}

type webDoc struct {
	path   string // its .website file ("" for a page from the internet)
	addr   string // a page from the internet: its address
	site   *site
	page   string
	scroll int
	link   int // the chosen link (-1: none)

	lay    *webLayout
	layFor string // what the layout was made for: page, width and version
	ver    int
}

type webInput struct {
	what string // "go", "new site", "new page"
	text []rune
	pos  int // the cursor, in letters
}

type webState struct {
	entries  []webEntry
	sel, top int
	query    string

	doc       *webDoc
	back, fwd []webPlace
	cache     map[string]*site // pages from the internet seen this time

	input   *webInput
	edit    *webEditor
	pe      *webPageEdit // editing on the page (web_page.go)
	css     bool         // the CSS beside the page
	cssTop  int
	delAsk  string // D was pressed once on this page
	loading string // an address being fetched
	video   *webVideo

	colX, colW, bodyY int // where the page's column was drawn, for clicks
	listY             int // where the list's first row was drawn
}

func (m *Model) wb() *webState {
	if m.web == nil {
		m.web = &webState{css: true, cache: map[string]*site{}}
		m.webScan()
		if p := loadSettings()["web last"]; p != "" && fileExists(p) {
			m.webOpenFile(p, false)
		}
	}
	return m.web
}

func (m *Model) enterWeb() tea.Cmd {
	w := m.wb()
	m.showTree, m.treeFocus = false, false
	m.webScan()
	if w.doc != nil {
		m.say(modes[webMode].Icon() + "  Web mode. Tab chooses a link · Enter follows it · E markup · S CSS · Esc the list of websites · ? keys.")
	} else {
		m.say(fmt.Sprintf("%s  Web mode. %s in %s. Enter opens one · Ctrl+L an address · Ctrl+N a new website · ? keys.", modes[webMode].Icon(), plural(len(w.entries), "website"), shortPath(webDir())))
	}
	return nil
}

func (m *Model) leaveWeb() {
	if m.web != nil && m.web.edit != nil {
		m.webEditClose(true) // what was being written is kept
	}
}

// webScan lists the web folder: .website files, and folders of HTML pages
// that are not a .website file's own web pages.
func (m *Model) webScan() {
	w := m.web
	if w == nil {
		return
	}
	dir := webDir()
	ents, _ := os.ReadDir(dir)
	var out []webEntry
	have := map[string]bool{}
	for _, e := range ents {
		if !e.IsDir() && sitePath(e.Name()) {
			have[strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))] = true
		}
	}
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		switch {
		case !e.IsDir() && sitePath(e.Name()):
			n := 0
			if s, err := loadSite(p); err == nil {
				n = len(s.Pages)
			}
			out = append(out, webEntry{path: p, name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), pages: n, at: info.ModTime()})
		case e.IsDir():
			if have[e.Name()] || fileExists(filepath.Join(p, siteExportMark)) {
				continue // a .website file's own web pages
			}
			if n := folderHasHTML(p); n > 0 {
				out = append(out, webEntry{path: p, name: e.Name(), folder: true, pages: n, at: info.ModTime()})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	w.entries = out
	w.sel = max(0, min(w.sel, len(w.rows())-1))
}

// rows are the entries the search lets through.
func (w *webState) rows() []webEntry {
	if w.query == "" {
		return w.entries
	}
	q := strings.ToLower(w.query)
	var out []webEntry
	for _, e := range w.entries {
		if strings.Contains(strings.ToLower(e.name), q) {
			out = append(out, e)
		}
	}
	return out
}

// ---- opening -------------------------------------------------------------------------------

// webOpenFile opens a .website file. remember: put the page showing now in the history.
func (m *Model) webOpenFile(path string, remember bool) bool {
	w := m.web
	s, err := loadSite(path)
	if err != nil {
		m.sayErr("Could not open " + shortPath(path) + ": " + err.Error())
		return false
	}
	if remember {
		m.webRemember()
	}
	abs, _ := filepath.Abs(path)
	w.doc = &webDoc{path: abs, site: s, page: s.Home, link: -1}
	w.delAsk = ""
	saveSetting("web last", abs)
	return true
}

// webOpenFolder makes a folder of HTML pages into a .website file in the web folder, and opens it.
func (m *Model) webOpenFolder(dir string) {
	s, err := siteFromFolder(dir)
	if err != nil {
		m.sayErr("No HTML pages in " + shortPath(dir) + ".")
		return
	}
	out := freeSitePath(webDir(), siteName(filepath.Base(dir)))
	if err := saveSite(out, s); err != nil {
		m.sayErr("Could not write the .website file: " + err.Error())
		return
	}
	m.webOpenFile(out, true)
	m.webScan()
	m.say(fmt.Sprintf("Made %s from %s: %s, every link between them now a page switch. E edits a page · S its CSS.", shortPath(out), shortPath(dir)+"/", plural(len(s.Pages), "page")))
}

// webOpenedFile: a .website file opened in Text mode goes to Web mode.
func (m *Model) webOpenedFile(path string) tea.Cmd {
	cmd := m.setMode(webMode)
	m.wb()
	if m.webOpenFile(path, m.web.doc != nil) {
		m.say("Opened " + filepath.Base(path) + " in Web mode. E edits the page's markup · S its CSS · A the whole file · Esc the list.")
	}
	return cmd
}

// webRemember puts the page showing now in the history (Backspace comes back to it).
func (m *Model) webRemember() {
	w := m.web
	if w.doc == nil {
		return
	}
	w.back = append(w.back, webPlace{path: w.doc.path, addr: w.doc.addr, page: w.doc.page, scroll: w.doc.scroll})
	if len(w.back) > 200 {
		w.back = w.back[1:]
	}
	w.fwd = nil
}

func (m *Model) webPlaceNow() webPlace {
	d := m.web.doc
	return webPlace{path: d.path, addr: d.addr, page: d.page, scroll: d.scroll}
}

// webGoPlace shows a place from the history.
func (m *Model) webGoPlace(p webPlace) tea.Cmd {
	w := m.web
	switch {
	case p.path != "":
		if w.doc == nil || w.doc.path != p.path {
			s, err := loadSite(p.path)
			if err != nil {
				m.sayErr("That website is gone: " + shortPath(p.path))
				return nil
			}
			w.doc = &webDoc{path: p.path, site: s}
		}
	case p.addr != "":
		s := w.cache[p.addr]
		if s == nil {
			return m.webFetchCmd(p.addr, false)
		}
		w.doc = &webDoc{addr: p.addr, site: s}
	}
	w.doc.page, w.doc.scroll, w.doc.link = p.page, p.scroll, -1
	return nil
}

func (m *Model) webBack() tea.Cmd {
	w := m.web
	if len(w.back) == 0 {
		m.say("Nothing to go back to.")
		return nil
	}
	p := w.back[len(w.back)-1]
	w.back = w.back[:len(w.back)-1]
	if w.doc != nil {
		w.fwd = append(w.fwd, m.webPlaceNow())
	}
	return m.webGoPlace(p)
}

func (m *Model) webForward() tea.Cmd {
	w := m.web
	if len(w.fwd) == 0 {
		m.say("Nothing to go forward to.")
		return nil
	}
	p := w.fwd[len(w.fwd)-1]
	w.fwd = w.fwd[:len(w.fwd)-1]
	if w.doc != nil {
		w.back = append(w.back, m.webPlaceNow())
	}
	return m.webGoPlace(p)
}

// webShowPage switches to a page of the open site (frag: the place on it).
func (m *Model) webShowPage(p *sitePage, frag string) {
	d := m.web.doc
	if p != nil && p.Name != d.page {
		m.webRemember()
		d.page, d.scroll, d.link = p.Name, 0, -1
		m.web.delAsk = ""
	}
	if frag != "" {
		if L := m.webLayout(); L != nil {
			if r, ok := L.anchors[frag]; ok {
				d.scroll = max(0, r-1)
			}
		}
	}
}

type webFetchedMsg struct {
	addr     string
	site     *site
	err      error
	remember bool
}

// webFetchCmd gets a page from the internet in the background.
func (m *Model) webFetchCmd(addr string, remember bool) tea.Cmd {
	m.web.loading = addr
	m.say("Loading " + addr + " …")
	return func() tea.Msg {
		b, u, ctype, err := webFetch(addr)
		if err != nil && b == nil {
			return webFetchedMsg{addr: addr, err: err, remember: remember}
		}
		ct := strings.ToLower(ctype)
		var s *site
		switch {
		case strings.Contains(ct, "html") || ct == "":
			s = siteFromWeb(u, b)
		case strings.HasPrefix(ct, "text/"):
			s = &site{Title: u.Host, Home: "page", Pages: []*sitePage{{Name: "page", Title: filepath.Base(u.Path), HTML: "<pre>" + htmlEscape(string(b)) + "</pre>"}}}
		case strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/"):
			return webFetchedMsg{addr: "video:" + addr, remember: remember}
		default:
			return webFetchedMsg{addr: addr, err: fmt.Errorf("it is not a web page (%s)", ctype), remember: remember}
		}
		if err != nil {
			s.Pages[0].Title = err.Error()
		}
		return webFetchedMsg{addr: u.String(), site: s, remember: remember}
	}
}

func (m *Model) webFetched(msg webFetchedMsg) tea.Cmd {
	w := m.wb()
	w.loading = ""
	if a, ok := strings.CutPrefix(msg.addr, "video:"); ok {
		return m.webPlay(a, a)
	}
	if msg.err != nil {
		m.sayErr("Could not load " + msg.addr + ": " + msg.err.Error())
		return nil
	}
	if msg.remember {
		m.webRemember()
	}
	w.cache[msg.addr] = msg.site
	w.doc = &webDoc{addr: msg.addr, site: msg.site, page: msg.site.Home, link: -1}
	m.say(msg.site.Pages[0].Title + ". Tab chooses a link · Enter follows it · Backspace goes back.")
	return nil
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// webGo opens what was typed in the address line: an address, a .website file or a folder.
func (m *Model) webGo(t string) tea.Cmd {
	t = strings.TrimSpace(t)
	if t == "" {
		return nil
	}
	p := t
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, p[2:])
	}
	if st, err := os.Stat(p); err == nil {
		switch {
		case st.IsDir():
			if ents, _ := filepath.Glob(filepath.Join(p, "*.website")); len(ents) == 1 {
				m.webOpenFile(ents[0], true)
				return nil
			}
			m.webOpenFolder(p)
		case sitePath(p):
			m.webOpenFile(p, true)
		case htmlFile(p):
			m.webOpenFolder(filepath.Dir(p))
		default:
			m.sayErr(shortPath(p) + " is not a .website file or a website folder.")
		}
		return nil
	}
	if !strings.Contains(t, "://") {
		if !strings.Contains(t, ".") || strings.Contains(t, " ") {
			t = "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(t) // words: look them up
		} else {
			t = "https://" + t
		}
	}
	if videoHost(t) {
		return m.webPlay(t, t)
	}
	return m.webFetchCmd(t, true)
}

// webFollow follows link i of the page showing.
func (m *Model) webFollow(i int, asVideo bool) tea.Cmd {
	w := m.web
	d := w.doc
	L := m.webLayout()
	if d == nil || L == nil || i < 0 || i >= len(L.links) {
		m.say("No link chosen. Tab chooses one.")
		return nil
	}
	ln := L.links[i]
	href := strings.TrimSpace(ln.href)
	if href == "" {
		m.say("“" + ln.text + "” goes to no page yet. Alt+L links it to one.")
		return nil
	}
	if d.addr != "" {
		if base, err := url.Parse(d.addr); err == nil {
			if u, err := base.Parse(href); err == nil && !strings.HasPrefix(href, "#") {
				href = u.String()
			}
		}
	}
	if asVideo || ln.video || videoHost(href) {
		if !strings.Contains(href, "://") && d.path != "" && d.site.Root != "" {
			href = filepath.Join(d.site.Root, filepath.FromSlash(href))
		}
		return m.webPlay(href, ln.text)
	}
	if strings.HasPrefix(href, "#") {
		m.webShowPage(nil, href[1:])
		return nil
	}
	if p, frag, ok := d.site.siteLink(href); ok && d.addr == "" {
		if p == nil {
			m.webShowPage(nil, frag)
		} else {
			m.webShowPage(p, frag)
		}
		return nil
	}
	switch {
	case strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://"):
		return m.webFetchCmd(href, true)
	case strings.HasPrefix(href, "mailto:"):
		m.say("A mail address: " + strings.TrimPrefix(href, "mailto:"))
	default:
		if d.path != "" && sitePath(href) {
			p := href
			if !filepath.IsAbs(p) {
				p = filepath.Join(filepath.Dir(d.path), p)
			}
			m.webOpenFile(p, true)
			return nil
		}
		m.sayErr("That link goes to " + href + ", which is not a page of this site.")
	}
	return nil
}

// ---- the layout of the page showing ------------------------------------------------------------

func (m *Model) webPage() *sitePage {
	w := m.web
	if w == nil || w.doc == nil {
		return nil
	}
	p := w.doc.site.page(w.doc.page)
	if p == nil && len(w.doc.site.Pages) > 0 {
		p = w.doc.site.Pages[0]
		w.doc.page = p.Name
	}
	return p
}

// webCols: the page's column and the CSS panel, side by side.
func (m *Model) webCols() (pageW, cssW int) {
	w := m.web
	if w.css && m.width >= 100 && w.doc != nil {
		cssW = min(60, m.width*2/5)
	}
	if w.pe != nil && w.doc != nil && w.doc.path != "" {
		cssW = m.webTrayW()   // the parts tray, to drag onto the page (web_drag.go)
		if w.pe.look != nil { // the look panel (web_look.go)
			cssW = max(34, min(48, m.width*2/5))
		}
	}
	pageW = m.width - cssW
	return
}

func (m *Model) webColW() int {
	pw, _ := m.webCols()
	return max(20, min(pw-4, 88))
}

func (m *Model) webLayout() *webLayout {
	w := m.web
	p := m.webPage()
	if p == nil {
		return nil
	}
	cw := m.webColW()
	if w.pe != nil {
		cw -= 2 // the chosen block's mark takes the left
	}
	key := fmt.Sprintf("%s|%d|%d|%d", p.Name, cw, w.doc.ver, currentTheme)
	if w.doc.lay == nil || w.doc.layFor != key {
		css := ""
		if w.doc.path != "" { // a website here: the text view shows its colours (web_css.go)
			css = w.doc.site.CSS + "\n" + p.CSS
		}
		w.doc.lay = layoutMarkupCSS(p.HTML, css, cw, w.doc.path != "")
		w.doc.layFor = key
		if w.doc.link >= len(w.doc.lay.links) {
			w.doc.link = -1
		}
	}
	return w.doc.lay
}

func (m *Model) webBodyH() int { return max(1, m.textHeight()-3) }

func (m *Model) webMaxScroll() int {
	L := m.webLayout()
	if L == nil {
		return 0
	}
	return max(0, len(L.lines)-m.webBodyH()+2)
}

// webSeeLink scrolls so the chosen link shows.
func (m *Model) webSeeLink() {
	d := m.web.doc
	L := m.webLayout()
	if L == nil || d.link < 0 || d.link >= len(L.links) {
		return
	}
	r := L.links[d.link].row
	h := m.webBodyH()
	if r < d.scroll+1 {
		d.scroll = max(0, r-2)
	} else if r >= d.scroll+h-1 {
		d.scroll = min(m.webMaxScroll(), r-h+3)
	}
}

// webNextLink chooses the next (or previous) link, starting from what shows.
func (m *Model) webNextLink(step int) {
	d := m.web.doc
	L := m.webLayout()
	if L == nil || len(L.links) == 0 {
		m.say("This page has no links.")
		return
	}
	n := len(L.links)
	i := d.link
	if i < 0 { // first: the first one that shows
		h := m.webBodyH()
		for k := 0; k < n; k++ {
			j := k
			if step < 0 {
				j = n - 1 - k
			}
			if r := L.links[j].row; r >= d.scroll && r < d.scroll+h {
				d.link = j
				m.webSeeLink()
				m.webSayLink()
				return
			}
		}
		i = map[bool]int{true: -1, false: n}[step > 0]
	}
	for k := 0; k < n; k++ {
		i = (i + step + n) % n
		if L.links[i].row >= 0 {
			break
		}
	}
	d.link = i
	m.webSeeLink()
	m.webSayLink()
}

func (m *Model) webSayLink() {
	d := m.web.doc
	L := m.webLayout()
	if L == nil || d.link < 0 {
		return
	}
	ln := L.links[d.link]
	where := ln.href
	if p, _, ok := d.site.siteLink(ln.href); ok && d.addr == "" && p != nil {
		where = "the page “" + p.Title + "”"
	}
	if ln.video || videoHost(ln.href) {
		m.say("▶ " + ln.text + "  ·  Enter plays it in the video window")
		return
	}
	m.say("→ " + where + "  ·  Enter follows it")
}

// ---- keys -----------------------------------------------------------------------------------

func (m *Model) webKey(k tea.Key) tea.Cmd {
	w := m.wb()
	name := keyName(k)
	if w.edit != nil {
		return m.webEditKey(k) // web_edit.go
	}
	if w.input != nil {
		return m.webInputKey(name, k)
	}
	if w.pe != nil && w.doc != nil && w.doc.path != "" && name != "alt+o" {
		if cmd, ok := m.webPageKey(name, k); ok {
			return cmd // web_page.go
		}
	}
	if cmd, ok := m.webVideoKey(name); ok {
		return cmd // web_video.go
	}
	if name == "ctrl+l" {
		w.input = &webInput{what: "go"}
		if w.doc != nil && w.doc.addr != "" {
			w.input.text = []rune(w.doc.addr)
			w.input.pos = len(w.input.text)
		}
		return nil
	}
	if name == "alt+o" {
		m.webOpenBrowser() // the website in the computer's web browser (web_browser.go)
		return nil
	}
	if w.doc == nil {
		return m.webListKey(name, k)
	}
	return m.webDocKey(name, k)
}

func (m *Model) webListKey(name string, k tea.Key) tea.Cmd {
	w := m.web
	rows := w.rows()
	switch name {
	case "up":
		w.sel--
	case "down":
		w.sel++
	case "pgup":
		w.sel -= 10
	case "pgdown":
		w.sel += 10
	case "home":
		w.sel = 0
	case "end":
		w.sel = len(rows) - 1
	case "enter":
		if w.sel >= 0 && w.sel < len(rows) {
			e := rows[w.sel]
			if e.folder {
				m.webOpenFolder(e.path)
			} else if m.webOpenFile(e.path, false) {
				m.say("Opened " + e.name + ". Tab chooses a link · E markup · S CSS · A the whole file · Esc back here.")
			}
		}
		return nil
	case "ctrl+n":
		w.input = &webInput{what: "new site"}
		return nil
	case "ctrl+r":
		m.webScan()
		m.say("Looked in " + shortPath(webDir()) + " again: " + plural(len(w.entries), "website") + ".")
		return nil
	case "backspace":
		if rs := []rune(w.query); len(rs) > 0 {
			w.query = string(rs[:len(rs)-1])
			w.sel, w.top = 0, 0
		} else if len(w.back) > 0 {
			return m.webBack()
		}
	case "esc":
		w.query = ""
		w.sel, w.top = 0, 0
	default:
		if t := k.Text; t == "?" && w.query == "" {
			m.help = true
			return nil
		}
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) && (t != " " || w.query != "") {
			w.query += t
			w.sel, w.top = 0, 0
		}
	}
	w.sel = max(0, min(w.sel, len(w.rows())-1))
	return nil
}

func (m *Model) webDocKey(name string, k tea.Key) tea.Cmd {
	w := m.web
	d := w.doc
	h := m.webBodyH()
	if w.delAsk != "" && name != "d" {
		w.delAsk = ""
		m.say("The page stays.")
	}
	editable := func() bool {
		if d.path == "" {
			m.sayErr("This page is from the internet, so it cannot be edited here. Websites in " + shortPath(webDir()) + " can.")
			return false
		}
		return true
	}
	switch name {
	case "up", "k":
		d.scroll--
	case "down", "j":
		d.scroll++
	case "pgup", "shift+space", "b":
		d.scroll -= h - 2
	case "pgdown", "space":
		d.scroll += h - 2
	case "home", "g":
		d.scroll = 0
	case "end", "shift+g", "G":
		d.scroll = m.webMaxScroll()
	case "tab":
		m.webNextLink(1)
		return nil
	case "shift+tab":
		m.webNextLink(-1)
		return nil
	case "enter":
		return m.webFollow(d.link, false)
	case "v":
		return m.webFollow(d.link, true)
	case "backspace", "alt+left":
		return m.webBack()
	case "alt+right":
		return m.webForward()
	case "[", "]", "left", "right":
		i := d.site.pageAt(d.page)
		n := len(d.site.Pages)
		if n == 1 {
			m.say("This website has one page. N makes another.")
		}
		if n > 1 {
			step := map[bool]int{true: 1, false: -1}[name == "]" || name == "right"]
			m.webShowPage(d.site.Pages[(i+step+n)%n], "")
			m.say(fmt.Sprintf("Page %d of %d: %s", d.site.pageAt(d.page)+1, n, m.webPage().Title))
		}
	case "p":
		m.webPagesPicker()
		return nil
	case "alt+l":
		if editable() {
			m.webLinkMode()
		}
		return nil
	case "t":
		if editable() {
			if p := m.webPage(); p != nil {
				w.input = &webInput{what: "rename page", text: []rune(p.Title)}
				w.input.pos = len(w.input.text)
			}
		}
		return nil
	case "c":
		w.css = !w.css
		if w.css && m.width < 100 {
			m.say("The CSS shows beside the page when the window is at least 100 columns wide. S opens it to edit.")
		}
	case "shift+up", "alt+up":
		w.cssTop = max(0, w.cssTop-3)
	case "shift+down", "alt+down":
		w.cssTop += 3
	case "w":
		if editable() {
			m.webPageOn() // web_page.go
		}
		return nil
	case "e":
		if editable() {
			m.webEditMarkup()
		}
	case "s":
		if editable() {
			m.webEditCSS()
		}
	case "a":
		if editable() {
			m.webEditAll()
		}
	case "n":
		if editable() {
			w.input = &webInput{what: "new page"}
		}
	case "d":
		if !editable() {
			return nil
		}
		if len(d.site.Pages) < 2 {
			m.sayErr("This is the site's only page, so it stays.")
			return nil
		}
		p := m.webPage()
		if w.delAsk != p.Name {
			w.delAsk = p.Name
			m.say("Press D again to delete the page “" + p.Title + "”. Any other key keeps it.")
			return nil
		}
		w.delAsk = ""
		i := d.site.pageAt(p.Name)
		d.site.Pages = append(d.site.Pages[:i], d.site.Pages[i+1:]...)
		if d.site.Home == p.Name {
			d.site.Home = d.site.Pages[0].Name
		}
		d.page, d.scroll, d.link = d.site.Home, 0, -1
		m.webSave("Deleted the page “" + p.Title + "”.")
	case "r":
		if d.path != "" {
			if s, err := loadSite(d.path); err == nil {
				d.site = s
				d.ver++
				m.say("Loaded " + filepath.Base(d.path) + " again.")
			}
		} else if d.addr != "" {
			delete(w.cache, d.addr)
			return m.webFetchCmd(d.addr, false)
		}
	case "esc":
		w.doc, w.pe = nil, nil
		m.webScan()
		return nil
	default:
		if k.Text == "?" {
			m.help = true
			return nil
		}
	}
	d.scroll = max(0, min(d.scroll, m.webMaxScroll()))
	return nil
}

func (m *Model) webPagesPicker() {
	d := m.web.doc
	p := &picker{
		title: "The pages of “" + d.site.Title + "”",
		note:  plural(len(d.site.Pages), "page") + ". The one showing now is marked.",
		keys:  "Up / Down chooses.  Enter shows it.  Esc: nothing.",
	}
	for i, pg := range d.site.Pages {
		pg := pg
		label := stHelpKey.Render(fmt.Sprintf("%2d  ", i+1)) + stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name)
		if pg.Name == d.site.Home {
			label += stHelpNew.Render("  ·  home")
		}
		if pg.Name == d.page {
			label += stModified.Background(hex(cBG)).Render("  ·  showing")
			p.sel = i
		}
		p.items = append(p.items, pickItem{label: label, open: func(m *Model) tea.Cmd {
			if m.web != nil && m.web.doc != nil {
				m.webShowPage(pg, "")
			}
			return nil
		}})
	}
	m.picker = p
}

func (m *Model) webInputKey(name string, k tea.Key) tea.Cmd {
	w := m.web
	in := w.input
	switch name {
	case "esc":
		w.input = nil
		return nil
	case "backspace":
		if in.pos > 0 {
			in.text = append(in.text[:in.pos-1:in.pos-1], in.text[in.pos:]...)
			in.pos--
		}
		return nil
	case "delete":
		if in.pos < len(in.text) {
			in.text = append(in.text[:in.pos:in.pos], in.text[in.pos+1:]...)
		}
		return nil
	case "left":
		in.pos = max(0, in.pos-1)
		return nil
	case "right":
		in.pos = min(len(in.text), in.pos+1)
		return nil
	case "home", "ctrl+a":
		in.pos = 0
		return nil
	case "end", "ctrl+e":
		in.pos = len(in.text)
		return nil
	case "ctrl+left", "alt+left":
		for in.pos > 0 && !wordRune(in.text[in.pos-1]) {
			in.pos--
		}
		for in.pos > 0 && wordRune(in.text[in.pos-1]) {
			in.pos--
		}
		return nil
	case "ctrl+right", "alt+right":
		for in.pos < len(in.text) && !wordRune(in.text[in.pos]) {
			in.pos++
		}
		for in.pos < len(in.text) && wordRune(in.text[in.pos]) {
			in.pos++
		}
		return nil
	case "ctrl+backspace", "alt+backspace", "ctrl+w":
		from := in.pos
		for from > 0 && !wordRune(in.text[from-1]) {
			from--
		}
		for from > 0 && wordRune(in.text[from-1]) {
			from--
		}
		in.text = append(in.text[:from:from], in.text[in.pos:]...)
		in.pos = from
		return nil
	case "ctrl+u":
		in.text, in.pos = nil, 0
		return nil
	case "enter":
		w.input = nil
		t := strings.TrimSpace(string(in.text))
		switch in.what {
		case "go":
			return m.webGo(t)
		case "new site":
			if t == "" {
				return nil
			}
			m.webNewSite(t)
		case "rename page":
			p := m.webPage()
			if t == "" || p == nil {
				return nil
			}
			old := p.Name
			w.doc.site.renamePage(p, t)
			w.doc.page = p.Name
			m.webSave("")
			if p.Name != old {
				m.say("The page is now “" + t + "”, name " + p.Name + ". Links to it follow.")
			} else {
				m.say("The page is now “" + t + "” (name " + p.Name + ").")
			}
		case "new page":
			if t == "" || w.doc == nil {
				return nil
			}
			d := w.doc
			pg := &sitePage{Name: d.site.newPageName(t), Title: t, HTML: "<header>\n  <h1>" + htmlEscape(t) + "</h1>\n</header>\n<section class=\"text\">\n  <p></p>\n</section>"}
			d.site.Pages = append(d.site.Pages, pg)
			m.webSave("")
			m.webShowPage(pg, "")
			m.say("Made the page “" + t + "”. E writes its markup. Links to it use its name: " + pg.Name)
		}
		return nil
	}
	if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
		m.webInputPut(t)
	}
	return nil
}

// webInputPut puts words in the input line at its cursor.
func (m *Model) webInputPut(t string) {
	in := m.web.input
	rs := []rune(t)
	in.pos = min(in.pos, len(in.text))
	in.text = append(in.text[:in.pos:in.pos], append(rs, in.text[in.pos:]...)...)
	in.pos += len(rs)
}

// webPaste: pasted words go into the address line or the editor.
func (m *Model) webPaste(s string) bool {
	w := m.web
	if w == nil || !m.inWeb() {
		return false
	}
	if w.edit != nil {
		return false // the editor: Text mode's paste (editor.go)
	}
	if w.input != nil {
		m.webInputPut(strings.ReplaceAll(s, "\n", " "))
		return true
	}
	if w.pe != nil && w.pe.field != nil {
		m.webFieldPut(s)
		return true
	}
	return false
}

// webNewSite starts a website: one page, in the Emberistal style.
func (m *Model) webNewSite(title string) {
	s := &site{Title: title, Home: "index", CSS: emberistalCSS, Pages: []*sitePage{{
		Name: "index", Title: title,
		HTML: "<header>\n  <h1>" + htmlEscape(title) + "</h1>\n</header>\n<section class=\"text\">\n  <p>Write here. E opens this markup, S the style.</p>\n</section>",
	}}}
	out := freeSitePath(webDir(), siteName(title))
	if err := saveSite(out, s); err != nil {
		m.sayErr("Could not make the website: " + err.Error())
		return
	}
	_, _ = exportSite(s, siteExportDir(out))
	m.webOpenFile(out, true)
	m.webScan()
	m.say("Made " + shortPath(out) + ". E writes the page's markup · S its CSS · N a new page.")
}

// webSave writes the open site and its web pages again. said is the message ("" none).
func (m *Model) webSave(said string) {
	d := m.web.doc
	if d == nil || d.path == "" {
		return
	}
	d.ver++
	if err := saveSite(d.path, d.site); err != nil {
		m.sayErr("Could not save " + shortPath(d.path) + ": " + err.Error())
		return
	}
	ex := siteExportDir(d.path)
	if _, err := exportSite(d.site, ex); err != nil {
		m.sayErr("Saved, but the web pages could not be written: " + err.Error())
		return
	}
	if said != "" {
		m.say(said + " Saved, and the web pages in " + shortPath(ex) + "/ written again.")
	}
}

// ---- the mouse ------------------------------------------------------------------------------

func (m *Model) webHere(y int) bool {
	return m.inWeb() && y >= textTop && y < textTop+m.textHeight()
}

func (m *Model) webClick(ms tea.Mouse) tea.Cmd {
	w := m.wb()
	if w.edit != nil {
		m.webEditClick(ms)
		return nil
	}
	if ms.Button != tea.MouseLeft {
		return nil
	}
	if w.doc == nil {
		i := w.top + ms.Y - w.listY
		rows := w.rows()
		if i >= 0 && i < len(rows) && ms.Y >= w.listY {
			if i == w.sel {
				return m.webListKey("enter", tea.Key{})
			}
			w.sel = i
		}
		return nil
	}
	if w.pe != nil && w.doc.path != "" && m.webPageClick(ms) {
		return nil // web_page.go
	}
	L := m.webLayout()
	if L == nil || ms.Y < w.bodyY {
		return nil
	}
	i := w.doc.scroll + ms.Y - w.bodyY
	if l := L.linkAt(i, ms.X-w.colX, w.colW); l >= 0 {
		w.doc.link = l
		return m.webFollow(l, false)
	}
	return nil
}

func (m *Model) webWheel(ms tea.Mouse, n int) tea.Cmd {
	w := m.wb()
	if w.edit != nil {
		m.webEditWheel(n)
		return nil
	}
	if w.doc == nil {
		w.sel = max(0, min(w.sel+n/3, len(w.rows())-1))
		return nil
	}
	if _, cw := m.webCols(); cw > 0 && ms.X >= m.width-cw {
		w.cssTop = max(0, w.cssTop+n)
		return nil
	}
	w.doc.scroll = max(0, min(w.doc.scroll+n, m.webMaxScroll()))
	return nil
}

// ---- drawing --------------------------------------------------------------------------------

func webBlank(w int, bg string) string {
	return sgr(cText, bg, false, false, false) + strings.Repeat(" ", max(w, 0)) + ansiReset
}

// webCentre is s (styled) centred in w cells on bg.
func webCentre(s string, w int, bg string) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return mgFit2(s, w)
	}
	l := (w - sw) / 2
	return webBlank(l, bg) + s + webBlank(w-sw-l, bg)
}

// webRows draws Web mode in the text area.
func (m *Model) webRows(sb *strings.Builder) {
	w := m.wb()
	h := m.textHeight()
	var lines []string
	if w.doc == nil {
		lines = m.webListRows(h)
	} else {
		lines = m.webDocRows(h)
	}
	for len(lines) < h {
		lines = append(lines, webBlank(m.width, cBG))
	}
	if w.input != nil {
		lines[h-1] = m.webInputRow()
	}
	for _, l := range lines[:h] {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
}

func (m *Model) webInputRow() string {
	in := m.web.input
	ask := map[string]string{"go": "Address, .website file or folder:", "new site": "The new website's name:", "new page": "The new page's title:", "rename page": "This page's new name:"}[in.what]
	bg := cStatusBG
	head := sgr(cEmber, bg, true, false, false) + iconCell(modes[webMode].Icon()) + " " + sgr(cStatusText, bg, false, false, false) + ask + "  "
	hint := sgr(cDim, bg, false, true, false) + "   Enter go · Esc not now"
	room := max(8, m.width-lipgloss.Width(head)-lipgloss.Width(hint)-4)
	rs := in.text
	pos := min(in.pos, len(rs))
	from := 0 // a long text: the part round the cursor shows
	for runewidth.StringWidth(string(rs[from:pos])) > room-2 {
		from++
	}
	to := len(rs)
	for to > pos && runewidth.StringWidth(string(rs[from:to])) > room-1 {
		to--
	}
	cur := " "
	after := ""
	if pos < to {
		cur, after = string(rs[pos]), string(rs[pos+1:to])
	}
	text := sgr(cGlow, bg, false, false, false) + string(rs[from:pos]) + sgr(cBG, cAccent, false, false, false) + cur + sgr(cGlow, bg, false, false, false) + after
	return webCentre(head+text+hint, m.width, bg) + ansiReset
}

// webListRows: the websites in the web folder, in a centred column.
func (m *Model) webListRows(h int) []string {
	w := m.web
	bg := cBG
	var out []string
	add := func(s string) { out = append(out, webCentre(s, m.width, bg)) }
	add("")
	add(glowText(iconCell(modes[webMode].Icon())+"  W E B  "+iconCell(modes[webMode].Icon()), bg))
	add(sgr(cDim, bg, false, false, false) + ornament(30))
	add(sgr(cDim, bg, false, true, false) + "websites in " + shortPath(webDir()) + "/")
	add("")
	if w.query != "" {
		add(sgr(cStatusText, bg, false, false, false) + "search: " + sgr(cGlow, bg, true, false, false) + w.query + sgr(cDim, bg, false, false, false) + "   Esc clears it")
		add("")
	}
	rows := w.rows()
	cw := min(m.width-4, 86)
	foot := 1
	room := max(1, h-len(out)-foot)
	if w.sel < w.top {
		w.top = w.sel
	}
	if w.sel >= w.top+room {
		w.top = w.sel - room + 1
	}
	w.listY = textTop + len(out)
	if len(rows) == 0 {
		w.listY = -100
		if w.query != "" {
			add(sgr(cDim, bg, false, true, false) + "No website's name has “" + w.query + "” in it.")
		} else {
			add(sgr(cStatusText, bg, false, false, false) + "No websites yet.")
			add("")
			add(keyedLine("Alt+Shift+W", "in Text mode or Stamper makes one from any file", bg))
			add(keyedLine("Ctrl+N", "starts a new one here", bg))
			add(keyedLine("Ctrl+L", "opens an address, a .website file or a folder of HTML pages", bg))
		}
	}
	for i := w.top; i < len(rows) && i < w.top+room; i++ {
		e := rows[i]
		rbg := bg
		if i == w.sel {
			rbg = cSelection
		}
		ic, what := "◈", plural(e.pages, "page")
		if e.folder {
			ic, what = "▦", plural(e.pages, "HTML page")+" · Enter makes it a .website"
		}
		name := e.name
		if e.folder {
			name += "/"
		}
		row := sgr(cEmber, rbg, true, false, false) + " " + ic + "  " + sgr(cGlow, rbg, i == w.sel, false, false) + name +
			sgr(cDim, rbg, false, false, false) + "  ·  " + what + "  ·  " + when(e.at) + " "
		row = mgFit2(row, cw)
		pad := max(0, cw-lipgloss.Width(row))
		row = sgr(cText, rbg, false, false, false) + strings.Repeat(" ", pad/2) + row + sgr(cText, rbg, false, false, false) + strings.Repeat(" ", pad-pad/2)
		out = append(out, webCentre(row, m.width, bg))
	}
	return out[:min(len(out), h)]
}

func keyedLine(key, words, bg string) string {
	return sgr(cAccent, bg, true, false, false) + key + sgr(cStatusText, bg, false, false, false) + "  " + words
}

// webDocRows: the page showing, centred, with its CSS beside it.
func (m *Model) webDocRows(h int) []string {
	w := m.web
	d := w.doc
	bg := cBG
	pw, cssW := m.webCols()
	cw := m.webColW()
	L := m.webLayout()
	if w.pe != nil {
		w.pe.trayW = 0 // set again if the tray is drawn
	}
	p := m.webPage()
	d.scroll = max(0, min(d.scroll, m.webMaxScroll()))
	// the head: the site and the page, and where in the site it is
	var page []string
	site := d.site.Title
	where := ""
	if n := len(d.site.Pages); n > 1 {
		where = fmt.Sprintf("  ·  %s  ·  page %d of %d", d.page, d.site.pageAt(d.page)+1, n)
	}
	if d.addr != "" {
		site = hostOf(d.addr)
	}
	head := sgr(cEmber, bg, true, false, false) + "◈ " + sgr(cAccent, bg, true, false, false) + site
	if p != nil && p.Title != "" && p.Title != site {
		head += sgr(cDim, bg, false, false, false) + "  ›  " + sgr(cStatusText, bg, false, false, false) + p.Title
	}
	head += sgr(cDim, bg, false, false, false) + where
	if w.loading != "" {
		head = sgr(cWarning, bg, false, true, false) + "loading " + w.loading + " …"
	}
	page = append(page, webCentre(head, pw, bg))
	page = append(page, webCentre(sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", min(cw, 60)), pw, bg))
	left := (pw - cw) / 2
	w.colX, w.colW, w.bodyY = left, cw, textTop+2
	bh := h - 2
	total := 0
	if L != nil {
		total = len(L.lines)
	}
	var all []string // editing on the page: every row, drawn (web_page.go)
	if L != nil && w.pe != nil && d.path != "" {
		all = m.webPageAll(L, cw, bg)
		total = len(all)
		d.scroll = max(0, min(d.scroll, total-bh+2))
	}
	for i := 0; i < bh; i++ {
		row := d.scroll + i
		switch {
		case L == nil:
			page = append(page, webBlank(pw, bg))
		case all != nil:
			r := webBlank(cw, bg)
			if row >= 0 && row < len(all) {
				r = all[row]
			}
			page = append(page, webBlank(left, bg)+r+webBlank(pw-left-cw, bg))
		default:
			page = append(page, webBlank(left, bg)+L.paint(row, cw, d.link, bg)+webBlank(pw-left-cw, bg))
		}
	}
	// a thin bar on the right: how far down the page is
	if L != nil && total > bh && pw > 2 {
		top := d.scroll * bh / max(1, total)
		size := max(1, bh*bh/max(1, total))
		for i := 0; i < bh; i++ {
			ch, fg := "│", cGutterLine
			if i >= top && i < top+size {
				ch, fg = "┃", cDim
			}
			r := page[2+i]
			page[2+i] = mgFit2(r, pw-1) + sgr(fg, bg, false, false, false) + ch + ansiReset
		}
	}
	if cssW == 0 {
		return page
	}
	var panel []string
	if w.pe != nil && w.pe.look != nil {
		panel = m.webLookPanel(cssW, h) // web_look.go
	} else if w.pe != nil && d.path != "" {
		panel = m.webTrayPanel(cssW, h) // web_drag.go
		w.pe.trayW = cssW
	} else {
		panel = m.webCSSPanel(cssW, h)
	}
	for i := range page {
		page[i] += panel[i]
	}
	return page
}

// webCSSOf is the CSS of the page showing: the site's, then the page's own.
func webCSSOf(s *site, p *sitePage) string {
	var b strings.Builder
	b.WriteString(webCSSSite + "\n")
	if strings.TrimSpace(s.CSS) != "" {
		b.WriteString(s.CSS + "\n")
	}
	name := ""
	if p != nil {
		name = p.Name
	}
	b.WriteString("\n" + webCSSPage + name + " */\n")
	if p != nil && strings.TrimSpace(p.CSS) != "" {
		b.WriteString(p.CSS + "\n")
	}
	return b.String()
}

const (
	webCSSSite = "/* ✦ every page */"
	webCSSPage = "/* ✦ only this page: "
)

// webCSSPanel draws the CSS of the page showing, w wide and h high.
func (m *Model) webCSSPanel(w, h int) []string {
	web := m.web
	bg := cBarBG
	s := web.doc.site
	text := webCSSOf(s, m.webPage())
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	colours := webColours(lines, "css")
	web.cssTop = max(0, min(web.cssTop, len(lines)-1))
	edge := sgr(cGutterLine, cBG, false, false, false) + "▕" + ansiReset
	var out []string
	title := sgr(cEmber, bg, true, false, false) + " ✦ CSS " + sgr(cDim, bg, false, false, false) + "· S edits it · C hides it"
	if web.doc.path == "" {
		title = sgr(cEmber, bg, true, false, false) + " ✦ CSS " + sgr(cDim, bg, false, false, false) + "· C hides it"
	}
	out = append(out, edge+mgPad(title, w-1, bg)+ansiReset)
	out = append(out, edge+sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", w-1)+ansiReset)
	for i := 0; i < h-2; i++ {
		r := web.cssTop + i
		if r >= len(lines) {
			out = append(out, edge+webBlank(w-1, bg))
			continue
		}
		out = append(out, edge+paintCode([]rune(lines[r]), colours[r], 0, w-1, bg, -1, -1, -1))
	}
	return out
}

// webStatus is the status bar in Web mode.
func (m *Model) webStatus() string {
	left := m.syBlock(cStatusBG) + stStatus.Render(" ") + stStatus.Bold(true).Render("Web")
	where := shortPath(webDir()) + "/"
	if w := m.web; w != nil && w.doc != nil {
		switch {
		case w.doc.addr != "":
			where = w.doc.addr
		default:
			where = shortPath(w.doc.path)
			if p := m.webPage(); p != nil {
				where += "  ›  " + p.Name
			}
		}
		if v := w.video; v != nil {
			where = "▶ " + v.title + "   ·   " + where
		}
	}
	right := stStatusDim.Render("Alt+M modes · ? keys ") + m.syBlock(cStatusBG)
	room := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	mid := stStatus.Render("  " + mgFit(where, max(room, 0)))
	return mgPad(left+mid, m.width-lipgloss.Width(right), cStatusBG) + right
}

// webBar is the line of keys above the status bar.
func (m *Model) webBar() string {
	bg := cBarBG
	w := m.web
	keyStyle := st(cDim, bg)
	textStyle := st(cStatusText, bg)
	dot := st(cGutterLine, bg).Render("  ·  ")
	head := st(cEmber, bg).Bold(true).Render(" " + iconCell(modes[webMode].Icon()) + " ")
	var sets [][]string
	switch {
	case w != nil && w.edit != nil:
		sets = [][]string{{"Esc save & close", "Tab Emmet", "Ctrl+T add a part", "Ctrl+S save", "Ctrl+Z undo", "Ctrl+Y redo", "Ctrl+F find", "Alt+J centre / left"}, {"Esc close", "Tab Emmet", "Ctrl+T add", "Ctrl+S save", "Ctrl+Z undo"}}
	case w != nil && w.doc != nil && w.pe != nil && w.doc.path != "":
		sets = m.webPageSets() // web_page.go
	case w != nil && w.doc != nil && w.video != nil:
		sets = [][]string{{"Alt+P pause", "Alt+, back 10 s", "Alt+. on 10 s", "Alt+- quieter", "Alt+= louder", "Alt+F full screen", "Alt+X stop", "Tab links", "Enter follow"}, {"Alt+P pause", "Alt+, Alt+. seek", "Alt+X stop", "Tab links"}}
	case w != nil && w.doc != nil && w.doc.path != "":
		sets = [][]string{{"W edit on the page", "Tab links", "Enter follow", "Alt+L link to a page", "← → pages", "Alt+O browser", "Backspace back", "P all pages", "T rename page", "E markup", "S CSS", "A whole file", "N new page", "D delete page", "C CSS beside", "Ctrl+L address"}, {"W edit on the page", "Tab links", "Enter follow", "Alt+L link", "← → pages", "E markup", "S CSS", "N page"}, {"W edit", "Tab", "Enter", "Alt+L", "← →", "E", "S", "N"}}
	case w != nil && w.doc != nil:
		sets = [][]string{{"Tab links", "Enter follow", "Alt+O browser", "V play as video", "Backspace back", "Alt+→ forward", "R load again", "C CSS beside", "Ctrl+L address", "Esc websites"}, {"Tab links", "Enter follow", "Backspace back", "Ctrl+L address"}}
	default:
		sets = [][]string{{"Enter open", "type to search", "Ctrl+L address", "Ctrl+N new website", "Ctrl+R look again"}, {"Enter open", "Ctrl+L address", "Ctrl+N new"}}
	}
	for _, set := range sets {
		var parts []string
		for _, s := range set {
			parts = append(parts, keyed(s, keyStyle, textStyle))
		}
		if line := head + strings.Join(parts, dot); lipgloss.Width(line) <= m.width {
			return fit(line, m.width, st(cDim, bg))
		}
	}
	return fit(head, m.width, st(cDim, bg))
}

// webHelp is Web mode's part of the keys list (help.go).
var webHelp = helpGroup{"Web mode", false, []helpLine{
	{"How it works", "a textual web browser: websites in ~/web (.website files, and folders of HTML pages), and pages from the internet, drawn as centred text"},
	{"The list", "↑↓ choose · Enter open (a folder of HTML pages becomes one .website file, its links page switches) · type to search · Ctrl + L an address, file or folder · Ctrl + N a new website · Ctrl + R look again"},
	{"Address line", "Ctrl + L: type an address, a .website file or a folder · ← → Home End move · Ctrl + ← → by word · Backspace / Delete · Ctrl + W a word · Ctrl + U all of it"},
	{"Reading", "↑↓ or J K scroll · PgUp / PgDn or Space · Home / End · Tab / Shift + Tab choose a link · Enter follow it · Backspace or Alt + ← back · Alt + → forward · Esc the list"},
	{"A site's pages", "← → or [ ] previous / next page (when no editor or address line is open) · P all the pages · a link to another page just switches to it · each page has a name (shown at the top); T renames it, and every link to it follows"},
	{"Alt + O", "open the website in the computer's web browser, at the page showing now (its web pages are written again first, so they hold every change); a page from the internet: its address; in the list: the chosen website"},
	{"Link mode", "Alt + L on the chosen link, button or picture (Tab chooses it; on a website you can edit, buttons and pictures with no page yet can be chosen too): choose the page it goes to. Chosen with Enter or a click, it opens that page; on the web pages written out too. Any element given a page this way is a link"},
	{"W: edit on the page", "no markup or CSS to type: ↑↓ or Tab choose a block (heading, paragraph, list item, picture, button …; a click chooses one too) · Enter, typing, or a click on the chosen block changes its words right there (**bold** *slanted* `code` [words](page) · Ctrl + B / I bold / slanted · Ctrl + K links words to a page · Alt + Enter a new line · Enter keeps · Esc as it was) · Ctrl + T adds a block under it · Alt + ↑↓ moves it · Delete twice takes it out · Alt + K makes it a heading, paragraph or quote · Alt + E its markup · Alt + L the page its button goes to · Ctrl + Z / Y undo / redo · Esc done"},
	{"Drag and drop", "while editing on the page: drag a block up or down to move it · drag a part from the tray beside the page (a heading, words, a button to a page, a picture, a card, a table …) onto the page to add it there · a glowing line shows where it lands · a click on a part puts it under the chosen block · letting go over the tray drops nothing · Ctrl + Z takes a drop back"},
	{"Alt + S: the look panel", "the chosen block's look, picked from lists with ← → (↑↓ choose a line, a click on a line's value changes it): words colour, background, size, weight, slant, lining up, font, space inside and round it, corners, border, width, shadow. The top line says what it changes: just this one, every one like it on this page, or on every page. Alt + G: the whole site's look (page colour, words colour, font, size, width). Colours, weight, slant and lining up show in the text view; the rest in the web browser (Alt + O)"},
	{"Editing", "E the page's markup (HTML) · S the CSS (the site's and this page's own, as one text) · A the whole .website file · N a new page · D twice deletes the page. Everything is saved and the web pages beside it written again"},
	{"In the editor", "sy's own text editor: every Text mode key (Shift highlights, Ctrl + C / X / V, Ctrl + Z / Y, Alt + Shift + arrows move lines, Ctrl + F find …) · Ctrl + S save · Esc save and close (with words highlighted: let go first). Its lines are centred; Alt + J puts them on the left and back"},
	{"Emmet", "Tab expands an abbreviation: ul>li*3, nav>a*4, table>tr*3>td*2 in the markup, m10 or df in the CSS · Ctrl + E wraps the highlighted words · tags close and rename themselves · Alt + W Emmet's actions"},
	{"Ctrl + T in the editor", "put in a part of the page at the cursor: a button to a page (it asks which), a button to an address, a link to a page, a header, navigation to every page, a heading, a table, lists, a card, a picture, a video, a quote, code, a divider, a section, a fold-out, a form, a footer. In the CSS: button, card, nav and phone rules"},
	{"The CSS beside the page", "C shows / hides it · Shift + ↑↓ or Alt + ↑↓ scroll it"},
	{"Videos", "Enter on a video (YouTube and other sites) plays it in a floating window over sy · V plays any chosen link as a video · Alt + P pause · Alt + , / Alt + . 10 seconds back / on · Alt + - / Alt + = quieter / louder · Alt + F full screen · Alt + X stop. In the video window mpv's own keys work too: Space, ← →, F, Q"},
	{"Any file", "Alt + Shift + W in Text mode or Stamper makes the file a one-page website: a .website file in ~/web and its web page (Emberistal, everything centred) in a folder beside it. Its words are read for what they are: title, headings, lists, tables, quotes, code and drawings, links and pictures"},
}}

// webLinkMode is Alt + L on the chosen link, button or picture: link mode,
// to choose the page it goes to (site_links.go).
func (m *Model) webLinkMode() {
	d := m.web.doc
	L := m.webLayout()
	if L == nil || d.link < 0 || d.link >= len(L.links) {
		m.say("Tab to a link, button or picture first, then Alt+L links it to a page.")
		return
	}
	ln := L.links[d.link]
	if ln.el < 0 {
		m.say("“" + ln.text + "” is a video: it plays, it cannot go to a page.")
		return
	}
	cur, _, _ := d.site.siteLink(ln.href)
	p := &picker{
		title: "🔗 Link mode  ·  “" + ln.text + "” goes to which page?",
		note:  "Chosen (Enter or a click), it opens that page. The page it goes to now is marked.",
		keys:  "Up / Down chooses.  Enter links it.  Esc: as it was.",
	}
	link := func(pg *sitePage) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			page := m.webPage()
			if page == nil {
				return nil
			}
			name := ""
			if pg != nil {
				name = pg.Name
			}
			out, ok := setPageLink(page.HTML, ln.el, name)
			if !ok {
				m.sayErr("Could not find “" + ln.text + "” in the markup to link it.")
				return nil
			}
			page.HTML = out
			keep := d.link
			m.webSave("")
			m.webLayout()
			d.link = keep
			if pg == nil {
				m.say("“" + ln.text + "” goes to no page now.")
			} else {
				m.say("“" + ln.text + "” now goes to “" + pg.Title + "” (" + pg.Name + "). Enter follows it.")
			}
			return nil
		}
	}
	for i, pg := range d.site.Pages {
		label := stHelpKey.Render(fmt.Sprintf("%2d  ", i+1)) + stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name)
		if pg.Name == d.page {
			label += stHelpNew.Render("  ·  this page")
		}
		if cur != nil && cur == pg {
			label += stModified.Background(hex(cBG)).Render("  ·  goes here now")
			p.sel = i
		}
		p.items = append(p.items, pickItem{label: label, open: link(pg)})
	}
	if ln.href != "" {
		p.items = append(p.items, pickItem{label: stHelpKey.Render(" ✕  ") + stHelpText.Render("No page") + stHelpNew.Render("  ·  take its link off"), open: link(nil)})
	}
	m.picker = p
}
