package main

// ---- a page's markup, drawn as text ---------------------------------------------------------
//
// Web mode shows a page the way a textual browser does, in Emberistal
// colours, every line centred: headings in the ember glow with an ornament
// under them, paragraphs wrapped, lists, quotes, code kept as a block,
// tables drawn with lines, pictures as their words, and videos as a line to
// play. Links are lit; Tab goes from one to the next.

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// the looks of a piece of text
const (
	wsText = iota
	wsBold
	wsItalic
	wsCode
	wsH1
	wsH2
	wsH3
	wsQuote
	wsDim
	wsRule
	wsImage
	wsVideo
	wsTable
	wsMark
	wsButton // a link drawn as a button: <a class="button">, <button>
)

type wRun struct {
	text string
	st   int
	link int // -1: not a link
}

type wLine struct {
	runs []wRun
	w    int
	pad  int // -1: centred; else the gap on its left (code and tables keep one left edge)
}

type webLink struct {
	href, text string
	video      bool
	row        int // its first line
	el         int // its number among the elements that can be links (site_links.go), or -1
}

type webLayout struct {
	lines   []wLine
	links   []webLink
	anchors map[string]int // id → line
	w       int
}

// videoHost: is href a video sy plays in its video window (mpv)?
func videoHost(href string) bool {
	h := strings.ToLower(href)
	for _, s := range []string{"youtube.com/watch", "youtube.com/embed/", "youtube.com/shorts/", "youtube-nocookie.com/embed/", "youtu.be/", "vimeo.com/", "player.vimeo.com", "dailymotion.com/video", "dai.ly/", "twitch.tv/", "peertube", "odysee.com/", "rumble.com/", "streamable.com/", "bilibili.com/video"} {
		if strings.Contains(h, s) {
			return strings.HasPrefix(h, "http") || strings.HasPrefix(h, "//")
		}
	}
	if i := strings.IndexAny(h, "?#"); i >= 0 {
		h = h[:i]
	}
	for _, e := range []string{".mp4", ".webm", ".mkv", ".mov", ".m3u8", ".ogv", ".avi", ".mp3", ".ogg", ".flac", ".opus", ".wav"} {
		if strings.HasSuffix(h, e) {
			return true
		}
	}
	return false
}

// ---- reading the markup into blocks ----------------------------------------------------------

type wBlock struct {
	kind  string // p h1 h2 h3 li pre rule table video image
	runs  []wRun
	pre   []string
	rows  [][]string
	head  bool
	mark  string // a list item's • or 1.
	quote bool
	dim   bool
	id    string
}

type webReader struct {
	blocks []wBlock
	links  []webLink
	cur    []wRun
	style  []int
	link   int
	quote  int
	dim    int
	ol     []int // numbers of the ordered lists we are in (-1: a ul)
	kind   string
	mark   string
	id     string
	order  map[*html.Node]int // the elements that can be links, numbered (site_links.go)
	edit   bool               // the site can be edited: buttons and pictures with no page yet can be chosen too
}

func (r *webReader) st() int {
	if len(r.style) == 0 {
		return wsText
	}
	return r.style[len(r.style)-1]
}

func (r *webReader) text(s string) {
	if s == "" {
		return
	}
	r.cur = append(r.cur, wRun{s, r.st(), r.link})
}

// flush ends the paragraph being read.
func (r *webReader) flush() {
	has := false
	for _, x := range r.cur {
		if strings.TrimSpace(x.text) != "" {
			has = true
		}
	}
	if has {
		k := r.kind
		if k == "" {
			k = "p"
		}
		r.blocks = append(r.blocks, wBlock{kind: k, runs: r.cur, mark: r.mark, quote: r.quote > 0, dim: r.dim > 0, id: r.id})
		r.mark, r.id = "", ""
	}
	r.cur = nil
}

func (r *webReader) add(b wBlock) {
	r.flush()
	b.quote, b.dim = r.quote > 0, r.dim > 0
	if b.id == "" {
		b.id, r.id = r.id, ""
	}
	r.blocks = append(r.blocks, b)
}

func (r *webReader) newLink(href, text string, video bool) int {
	r.links = append(r.links, webLink{href: href, text: text, video: video, el: -1})
	return len(r.links) - 1
}

// elementLink: an element that can be a link (not inside another one)
// becomes one, when it goes to a page or the site can be edited; it says
// the link's number, or -1.
func (r *webReader) elementLink(n *html.Node) int {
	k, ok := r.order[n]
	if !ok || r.link >= 0 {
		return -1
	}
	href := linkTarget(n)
	if href == "" && !r.edit {
		return -1
	}
	text := squash(textOf(n))
	if text == "" {
		text = squash(attr(n, "alt"))
	}
	if text == "" {
		text = squash(attr(n, "value"))
	}
	if text == "" {
		text = map[bool]string{true: "a picture", false: "a " + n.Data}[n.DataAtom == atom.Img]
	}
	l := r.newLink(href, text, videoHost(href))
	r.links[l].el = k
	return l
}

func (r *webReader) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		r.text(n.Data)
		return
	case html.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.walk(c)
		}
		return
	}
	if id := attr(n, "id"); id != "" && r.id == "" {
		r.id = id
	}
	if n.DataAtom != atom.A {
		if l := r.elementLink(n); l >= 0 { // a button, a picture …: its words are the link
			old := r.link
			r.link = l
			defer func() { r.link = old }()
		}
	}
	kids := func() {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.walk(c)
		}
	}
	styled := func(s int) {
		r.style = append(r.style, s)
		kids()
		r.style = r.style[:len(r.style)-1]
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head, atom.Svg, atom.Canvas, atom.Select, atom.Option:
		return
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		r.flush()
		k := map[atom.Atom]string{atom.H1: "h1", atom.H2: "h2"}[n.DataAtom]
		if k == "" {
			k = "h3"
		}
		old := r.kind
		r.kind = k
		kids()
		r.flush()
		r.kind = old
		return
	case atom.Li:
		r.flush()
		mark := "•"
		if len(r.ol) > 0 && r.ol[len(r.ol)-1] >= 0 {
			r.ol[len(r.ol)-1]++
			mark = itoa(r.ol[len(r.ol)-1]) + "."
		}
		r.mark = mark
		old := r.kind
		r.kind = "li"
		kids()
		r.flush()
		r.kind = old
		return
	case atom.Ul, atom.Ol, atom.Menu:
		r.flush()
		start := -1
		if n.DataAtom == atom.Ol {
			start = 0
		}
		r.ol = append(r.ol, start)
		kids()
		r.flush()
		r.ol = r.ol[:len(r.ol)-1]
		return
	case atom.Blockquote:
		r.flush()
		r.quote++
		kids()
		r.flush()
		r.quote--
		return
	case atom.Footer:
		r.flush()
		r.dim++
		kids()
		r.flush()
		r.dim--
		return
	case atom.Pre:
		r.add(wBlock{kind: "pre", pre: strings.Split(strings.Trim(strings.ReplaceAll(textOf(n), "\t", "    "), "\n"), "\n")})
		return
	case atom.Hr:
		r.add(wBlock{kind: "rule"})
		return
	case atom.Br:
		r.text("\n")
		return
	case atom.Table:
		var rows [][]string
		head := false
		walkHTML(n, func(c *html.Node) bool {
			if c.Type == html.ElementNode && c.DataAtom == atom.Tr {
				var row []string
				for td := c.FirstChild; td != nil; td = td.NextSibling {
					if td.Type == html.ElementNode && (td.DataAtom == atom.Td || td.DataAtom == atom.Th) {
						row = append(row, squash(textOf(td)))
						if td.DataAtom == atom.Th && len(rows) == 0 {
							head = true
						}
					}
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				return false
			}
			return true
		})
		if len(rows) > 0 {
			r.add(wBlock{kind: "table", rows: rows, head: head})
		}
		return
	case atom.Img:
		alt := squash(attr(n, "alt"))
		if alt == "" {
			alt = "picture"
		}
		r.cur = append(r.cur, wRun{"▣ " + alt, wsImage, r.link})
		return
	case atom.Iframe, atom.Embed, atom.Object:
		src := attr(n, "src")
		if src == "" {
			src = attr(n, "data")
		}
		if videoHost(src) {
			title := attr(n, "title")
			if title == "" {
				title = "a video"
			}
			r.flush()
			l := r.newLink(videoAddr(src), title, true)
			r.add(wBlock{kind: "video", runs: []wRun{{"▶  " + title + "  ·  " + hostOf(src), wsVideo, l}}})
		}
		return
	case atom.Video, atom.Audio:
		src := attr(n, "src")
		walkHTML(n, func(c *html.Node) bool {
			if src == "" && c.Type == html.ElementNode && c.DataAtom == atom.Source {
				src = attr(c, "src")
			}
			return true
		})
		if src != "" {
			title := attr(n, "title")
			if title == "" {
				title = map[bool]string{true: "a video", false: "a sound"}[n.DataAtom == atom.Video]
			}
			l := r.newLink(src, title, true)
			r.add(wBlock{kind: "video", runs: []wRun{{"▶  " + title, wsVideo, l}}})
		}
		return
	case atom.A:
		href := linkTarget(n)
		old := r.link
		l := r.elementLink(n)
		if l < 0 && (href == "" || r.link >= 0) {
			kids()
			return
		}
		if l < 0 {
			l = r.newLink(href, squash(textOf(n)), videoHost(href))
		}
		r.link = l
		if strings.Contains(" "+attr(n, "class")+" ", " button ") || strings.Contains(attr(n, "role"), "button") {
			r.cur = append(r.cur, wRun{"\u00a0‹\u00a0" + strings.ReplaceAll(squash(textOf(n)), " ", "\u00a0") + "\u00a0›\u00a0", wsButton, r.link})
			r.link = old
			return
		}
		if videoHost(href) {
			r.cur = append(r.cur, wRun{"▶ ", wsVideo, r.link})
		}
		kids()
		r.link = old
		return
	case atom.Strong, atom.B:
		styled(wsBold)
		return
	case atom.Em, atom.I, atom.Cite, atom.Dfn:
		styled(wsItalic)
		return
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		styled(wsCode)
		return
	case atom.Mark, atom.U, atom.Ins:
		styled(wsMark)
		return
	case atom.Small, atom.Sub, atom.Sup, atom.Figcaption, atom.Caption:
		if htmlBlock[n.DataAtom] {
			r.flush()
		}
		styled(wsDim)
		if htmlBlock[n.DataAtom] {
			r.flush()
		}
		return
	case atom.Input, atom.Textarea:
		if t := strings.ToLower(attr(n, "type")); t == "hidden" {
			return
		}
		w := attr(n, "placeholder")
		if w == "" {
			w = attr(n, "value")
		}
		r.cur = append(r.cur, wRun{"[ " + w + " ]", wsDim, r.link})
		return
	case atom.Button:
		r.cur = append(r.cur, wRun{"\u00a0‹\u00a0" + strings.ReplaceAll(squash(textOf(n)), " ", "\u00a0") + "\u00a0›\u00a0", wsButton, r.link})
		return
	case atom.Summary:
		r.flush()
		r.cur = append(r.cur, wRun{"▾ ", wsMark, -1})
		styled(wsBold)
		r.flush()
		return
	}
	if htmlBlock[n.DataAtom] {
		r.flush()
		kids()
		r.flush()
		return
	}
	kids()
}

func hostOf(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.TrimPrefix(s, "//")
	s = strings.TrimPrefix(s, "www.")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

// videoAddr makes an embedded player's address into the video's own page (mpv plays that).
func videoAddr(src string) string {
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	for _, p := range []string{"youtube.com/embed/", "youtube-nocookie.com/embed/"} {
		if i := strings.Index(src, p); i >= 0 {
			id := src[i+len(p):]
			if j := strings.IndexAny(id, "?#/"); j >= 0 {
				id = id[:j]
			}
			return "https://www.youtube.com/watch?v=" + id
		}
	}
	return src
}

// ---- laying the blocks out in lines ----------------------------------------------------------

// layoutMarkup lays a page's markup out w cells wide.
func layoutMarkup(markup string, w int) *webLayout { return layoutMarkupFor(markup, w, false) }

// layoutMarkupFor: edit, the site can be edited (buttons and pictures not
// linked yet can be chosen too, to link them with Alt + L).
func layoutMarkupFor(markup string, w int, edit bool) *webLayout {
	w = max(w, 16)
	nodes := parseMarkup(markup)
	r := &webReader{link: -1, order: linkOrder(nodes), edit: edit}
	for _, n := range nodes {
		r.walk(n)
	}
	r.flush()
	L := &webLayout{links: r.links, anchors: map[string]int{}, w: w}
	for i := range L.links {
		L.links[i].row = -1
	}
	blank := func() {
		if n := len(L.lines); n > 0 && len(L.lines[n-1].runs) > 0 {
			L.lines = append(L.lines, wLine{pad: -1})
		}
	}
	put := func(runs []wRun, pad int) {
		ln := wLine{runs: runs, pad: pad}
		for _, x := range runs {
			ln.w += runewidth.StringWidth(x.text)
			if x.link >= 0 && L.links[x.link].row < 0 {
				L.links[x.link].row = len(L.lines)
			}
		}
		L.lines = append(L.lines, ln)
	}
	prevKind := ""
	for _, b := range r.blocks {
		if b.id != "" {
			L.anchors[b.id] = len(L.lines)
		}
		tone := func(st int) int {
			switch {
			case b.dim && st == wsText:
				return wsDim
			case b.quote && st == wsText:
				return wsQuote
			}
			return st
		}
		switch b.kind {
		case "h1":
			blank()
			t := squash(runsText(b.runs))
			if runewidth.StringWidth(t)*2+2 <= w-4 {
				t = spaced(strings.ToUpper(t))
			}
			for _, l := range wrapRuns([]wRun{{t, wsH1, firstLink(b.runs)}}, w-4) {
				put(l, -1)
			}
			put([]wRun{{ornament(min(w-4, max(16, runewidth.StringWidth(t)+6))), wsRule, -1}}, -1)
			L.lines = append(L.lines, wLine{pad: -1})
		case "h2":
			blank()
			runs := append([]wRun{{"◆  ", wsRule, -1}}, restyle(b.runs, wsH2)...)
			runs = append(runs, wRun{"  ◆", wsRule, -1})
			for _, l := range wrapRuns(runs, w-4) {
				put(l, -1)
			}
			L.lines = append(L.lines, wLine{pad: -1})
		case "h3":
			blank()
			for _, l := range wrapRuns(restyle(b.runs, wsH3), w-4) {
				put(l, -1)
			}
		case "li":
			if prevKind != "li" {
				blank()
			}
			runs := append([]wRun{{b.mark + " ", wsMark, -1}}, b.runs...)
			for i := range runs {
				runs[i].st = tone(runs[i].st)
			}
			for _, l := range wrapRuns(runs, w-8) {
				put(l, -1)
			}
		case "pre":
			blank()
			mw := 0
			for _, l := range b.pre {
				mw = max(mw, runewidth.StringWidth(l))
			}
			mw = min(mw, w-2)
			pad := max(0, (w-mw)/2)
			for _, l := range b.pre {
				put([]wRun{{runewidth.Truncate(l, w-2, "…"), wsCode, -1}}, pad)
			}
			L.lines = append(L.lines, wLine{pad: -1})
		case "rule":
			blank()
			put([]wRun{{ornament(min(w-8, 40)), wsRule, -1}}, -1)
			L.lines = append(L.lines, wLine{pad: -1})
		case "table":
			blank()
			rows := boxTable(b.rows, b.head, w-2)
			mw := 0
			for _, l := range rows {
				mw = max(mw, runewidth.StringWidth(l))
			}
			pad := max(0, (w-mw)/2)
			for i, l := range rows {
				st := wsTable
				if b.head && i == 1 {
					st = wsH3
				}
				put([]wRun{{l, st, -1}}, pad)
			}
			L.lines = append(L.lines, wLine{pad: -1})
		case "video":
			blank()
			for _, l := range wrapRuns(b.runs, w-4) {
				put(l, -1)
			}
			L.lines = append(L.lines, wLine{pad: -1})
		default:
			if prevKind != "p" || b.quote || b.dim {
				blank()
			}
			runs := append([]wRun{}, b.runs...)
			for i := range runs {
				runs[i].st = tone(runs[i].st)
			}
			if b.quote {
				runs = append(append([]wRun{{"❝ ", wsRule, -1}}, runs...), wRun{" ❞", wsRule, -1})
			}
			width := w - 6
			if b.quote {
				width = w - 12
			}
			for _, l := range wrapRuns(runs, min(width, 72)) {
				put(l, -1)
			}
			L.lines = append(L.lines, wLine{pad: -1})
		}
		prevKind = b.kind
	}
	for len(L.lines) > 0 && len(L.lines[len(L.lines)-1].runs) == 0 {
		L.lines = L.lines[:len(L.lines)-1]
	}
	if len(L.lines) == 0 {
		put([]wRun{{"This page is empty. E writes its markup.", wsDim, -1}}, -1)
	}
	return L
}

func runsText(rs []wRun) string {
	var b strings.Builder
	for _, x := range rs {
		b.WriteString(x.text)
	}
	return b.String()
}

func firstLink(rs []wRun) int {
	for _, x := range rs {
		if x.link >= 0 {
			return x.link
		}
	}
	return -1
}

func restyle(rs []wRun, st int) []wRun {
	out := append([]wRun{}, rs...)
	for i := range out {
		if out[i].st == wsText || out[i].st == wsBold {
			out[i].st = st
		}
	}
	return out
}

// spaced puts a gap between letters and a wider one between words:
// "MY HOME" → "M Y   H O M E". The gaps do not break, so it stays one line.
func spaced(s string) string {
	var b strings.Builder
	for i, w := range strings.Fields(s) {
		if i > 0 {
			b.WriteString("\u00a0\u00a0\u00a0")
		}
		for j, r := range []rune(w) {
			if j > 0 {
				b.WriteRune('\u00a0')
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ornament is the line under a heading: ─── ✦ ───.
func ornament(w int) string {
	side := max(2, (w-3)/2)
	return strings.Repeat("─", side) + " ✦ " + strings.Repeat("─", side)
}

// wrapRuns folds runs into lines at most w wide, at spaces; "\n" breaks a line.
func wrapRuns(runs []wRun, w int) [][]wRun {
	w = max(w, 8)
	type word struct {
		r     wRun
		space bool // a space before it
		nl    bool // a line break before it
	}
	var words []word
	space, nl := false, false
	for _, x := range runs {
		t := x.text
		for t != "" {
			c, size := utf8.DecodeRuneInString(t)
			if c == '\n' {
				nl, space = true, false
				t = t[size:]
				continue
			}
			if c == ' ' || c == '\t' || c == '\r' {
				space = true
				t = t[size:]
				continue
			}
			end := strings.IndexAny(t, " \t\r\n")
			if end < 0 {
				end = len(t)
			}
			words = append(words, word{wRun{t[:end], x.st, x.link}, space, nl})
			space, nl = false, false
			t = t[end:]
		}
	}
	var out [][]wRun
	var line []wRun
	lw := 0
	push := func() {
		if len(line) > 0 {
			out = append(out, line)
		}
		line, lw = nil, 0
	}
	for _, wd := range words {
		ww := runewidth.StringWidth(wd.r.text)
		if wd.nl {
			push()
		}
		gap := 0
		if wd.space && len(line) > 0 {
			gap = 1
		}
		if lw+gap+ww > w && len(line) > 0 {
			push()
			gap = 0
		}
		for ww > w { // a word longer than the line
			cut := runewidth.Truncate(wd.r.text, w, "")
			if cut == "" {
				break
			}
			line = append(line, wRun{cut, wd.r.st, wd.r.link})
			push()
			wd.r.text = wd.r.text[len(cut):]
			ww = runewidth.StringWidth(wd.r.text)
		}
		if gap == 1 {
			prev := line[len(line)-1]
			l := -1
			if prev.link == wd.r.link {
				l = prev.link
			}
			st := wsText
			if prev.st == wd.r.st {
				st = prev.st
			}
			line = append(line, wRun{" ", st, l})
		}
		line = append(line, wd.r)
		lw += gap + ww
	}
	push()
	// runs of the same look and link side by side become one
	for i, l := range out {
		var m []wRun
		for _, x := range l {
			if n := len(m); n > 0 && m[n-1].st == x.st && m[n-1].link == x.link {
				m[n-1].text += x.text
				continue
			}
			m = append(m, x)
		}
		out[i] = m
	}
	return out
}

// boxTable draws rows as a table with lines, at most w wide.
func boxTable(rows [][]string, head bool, w int) []string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	ws := make([]int, cols)
	for _, r := range rows {
		for i, c := range r {
			ws[i] = max(ws[i], runewidth.StringWidth(c))
		}
	}
	total := func() int {
		t := 1
		for _, x := range ws {
			t += x + 3
		}
		return t
	}
	for total() > w { // the widest column gives way
		big := 0
		for i := range ws {
			if ws[i] > ws[big] {
				big = i
			}
		}
		if ws[big] <= 3 {
			break
		}
		ws[big]--
	}
	rule := func(l, m, r string) string {
		var b strings.Builder
		b.WriteString(l)
		for i, x := range ws {
			b.WriteString(strings.Repeat("─", x+2))
			if i < cols-1 {
				b.WriteString(m)
			}
		}
		return b.String() + r
	}
	cellRow := func(r []string) string {
		var b strings.Builder
		b.WriteString("│")
		for i := 0; i < cols; i++ {
			c := ""
			if i < len(r) {
				c = runewidth.Truncate(r[i], ws[i], "…")
			}
			gap := ws[i] - runewidth.StringWidth(c)
			b.WriteString(" " + strings.Repeat(" ", gap/2) + c + strings.Repeat(" ", gap-gap/2) + " │")
		}
		return b.String()
	}
	out := []string{rule("╭", "┬", "╮")}
	for i, r := range rows {
		out = append(out, cellRow(r))
		if i == 0 && head && len(rows) > 1 {
			out = append(out, rule("├", "┼", "┤"))
		}
	}
	return append(out, rule("╰", "┴", "╯")) // a header row is line 1
}

// ---- painting ------------------------------------------------------------------------------

// webStyleOf is the colours of a look: foreground, bold, italic, underline.
func webStyleOf(st int) (string, bool, bool, bool) {
	p := themes[currentTheme]
	switch st {
	case wsBold:
		return p.Strong, true, false, false
	case wsItalic:
		return p.Emphasis, false, true, false
	case wsCode:
		return p.String, false, false, false
	case wsH2:
		return cAccent, true, false, false
	case wsH3:
		return cEmber, true, false, false
	case wsQuote:
		return p.Emphasis, false, true, false
	case wsDim:
		return cDim, false, true, false
	case wsRule:
		return cDim, false, false, false
	case wsImage:
		return cWarning, false, true, false
	case wsVideo:
		return cAccent, true, false, false
	case wsTable:
		return cStatusText, false, false, false
	case wsMark:
		return cAccent, false, false, false
	case wsButton:
		return cGlow, true, false, false
	}
	return cStatusText, false, false, false
}

// paint draws line i of the layout, w cells wide on bg; sel is the chosen link.
func (L *webLayout) paint(i, w, sel int, bg string) string {
	var b strings.Builder
	if i < 0 || i >= len(L.lines) {
		b.WriteString(sgr(cText, bg, false, false, false) + strings.Repeat(" ", max(w, 0)) + ansiReset)
		return b.String()
	}
	ln := L.lines[i]
	pad := ln.pad
	if pad < 0 {
		pad = max(0, (w-ln.w)/2)
	}
	pad = min(pad, w)
	b.WriteString(sgr(cText, bg, false, false, false) + strings.Repeat(" ", pad))
	used := pad
	for _, x := range ln.runs {
		t := x.text
		tw := runewidth.StringWidth(t)
		if used+tw > w {
			t = runewidth.Truncate(t, w-used, "")
			tw = runewidth.StringWidth(t)
		}
		if tw == 0 {
			continue
		}
		if x.st == wsH1 && x.link < 0 {
			b.WriteString(glowText(t, bg))
		} else {
			fg, bold, ital, und := webStyleOf(x.st)
			rbg := bg
			if x.st == wsCode {
				rbg = mixHex(bg, cCurrentLine, 1)
			}
			if x.st == wsButton { // a filled pill
				rbg = mixHex(bg, cEmber, 0.3)
				if x.link >= 0 && x.link == sel {
					fg, rbg = cBG, cAccent
				}
				b.WriteString(sgr(fg, rbg, true, false, false) + t)
				used += tw
				continue
			}
			if x.link >= 0 {
				if x.st == wsText || x.st == wsDim || x.st == wsQuote {
					fg = cAccent
				}
				und = strings.TrimSpace(t) != ""
				if x.link == sel {
					fg, rbg, und = cGlow, cSelection, false
				}
			}
			b.WriteString(sgr(fg, rbg, bold, ital, und) + t)
		}
		used += tw
	}
	b.WriteString(sgr(cText, bg, false, false, false) + strings.Repeat(" ", max(0, w-used)) + ansiReset)
	return b.String()
}

// linkAt is the link at cell x (from the column's left) of line i, or -1.
func (L *webLayout) linkAt(i, x, w int) int {
	if i < 0 || i >= len(L.lines) {
		return -1
	}
	ln := L.lines[i]
	pad := ln.pad
	if pad < 0 {
		pad = max(0, (w-ln.w)/2)
	}
	at := pad
	for _, r := range ln.runs {
		rw := runewidth.StringWidth(r.text)
		if x >= at && x < at+rw {
			return r.link
		}
		at += rw
	}
	return -1
}
