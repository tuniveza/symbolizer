package main

// ---- Alt + Shift + W on any file: a one-page website --------------------------------------------
//
// The owner asked, 19 Dec 2026: whatever is written in a file (.stamped,
// .txt and so on), Alt + Shift + W makes it a one-page textual website,
// "correctly formatted based on textual context, content". The words are
// read for what they are:
//
//   - a title: a first line on its own (or a Markdown # line, or a line
//     underlined with === or ---); with none, the file's name;
//   - headings: a short line on its own with no full stop (ALL CAPS ones
//     too; one ending in “:” is a smaller one), Markdown #, ## …;
//   - lists: lines starting -, *, •, 1., a) …;
//   - tables: lines with | between cells, or columns lined up by tabs or
//     spaces; lines of “Name: words” become a two-column table;
//   - quotes: lines starting >; code and drawings: indented lines, ``` …
//     blocks, box-drawing and other drawn lines, kept exactly as they are;
//   - a line of ---, ***, ═══ or ✦ ✦ ✦: a divider;
//   - in the words: **bold**, *italic*, `code`, [links](…), ![pictures](…)
//     and web addresses;
//   - short lines (a poem, an address) keep their line breaks; long
//     wrapped lines are joined into paragraphs.
//
// A program's code becomes a page of its code; a .csv or .tsv a table; an
// .html file its own page; a .stamped file Stamper's pages, one after the
// other. The page is Emberistal and centred, like every .website page.

import (
	"encoding/csv"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	txtMdHead  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	txtItem    = regexp.MustCompile(`^(\s*)([-*+•·▪◦‣–]|\d{1,3}[.)]|[a-zA-Z][.)])\s+(.*)$`)
	txtKV      = regexp.MustCompile(`^([^:|]{1,28}?):\s+(\S.*)$`)
	txtTblSep  = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	txtCols    = regexp.MustCompile(`\t+| {2,}`)
	txtInline  = regexp.MustCompile("`([^`]+)`" + `|!\[([^\]]*)\]\(([^)\s]+)\)|\[([^\]]+)\]\(([^)\s]+)\)|` + urlRe.String())
	txtBold    = regexp.MustCompile(`\*\*([^*]+?)\*\*|__([^_]+?)__`)
	txtItalic  = regexp.MustCompile(`(^|[\s(“"'])[*_]([^*_\s][^*_]*?)[*_]([\s).,;:!?”"']|$)`)
	txtOrdered = regexp.MustCompile(`^\d{1,3}[.)]$|^[a-zA-Z][.)]$`)
)

// txtPage is the page being made: its parts, each in the section it belongs to.
type txtPage struct {
	out  []string
	sect string // the section open now: "text", "table", "diagram" or ""
}

func (p *txtPage) in(sect string) {
	if p.sect == sect {
		return
	}
	if p.sect != "" {
		p.out = append(p.out, "</section>")
	}
	if sect != "" {
		p.out = append(p.out, `<section class="`+sect+`">`)
	}
	p.sect = sect
}

func (p *txtPage) put(sect string, lines ...string) {
	p.in(sect)
	for _, l := range lines {
		p.out = append(p.out, "  "+l)
	}
}

// inlineText is a line's words as markup: escaped, with Markdown's
// **bold**, *italic*, `code`, links and pictures, and web addresses as links.
func inlineText(s string) string {
	var b strings.Builder
	last := 0
	words := func(t string) string {
		t = html.EscapeString(t)
		t = txtBold.ReplaceAllStringFunc(t, func(x string) string {
			return "<strong>" + x[2:len(x)-2] + "</strong>"
		})
		return txtItalic.ReplaceAllString(t, "$1<em>$2</em>$3")
	}
	for _, mt := range txtInline.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(words(s[last:mt[0]]))
		g := func(i int) string {
			if mt[2*i] < 0 {
				return ""
			}
			return s[mt[2*i]:mt[2*i+1]]
		}
		switch {
		case mt[2] >= 0:
			b.WriteString("<code>" + html.EscapeString(g(1)) + "</code>")
		case mt[6] >= 0:
			b.WriteString(`<img src="` + html.EscapeString(g(3)) + `" alt="` + html.EscapeString(g(2)) + `">`)
		case mt[10] >= 0:
			b.WriteString(`<a href="` + html.EscapeString(g(5)) + `">` + words(g(4)) + `</a>`)
		default:
			u := s[mt[0]:mt[1]]
			b.WriteString(`<a href="` + html.EscapeString(u) + `">` + html.EscapeString(u) + `</a>`)
		}
		last = mt[1]
	}
	b.WriteString(words(s[last:]))
	return b.String()
}

// isRuleLine: a line that is only a divider (---, ***, ═══, ✦ ✦ ✦ …).
func isRuleLine(t string) bool {
	t = strings.ReplaceAll(t, " ", "")
	if len([]rune(t)) < 3 {
		return false
	}
	first := []rune(t)[0]
	if !strings.ContainsRune("-=*_~─━═┄┈·•✦◆❖+#", first) {
		return false
	}
	for _, r := range t {
		if r != first {
			return false
		}
	}
	return true
}

// isUnderline: a line of = or - under a title (Setext).
func isUnderline(t string) (int, bool) {
	t = strings.TrimSpace(t)
	if len(t) < 3 {
		return 0, false
	}
	if strings.Trim(t, "=") == "" {
		return 1, true
	}
	if strings.Trim(t, "-") == "" {
		return 2, true
	}
	return 0, false
}

// isDrawn: a line drawn with box-drawing or other symbols, not words.
func isDrawn(l string) bool {
	t := strings.TrimSpace(l)
	if t == "" {
		return false
	}
	sym, all := 0, 0
	for _, r := range t {
		if r == ' ' {
			continue
		}
		all++
		if r >= 0x2500 && r <= 0x259F { // box drawing and blocks
			return true
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".,;:!?'\"()-’“”", r) {
			sym++
		}
	}
	return all >= 3 && sym*10 >= all*4
}

// splitCells cuts a table row into its cells.
func splitCells(l string) []string {
	t := strings.TrimSpace(l)
	var cells []string
	if strings.Contains(t, "|") {
		t = strings.TrimSuffix(strings.TrimPrefix(t, "|"), "|")
		cells = strings.Split(t, "|")
	} else {
		cells = txtCols.Split(t, -1)
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func numeric(s string) bool {
	has := false
	for _, r := range s {
		if unicode.IsDigit(r) {
			has = true
		} else if !strings.ContainsRune(" .,-+%£$€:/x", r) {
			return false
		}
	}
	return has
}

func tableMarkup(rows [][]string, head bool) []string {
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	out := []string{"<table>"}
	for i, r := range rows {
		tag := "td"
		if i == 0 && head {
			tag = "th"
		}
		var b strings.Builder
		b.WriteString("  <tr>")
		for j := 0; j < w; j++ {
			c := ""
			if j < len(r) {
				c = r[j]
			}
			b.WriteString("<" + tag + ">" + inlineText(c) + "</" + tag + ">")
		}
		b.WriteString("</tr>")
		out = append(out, b.String())
	}
	return append(out, "</table>")
}

func preMarkup(lines []string) string {
	ind := -1
	for _, l := range lines {
		if strings.TrimSpace(l) != "" && (ind < 0 || indentOf(l) < ind) {
			ind = indentOf(l)
		}
	}
	var rows []string
	for _, l := range lines {
		l = strings.ReplaceAll(l, "\t", "    ")
		rs := []rune(l)
		rows = append(rows, html.EscapeString(strings.TrimRight(string(rs[min(max(ind, 0), len(rs)):]), " ")))
	}
	return "<pre>" + strings.Join(rows, "\n") + "</pre>"
}

// textMarkup reads words for what they are (see the top of this file) and
// gives the title found (or "") and the page's markup under its header.
// md: Markdown, so a line on its own is no heading unless marked with #.
func textMarkup(text string, md bool) (string, []string) { return textRead(text, md, true) }

// textBody: words read the same way, with no title taken from them (a
// Stamper text cell: its page has its own title).
func textBody(text string) []string {
	_, out := textRead(text, false, false)
	if len(out) == 0 {
		return []string{`<section class="text">`, "</section>"}
	}
	return out
}

func textRead(text string, md, takeTitle bool) (string, []string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	n := len(lines)
	blank := func(i int) bool { return i < 0 || i >= n || strings.TrimSpace(lines[i]) == "" }
	p := &txtPage{}
	title := ""
	heading := func(level int, words string) {
		words = strings.TrimSpace(words)
		if takeTitle && title == "" && len(p.out) == 0 {
			title = words
			return
		}
		tag := "h2"
		if level >= 3 {
			tag = "h3"
		}
		p.put("text", "<"+tag+">"+inlineText(words)+"</"+tag+">")
	}
	// starts: does line i start something other than a paragraph?
	starts := func(i int) bool {
		t := strings.TrimSpace(lines[i])
		return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || txtMdHead.MatchString(t) ||
			isRuleLine(t) || strings.HasPrefix(t, ">") || txtItem.MatchString(lines[i])
	}
	for i := 0; i < n; {
		l := lines[i]
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			i++
			continue
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"): // a code block
			fence := t[:3]
			j := i + 1
			for j < n && !strings.HasPrefix(strings.TrimSpace(lines[j]), fence) {
				j++
			}
			p.put("diagram", preMarkup(lines[i+1:min(j, n)]))
			i = j + 1
			continue
		case txtMdHead.MatchString(t):
			mt := txtMdHead.FindStringSubmatch(t)
			level := len(mt[1])
			if level == 1 && title != "" {
				level = 2
			}
			heading(level, mt[2])
			i++
			continue
		}
		if lv, ok := isUnderline(lineAt(lines, i+1)); ok && !isRuleLine(t) && !txtItem.MatchString(l) && len([]rune(t)) <= 90 {
			heading(lv, t) // a line underlined with === or ---
			i += 2
			continue
		}
		if isRuleLine(t) {
			p.put("text", "<hr>")
			i++
			continue
		}
		// a table with | between cells
		if strings.Count(t, "|") >= 1 && i+1 < n && (txtTblSep.MatchString(lines[i+1]) || strings.Count(t, "|") >= 2 && strings.Count(lineAt(lines, i+1), "|") >= 2) {
			var rows [][]string
			head := false
			j := i
			for j < n && strings.Contains(lines[j], "|") && strings.TrimSpace(lines[j]) != "" {
				if txtTblSep.MatchString(lines[j]) {
					head = j == i+1
				} else {
					rows = append(rows, splitCells(lines[j]))
				}
				j++
			}
			if !head && len(rows) >= 3 {
				head = !numeric(strings.Join(rows[0], "")) && numeric(strings.Join(rows[1], ""))
			}
			p.put("table", tableMarkup(rows, head)...)
			i = j
			continue
		}
		// a quote
		if strings.HasPrefix(t, ">") {
			var q []string
			j := i
			for j < n && strings.HasPrefix(strings.TrimSpace(lines[j]), ">") {
				q = append(q, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[j]), ">")))
				j++
			}
			p.put("text", "<blockquote>"+joinWords(q, md)+"</blockquote>")
			i = j
			continue
		}
		// a list
		if txtItem.MatchString(l) {
			mt := txtItem.FindStringSubmatch(l)
			tag := "ul"
			if txtOrdered.MatchString(mt[2]) {
				tag = "ol"
			}
			items := []string{}
			base := indentOf(l)
			j := i
			for j < n {
				if blank(j) {
					if j+1 < n && txtItem.MatchString(lines[j+1]) && indentOf(lines[j+1]) >= base {
						j++
						continue // a list with blank lines between its items
					}
					break
				}
				if m := txtItem.FindStringSubmatch(lines[j]); m != nil {
					items = append(items, strings.TrimSpace(m[3]))
				} else if indentOf(lines[j]) > base && len(items) > 0 {
					items[len(items)-1] += " " + strings.TrimSpace(lines[j]) // the item carries on
				} else {
					break
				}
				j++
			}
			var out []string
			out = append(out, "<"+tag+">")
			for _, it := range items {
				out = append(out, "  <li>"+inlineText(it)+"</li>")
			}
			out = append(out, "</"+tag+">")
			p.put("text", out...)
			i = j
			continue
		}
		// a block: the lines up to a blank one
		j := i
		for j < n && !blank(j) && (j == i || !starts(j)) {
			j++
		}
		block := lines[i:j]
		i = j
		if first := strings.TrimSpace(block[0]); !md && len(block) >= 3 && looksLikeHeading(first) && !isDrawn(block[0]) {
			rest := block[1:]
			if _, ok := alignedTable(rest); ok && len(txtCols.Split(first, -1)) < 2 || allKV(rest) && !txtKV.MatchString(first) {
				level := 2 // a heading straight over a table
				if strings.HasSuffix(first, ":") {
					level, first = 3, strings.TrimSuffix(first, ":")
				}
				heading(level, first)
				block = rest
			}
		}
		indented, drawn := true, 0
		for _, b := range block {
			indented = indented && indentOf(b) >= 4
			if isDrawn(b) {
				drawn++
			}
		}
		if indented || drawn*2 >= len(block) && drawn > 0 { // code or a drawing: kept as it is
			p.put("diagram", preMarkup(block))
			continue
		}
		if rows, ok := alignedTable(block); ok {
			head := len(rows) >= 2 && !numeric(strings.Join(rows[0], "")) && (len(rows) >= 3 || numeric(strings.Join(rows[1], "")))
			p.put("table", tableMarkup(rows, head)...)
			continue
		}
		if len(block) >= 2 && allKV(block) { // Name: words
			var rows [][]string
			for _, b := range block {
				m := txtKV.FindStringSubmatch(strings.TrimSpace(b))
				rows = append(rows, []string{"**" + strings.TrimSpace(m[1]) + "**", m[2]})
			}
			p.put("table", tableMarkup(rows, false)...)
			continue
		}
		if !md && len(block) == 1 && looksLikeHeading(t) && moreAfter(lines, i) {
			level := 2
			if strings.HasSuffix(t, ":") {
				level, t = 3, strings.TrimSuffix(t, ":")
			}
			heading(level, t)
			continue
		}
		if !md && takeTitle && len(block) == 1 && title == "" && len(p.out) == 0 && looksLikeHeading(t) {
			heading(1, t) // a short first line on its own: the title
			continue
		}
		var words []string
		for _, b := range block {
			words = append(words, strings.TrimSpace(b))
		}
		p.put("text", "<p>"+joinWords(words, md || longLines(block))+"</p>")
	}
	p.in("")
	return title, p.out
}

func lineAt(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}

// moreAfter: are there more words after line i (so a line can be a heading over them)?
func moreAfter(lines []string, i int) bool {
	for _, l := range lines[min(i, len(lines)):] {
		if strings.TrimSpace(l) != "" {
			return true
		}
	}
	return false
}

// looksLikeHeading: a short line with no full stop, as a heading is written.
func looksLikeHeading(t string) bool {
	rs := []rune(t)
	if len(rs) == 0 || len(rs) > 60 || len(strings.Fields(t)) > 10 {
		return false
	}
	if strings.ContainsRune(".!?,;…", rs[len(rs)-1]) || strings.Contains(t, "://") {
		return false
	}
	return unicode.IsUpper(rs[0]) || unicode.IsDigit(rs[0]) || !unicode.IsLetter(rs[0])
}

// longLines: lines wrapped to a width (joined into one paragraph), not short lines kept apart.
func longLines(block []string) bool {
	if len(block) < 2 {
		return true
	}
	total := 0
	for _, b := range block {
		total += len([]rune(strings.TrimSpace(b)))
	}
	return total/len(block) >= 50
}

// joinWords: lines as one paragraph (join) or with their line breaks.
func joinWords(lines []string, join bool) string {
	var parts []string
	for i, l := range lines {
		hard := strings.HasSuffix(l, "  ") || strings.HasSuffix(l, "\\")
		l = strings.TrimSpace(strings.TrimSuffix(l, "\\"))
		parts = append(parts, inlineText(l))
		if i < len(lines)-1 {
			if join && !hard {
				parts = append(parts, " ")
			} else {
				parts = append(parts, "<br>")
			}
		}
	}
	return strings.Join(parts, "")
}

func allKV(block []string) bool {
	for _, b := range block {
		t := strings.TrimSpace(b)
		if !txtKV.MatchString(t) || strings.Contains(strings.SplitN(t, ":", 2)[0], "://") {
			return false
		}
	}
	return true
}

// alignedTable: lines whose words stand in the same columns, split by tabs or two or more spaces.
func alignedTable(block []string) ([][]string, bool) {
	if len(block) < 2 {
		return nil, false
	}
	var rows [][]string
	cols, long := -1, 0
	for _, b := range block {
		t := strings.TrimSpace(b)
		cells := txtCols.Split(t, -1)
		if len(cells) < 2 || cols >= 0 && len(cells) != cols {
			return nil, false
		}
		cols = len(cells)
		for _, c := range cells {
			if len([]rune(c)) > 30 {
				long++
			}
		}
		rows = append(rows, cells)
	}
	return rows, long*3 <= len(rows)*cols
}

// prettyTitle makes a file's name a title: notes_for-today.txt → Notes for today.
func prettyTitle(path string) string {
	b := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	b = strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(b))
	if b == "" {
		return "Untitled"
	}
	rs := []rune(b)
	rs[0] = unicode.ToUpper(rs[0])
	return string(rs)
}

// textSite is the one-page website made from a file's words. code: a
// program's code (lang: its language's name); dir: the file's folder, for
// its pictures.
func textSite(path, text string, code bool, lang, dir string, stamped func() *site) *site {
	s := &site{CSS: emberistalCSS, Root: dir, Home: "index"}
	name := filepath.Base(path)
	if path == "" {
		name = "a new file"
	}
	ext := strings.ToLower(filepath.Ext(path))
	title := ""
	var body []string
	foot := "<footer>From " + html.EscapeString(name) + "  ·  made with Symbolizer</footer>"
	switch {
	case ext == ".stamped" && stamped != nil && stamped() != nil:
		return oneStampPage(stamped(), name)
	case ext == ".html" || ext == ".htm" || ext == ".xhtml":
		if doc, err := xhtml.Parse(strings.NewReader(text)); err == nil {
			if t := findAtom(doc, atom.Title); t != nil {
				title = squash(textOf(t))
			}
			if b := findAtom(doc, atom.Body); b != nil {
				cleanBody(b)
				var parts []string
				for c := b.FirstChild; c != nil; c = c.NextSibling {
					if pm := strings.TrimSpace(prettyMarkup(c)); pm != "" {
						parts = append(parts, pm)
					}
				}
				body = parts
			}
		}
	case ext == ".csv" || ext == ".tsv":
		r := csv.NewReader(strings.NewReader(text))
		if ext == ".tsv" {
			r.Comma = '\t'
		}
		r.FieldsPerRecord, r.LazyQuotes = -1, true
		if rows, err := r.ReadAll(); err == nil && len(rows) > 0 {
			body = append([]string{`<section class="table">`}, indentAll(tableMarkup(rows, true), "  ")...)
			body = append(body, "</section>")
		}
	case code:
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		about := plural(len(lines), "line")
		if lang != "" {
			about += " of " + lang
		}
		title = name
		body = []string{`<section class="diagram">`, "  " + preMarkup(lines), "</section>"}
		s.Title = title
		s.Pages = []*sitePage{{Name: "index", Title: title, HTML: strings.Join(append([]string{"<header>", "  <h1>" + html.EscapeString(title) + "</h1>", "  <p>" + html.EscapeString(about) + "</p>", "</header>"}, append(body, foot)...), "\n")}}
		return s
	}
	if body == nil {
		md := ext == ".md" || ext == ".markdown" || ext == ".mdown"
		title, body = textMarkup(text, md)
	}
	if title == "" {
		title = prettyTitle(path)
	}
	s.Title = title
	head := []string{"<header>", "  <h1>" + inlineText(title) + "</h1>"}
	if len(body) >= 3 && body[0] == `<section class="text">` && strings.HasPrefix(body[1], "  <p>") && len(body[1]) < 160 && !strings.Contains(body[1], "<br>") {
		head = append(head, body[1]) // a short line under the title: its subtitle
		body = body[2:]
		if body[0] == "</section>" {
			body = body[1:]
		} else {
			body = append([]string{`<section class="text">`}, body...)
		}
	}
	mk := append(append(head, "</header>"), body...)
	mk = append(mk, foot)
	s.Pages = []*sitePage{{Name: "index", Title: title, HTML: strings.Join(mk, "\n")}}
	return s
}

func indentAll(lines []string, ind string) []string {
	for i := range lines {
		lines[i] = ind + lines[i]
	}
	return lines
}

// textToWebsite is Alt + Shift + W in Text mode: the file on screen as a
// one-page website in ~/web, made again (same file) each time.
func (m *Model) textToWebsite() tea.Cmd { return m.websiteFromText("") }

// websiteFromText makes the website; note is said after.
func (m *Model) websiteFromText(note string) tea.Cmd {
	text := m.buf.Text()
	if strings.EqualFold(filepath.Ext(m.buf.Path), ".stamped") { // Stamper's own marker lines are not words
		marks := map[int]bool{}
		for _, a := range stampAreas(m.buf.Lines) {
			marks[a.marker] = true
		}
		var keep []string
		for i, l := range m.buf.Lines {
			if !marks[i] {
				keep = append(keep, string(l))
			}
		}
		text = strings.Join(keep, "\n")
	}
	if strings.TrimSpace(text) == "" {
		m.say("Nothing written here yet to make a website of.")
		return nil
	}
	m.saveNow()
	dir := ""
	if m.buf.Path != "" {
		dir, _ = filepath.Abs(filepath.Dir(m.buf.Path))
	}
	ext := strings.ToLower(filepath.Ext(m.buf.Path))
	prose := map[string]bool{"": true, ".txt": true, ".text": true, ".md": true, ".markdown": true, ".mdown": true, ".stamped": true, ".note": true, ".notes": true, ".csv": true, ".tsv": true, ".html": true, ".htm": true, ".xhtml": true, ".website": true}[ext]
	switch m.hl.Name {
	case "Text", "plaintext", "Markdown", "markdown":
		prose = true
	}
	lines := m.buf.Lines
	stamped := func() *site {
		pages, problem, _ := stampPages(lines)
		if problem != "" || len(pages) == 0 {
			return nil
		}
		return stampSite(lines, pages, dir)
	}
	s := textSite(m.buf.Path, text, !prose, m.hl.Name, dir, stamped)
	key := ""
	if m.buf.Path != "" {
		key = "text-website " + strings.TrimPrefix(stampSiteKey(m.buf.Path), "stamped-website ")
	}
	out := ""
	if key != "" {
		out = loadSettings()[key]
	}
	again := out != "" && fileExists(out)
	if !again {
		out = freeSitePath(webDir(), strings.ReplaceAll(siteName(s.Title), ".", "-")) // main.go → main-go.website
	}
	if err := saveSite(out, s); err != nil {
		m.sayErr("Could not write the website: " + err.Error())
		return nil
	}
	if key != "" {
		saveSetting(key, out)
	}
	ex := siteExportDir(out)
	if _, err := exportSite(s, ex); err != nil {
		m.sayErr("Wrote " + shortPath(out) + ", but its web page could not be written: " + err.Error())
		return nil
	}
	did := "Made"
	if again {
		did = "Updated"
	}
	m.say(did + " a one-page website, “" + s.Title + "”: " + shortPath(out) + ", its web page in " + shortPath(ex) + "/. Alt+M, then Web, opens it." + note)
	return nil
}

// oneStampPage puts Stamper's pages on one page, one after the other (the
// first page's title is the page's; the others' titles become headings).
func oneStampPage(st *site, name string) *site {
	var body []string
	for i, pg := range st.Pages {
		h := pg.HTML
		if i > 0 {
			h = strings.NewReplacer("<h1>", "<h2>", "</h1>", "</h2>", "<header>", "<section>", "</header>", "</section>", "<footer>", "<p><small>", "</footer>", "</small></p>").Replace(h)
			body = append(body, "<hr>")
		} else {
			h = strings.NewReplacer("<footer>", "<p><small>", "</footer>", "</small></p>").Replace(h)
		}
		body = append(body, h)
	}
	body = append(body, "<footer>From "+html.EscapeString(name)+"  ·  made with Symbolizer</footer>")
	return &site{Title: st.Title, Home: "index", Root: st.Root, CSS: st.CSS, Pages: []*sitePage{{Name: "index", Title: st.Title, HTML: strings.Join(body, "\n")}}}
}
