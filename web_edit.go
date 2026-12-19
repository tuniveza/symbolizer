package main

// ---- Web mode's editor: markup, CSS or a whole .website file, over the page --------------------
//
// E, S and A in Web mode open a box over the page with the text to edit:
// the page's markup written out as indented HTML, its CSS (the site's and
// the page's own, one text, a line between them), or the whole .website
// file. It is a small text editor in sy's colours, with undo. Esc saves and
// closes it; the page under it shows the change straight away.

import (
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

type webSnap struct {
	text     string
	row, col int
}

type webEditor struct {
	title, lang string // lang: "html", "css" or "website"
	lines       [][]rune
	row, col    int
	top, left   int
	undo, redo  []webSnap
	lastKind    string
	lastAt      time.Time
	changed     bool
	save        func(m *Model, text string) string // keeps the text; says what it did ("" fine)

	x0, y0, textX, textY, textH, textW int // where it was drawn, for the mouse
}

func newWebEditor(title, lang, text string, save func(m *Model, text string) string) *webEditor {
	e := &webEditor{title: title, lang: lang, save: save}
	for _, l := range strings.Split(text, "\n") {
		e.lines = append(e.lines, []rune(l))
	}
	return e
}

func (e *webEditor) text() string {
	ls := make([]string, len(e.lines))
	for i, l := range e.lines {
		ls[i] = string(l)
	}
	return strings.Join(ls, "\n")
}

// snap keeps the text for undo before a change of kind (typing, deleting …):
// a run of the same kind within a second is one step.
func (e *webEditor) snap(kind string) {
	if kind == e.lastKind && time.Since(e.lastAt) < time.Second && kind != "line" {
		e.lastAt = time.Now()
		return
	}
	e.undo = append(e.undo, webSnap{e.text(), e.row, e.col})
	if len(e.undo) > 400 {
		e.undo = e.undo[1:]
	}
	e.redo = nil
	e.lastKind, e.lastAt = kind, time.Now()
}

func (e *webEditor) restore(s webSnap) {
	e.lines = nil
	for _, l := range strings.Split(s.text, "\n") {
		e.lines = append(e.lines, []rune(l))
	}
	e.row, e.col = s.row, s.col
	e.clamp()
}

func (e *webEditor) clamp() {
	e.row = max(0, min(e.row, len(e.lines)-1))
	e.col = max(0, min(e.col, len(e.lines[e.row])))
}

func (e *webEditor) insert(s string) {
	e.changed = true
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\t", "  ")
	parts := strings.Split(s, "\n")
	line := e.lines[e.row]
	before, after := append([]rune{}, line[:e.col]...), append([]rune{}, line[e.col:]...)
	if len(parts) == 1 {
		e.lines[e.row] = append(append(before, []rune(parts[0])...), after...)
		e.col += len([]rune(parts[0]))
		return
	}
	var add [][]rune
	add = append(add, append(before, []rune(parts[0])...))
	for _, p := range parts[1 : len(parts)-1] {
		add = append(add, []rune(p))
	}
	lastP := []rune(parts[len(parts)-1])
	add = append(add, append(append([]rune{}, lastP...), after...))
	e.lines = append(e.lines[:e.row], append(add, e.lines[e.row+1:]...)...)
	e.row += len(parts) - 1
	e.col = len(lastP)
}

func leadSpace(l []rune) int {
	n := 0
	for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
		n++
	}
	return n
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' }

// ---- opening it --------------------------------------------------------------------------------

func (m *Model) webEditMarkup() {
	d := m.web.doc
	p := m.webPage()
	if p == nil {
		return
	}
	name := p.Name
	m.web.edit = newWebEditor("✎  Markup  ·  "+p.Title, "html", p.HTML, func(m *Model, text string) string {
		if pg := d.site.page(name); pg != nil {
			pg.HTML = trimBlankLines(text)
		}
		return ""
	})
	m.say("The page's markup. Esc saves and closes · Ctrl+Z undo · the page shows the change.")
}

func (m *Model) webEditCSS() {
	d := m.web.doc
	p := m.webPage()
	if p == nil {
		return
	}
	name := p.Name
	m.web.edit = newWebEditor("✎  CSS  ·  every page, then “"+p.Title+"” alone", "css", strings.TrimRight(webCSSOf(d.site, p), "\n"), func(m *Model, text string) string {
		siteCSS, pageCSS := splitWebCSS(text)
		d.site.CSS = siteCSS
		if pg := d.site.page(name); pg != nil {
			pg.CSS = pageCSS
		}
		return ""
	})
	m.say("The CSS: above the “only this page” line every page's, under it this page's own. Esc saves and closes.")
}

// splitWebCSS splits the CSS editor's text into the site's and the page's.
func splitWebCSS(text string) (string, string) {
	var site, page []string
	inPage := false
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		if t == webCSSSite {
			continue
		}
		if strings.HasPrefix(t, webCSSPage) {
			inPage = true
			continue
		}
		if inPage {
			page = append(page, l)
		} else {
			site = append(site, l)
		}
	}
	return trimBlankLines(strings.Join(site, "\n")), trimBlankLines(strings.Join(page, "\n"))
}

func (m *Model) webEditAll() {
	d := m.web.doc
	m.web.edit = newWebEditor("✎  The whole website  ·  "+shortPath(d.path), "website", strings.TrimRight(d.site.text(), "\n"), func(m *Model, text string) string {
		page := d.page
		d.site = parseSite(text)
		if d.site.page(page) == nil {
			d.page = d.site.Home
		}
		return ""
	})
	m.say("All of " + shortPath(d.path) + ": every page, its markup and CSS. ✦ lines start each part. Esc saves and closes.")
}

// webEditClose closes the editor; keep: save what was written.
func (m *Model) webEditClose(keep bool) {
	w := m.web
	e := w.edit
	if e == nil {
		return
	}
	w.edit = nil
	if keep && e.changed {
		e.save(m, e.text())
		m.webSave("Kept.")
	}
}

func (m *Model) webEditInsert(s string) {
	e := m.web.edit
	e.snap("paste")
	e.insert(s)
	e.lastKind = ""
}

// ---- keys ------------------------------------------------------------------------------------------

func (m *Model) webEditKey(k tea.Key) tea.Cmd {
	e := m.web.edit
	name := keyName(k)
	h := max(1, e.textH)
	switch name {
	case "esc":
		m.webEditClose(true)
		return nil
	case "ctrl+s":
		if e.changed {
			e.save(m, e.text())
			m.webSave("Saved.")
			e.changed = false
		} else {
			m.say("Nothing new to save.")
		}
		return nil
	case "ctrl+z":
		if len(e.undo) == 0 {
			m.say("Nothing to undo.")
			return nil
		}
		e.redo = append(e.redo, webSnap{e.text(), e.row, e.col})
		e.restore(e.undo[len(e.undo)-1])
		e.undo = e.undo[:len(e.undo)-1]
		e.lastKind, e.changed = "", true
	case "ctrl+y", "ctrl+shift+z":
		if len(e.redo) == 0 {
			m.say("Nothing to redo.")
			return nil
		}
		e.undo = append(e.undo, webSnap{e.text(), e.row, e.col})
		e.restore(e.redo[len(e.redo)-1])
		e.redo = e.redo[:len(e.redo)-1]
		e.lastKind, e.changed = "", true
	case "up":
		e.row--
	case "down":
		e.row++
	case "left":
		if e.col > 0 {
			e.col--
		} else if e.row > 0 {
			e.row--
			e.col = len(e.lines[e.row])
		}
	case "right":
		if e.col < len(e.lines[e.row]) {
			e.col++
		} else if e.row < len(e.lines)-1 {
			e.row++
			e.col = 0
		}
	case "ctrl+left":
		l := e.lines[e.row]
		for e.col > 0 && !wordRune(l[e.col-1]) {
			e.col--
		}
		for e.col > 0 && wordRune(l[e.col-1]) {
			e.col--
		}
	case "ctrl+right":
		l := e.lines[e.row]
		for e.col < len(l) && !wordRune(l[e.col]) {
			e.col++
		}
		for e.col < len(l) && wordRune(l[e.col]) {
			e.col++
		}
	case "home":
		if ls := leadSpace(e.lines[e.row]); e.col != ls {
			e.col = ls
		} else {
			e.col = 0
		}
	case "end":
		e.col = len(e.lines[e.row])
	case "pgup":
		e.row -= h - 1
		e.top -= h - 1
	case "pgdown":
		e.row += h - 1
		e.top += h - 1
	case "ctrl+home":
		e.row, e.col = 0, 0
	case "ctrl+end":
		e.row = len(e.lines) - 1
		e.col = len(e.lines[e.row])
	case "enter":
		e.snap("line")
		ind := strings.Repeat(" ", leadSpace(e.lines[e.row][:min(e.col, len(e.lines[e.row]))]))
		before := strings.TrimSpace(string(e.lines[e.row][:e.col]))
		if strings.HasSuffix(before, "{") || e.lang != "css" && strings.HasPrefix(before, "<") && !strings.HasPrefix(before, "</") && strings.HasSuffix(before, ">") && !strings.Contains(before, "</") && !strings.HasSuffix(before, "/>") && !htmlVoidLine(before) {
			ind += "  "
		}
		e.insert("\n" + ind)
	case "tab":
		e.snap("indent")
		e.lines[e.row] = append([]rune("  "), e.lines[e.row]...)
		e.col += 2
		e.changed = true
	case "shift+tab":
		e.snap("indent")
		n := min(2, leadSpace(e.lines[e.row]))
		e.lines[e.row] = e.lines[e.row][n:]
		e.col = max(0, e.col-n)
		e.changed = n > 0 || e.changed
	case "backspace":
		e.snap("delete")
		if e.col > 0 {
			l := e.lines[e.row]
			e.lines[e.row] = append(l[:e.col-1:e.col-1], l[e.col:]...)
			e.col--
		} else if e.row > 0 {
			prev := e.lines[e.row-1]
			e.col = len(prev)
			e.lines[e.row-1] = append(append([]rune{}, prev...), e.lines[e.row]...)
			e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
			e.row--
		}
		e.changed = true
	case "delete":
		e.snap("delete")
		l := e.lines[e.row]
		if e.col < len(l) {
			e.lines[e.row] = append(l[:e.col:e.col], l[e.col+1:]...)
		} else if e.row < len(e.lines)-1 {
			e.lines[e.row] = append(append([]rune{}, l...), e.lines[e.row+1]...)
			e.lines = append(e.lines[:e.row+1], e.lines[e.row+2:]...)
		}
		e.changed = true
	case "ctrl+k":
		e.snap("line")
		cut := string(e.lines[e.row])
		if len(e.lines) == 1 {
			e.lines[0] = nil
		} else {
			e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
		}
		e.changed = true
		e.clamp()
		m.say("Cut the line (it is on the clipboard).")
		return writeClipboard(cut + "\n")
	case "ctrl+d":
		e.snap("line")
		cp := append([]rune{}, e.lines[e.row]...)
		e.lines = append(e.lines[:e.row+1], append([][]rune{cp}, e.lines[e.row+1:]...)...)
		e.row++
		e.changed = true
	default:
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
			e.snap("type")
			e.insert(t)
		}
	}
	e.clamp()
	return nil
}

func htmlVoidLine(s string) bool {
	t := strings.TrimPrefix(s, "<")
	if i := strings.IndexAny(t, " >"); i >= 0 {
		t = t[:i]
	}
	return htmlVoid[strings.ToLower(t)]
}

func (m *Model) webEditClick(ms tea.Mouse) {
	e := m.web.edit
	if ms.Button != tea.MouseLeft || ms.Y < e.textY || ms.Y >= e.textY+e.textH || ms.X < e.textX {
		return
	}
	e.row = e.top + ms.Y - e.textY
	e.clamp()
	x := ms.X - e.textX + e.left
	l := e.lines[e.row]
	at, c := 0, 0
	for c < len(l) && at+runewidth.RuneWidth(l[c]) <= x {
		at += runewidth.RuneWidth(l[c])
		c++
	}
	e.col = c
}

// ---- colours ------------------------------------------------------------------------------------

// webColours gives every letter of the lines a colour ("" plain), for lang.
func webColours(lines []string, lang string) [][]string {
	p := themes[currentTheme]
	out := make([][]string, len(lines))
	inComment := false // css /* … */ or html <!-- … -->
	inTag := false     // html: inside < … > across lines
	braces := 0        // css: inside { }
	sec := lang
	if lang == "website" {
		sec = ""
	}
	for i, l := range lines {
		rs := []rune(l)
		c := make([]string, len(rs))
		out[i] = c
		if lang == "website" {
			if word, _, ok := siteLine(l); ok {
				for j := range c {
					c[j] = cAccent
				}
				switch word {
				case "style":
					sec, braces = "css", 0
				case "markup":
					sec = "html"
				default:
					sec = ""
				}
				inComment, inTag = false, false
				continue
			}
			if sec == "" {
				for j := range c {
					c[j] = cStatusText
				}
				continue
			}
		}
		switch sec {
		case "css":
			inValue := false
			for j := 0; j < len(rs); j++ {
				if inComment {
					c[j] = p.Comment
					if rs[j] == '/' && j > 0 && rs[j-1] == '*' {
						inComment = false
					}
					continue
				}
				if rs[j] == '/' && j+1 < len(rs) && rs[j+1] == '*' {
					inComment = true
					c[j] = p.Comment
					continue
				}
				switch r := rs[j]; {
				case r == '{':
					braces++
					inValue = false
					c[j] = p.Operator
				case r == '}':
					braces = max(0, braces-1)
					inValue = false
					c[j] = p.Operator
				case r == ':' && braces > 0 && !inValue:
					inValue = true
					c[j] = p.Operator
				case r == ';':
					inValue = false
					c[j] = p.Operator
				case r == '"' || r == '\'':
					c[j] = p.String
					for j+1 < len(rs) {
						j++
						c[j] = p.String
						if rs[j] == r {
							break
						}
					}
				case braces == 0:
					if r == '@' || j > 0 && c[j-1] == p.Keyword && wordRune(r) {
						c[j] = p.Keyword
					} else {
						c[j] = p.Function
					}
				case inValue:
					if unicode.IsDigit(r) || r == '#' || r == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1]) {
						c[j] = p.Number
					} else if j > 0 && c[j-1] == p.Number && (unicode.IsLetter(r) || r == '%' || unicode.IsDigit(r)) {
						c[j] = p.Number
					} else {
						c[j] = p.String
					}
				default:
					c[j] = p.Variable
				}
			}
		default: // html
			inAttr := false
			for j := 0; j < len(rs); j++ {
				if inComment {
					c[j] = p.Comment
					if rs[j] == '>' && j >= 2 && rs[j-1] == '-' && rs[j-2] == '-' {
						inComment = false
					}
					continue
				}
				if !inTag {
					if rs[j] == '<' {
						if strings.HasPrefix(string(rs[j:]), "<!--") {
							inComment = true
							c[j] = p.Comment
							continue
						}
						inTag, inAttr = true, false
						c[j] = p.Operator
						for j+1 < len(rs) && (rs[j+1] == '/' || wordRune(rs[j+1]) || rs[j+1] == '!') {
							j++
							c[j] = p.Keyword
						}
						continue
					}
					if rs[j] == '&' {
						c[j] = p.Escape
						for j+1 < len(rs) && rs[j] != ';' && rs[j+1] != ' ' {
							j++
							c[j] = p.Escape
						}
						continue
					}
					c[j] = cStatusText
					continue
				}
				switch r := rs[j]; {
				case r == '>':
					inTag = false
					c[j] = p.Operator
				case r == '/':
					c[j] = p.Operator
				case r == '=':
					inAttr = true
					c[j] = p.Operator
				case r == '"' || r == '\'':
					c[j] = p.String
					for j+1 < len(rs) {
						j++
						c[j] = p.String
						if rs[j] == r {
							break
						}
					}
					inAttr = false
				case inAttr && r != ' ':
					c[j] = p.String
				default:
					inAttr = false
					c[j] = p.Function
				}
			}
		}
	}
	return out
}

// paintCode draws one line w cells wide from cell left, its letters in
// their colours on bg; cur is the cursor's letter (-1: none).
func paintCode(rs []rune, colours []string, left, w int, bg string, cur int) string {
	var b strings.Builder
	at, used := 0, 0
	last := ""
	for i := 0; i <= len(rs) && used < w; i++ {
		if i == len(rs) {
			if cur == len(rs) && at >= left {
				b.WriteString(sgr(cBG, cAccent, false, false, false) + " ")
				used++
			}
			break
		}
		r := rs[i]
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			rw = 1
			r = '·'
		}
		if at < left {
			at += rw
			continue
		}
		if used+rw > w {
			break
		}
		fg := cStatusText
		if i < len(colours) && colours[i] != "" {
			fg = colours[i]
		}
		key := fg
		if i == cur {
			b.WriteString(sgr(cBG, cAccent, false, false, false))
			last = ""
		} else if key != last {
			b.WriteString(sgr(fg, bg, false, false, false))
			last = key
		}
		b.WriteRune(r)
		if i == cur {
			last = ""
		}
		at += rw
		used += rw
	}
	b.WriteString(sgr(cText, bg, false, false, false) + strings.Repeat(" ", max(0, w-used)) + ansiReset)
	return b.String()
}

// ---- the box ------------------------------------------------------------------------------------

// webEditBox is the editor drawn as a box over the screen.
func (m *Model) webEditBox() string {
	e := m.web.edit
	bw := max(40, m.width-6)
	bh := max(8, m.height-4)
	bg := cBarBG
	inner := bw - 2
	gut := len(itoa(len(e.lines))) + 3
	tw := inner - gut
	th := bh - 5 // border 2, title, rule, help line
	e.textH, e.textW = th, tw
	// keep the cursor in view
	if e.row < e.top {
		e.top = e.row
	}
	if e.row >= e.top+th {
		e.top = e.row - th + 1
	}
	e.top = max(0, min(e.top, max(0, len(e.lines)-1)))
	cx := runewidth.StringWidth(string(e.lines[e.row][:e.col]))
	if cx < e.left {
		e.left = max(0, cx-8)
	}
	if cx >= e.left+tw-1 {
		e.left = cx - tw + 8
	}
	e.x0, e.y0 = max(0, (m.width-bw)/2), max(1, (m.height-bh)/2)
	e.textX, e.textY = e.x0+1+gut, e.y0+3
	border := sgr(cEmber, bg, false, false, false)
	ls := make([]string, len(e.lines))
	for i, l := range e.lines {
		ls[i] = string(l)
	}
	colours := webColours(ls, e.lang)
	var out []string
	out = append(out, border+"╭"+strings.Repeat("─", inner)+"╮"+ansiReset)
	title := glowText(e.title, bg)
	if e.changed {
		title += sgr(cWarning, bg, false, true, false) + "  · changed"
	}
	out = append(out, border+"│"+webCentre(title, inner, bg)+border+"│"+ansiReset)
	out = append(out, border+"├"+sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", inner)+border+"┤"+ansiReset)
	for i := 0; i < th; i++ {
		r := e.top + i
		row := ""
		if r < len(e.lines) {
			numFG := cLineNumber
			lbg := bg
			if r == e.row {
				numFG, lbg = cCurrentNum, cCurrentLine
			}
			num := sgr(numFG, lbg, false, false, false) + strings.Repeat(" ", gut-1-len(itoa(r+1))) + itoa(r+1) + " "
			cur := -1
			if r == e.row {
				cur = e.col
			}
			row = num + paintCode(e.lines[r], colours[r], e.left, tw, lbg, cur)
		} else {
			row = sgr(cGutterLine, bg, false, false, false) + strings.Repeat(" ", gut-2) + "~ " + webBlank(tw, bg)
		}
		out = append(out, border+"│"+row+border+"│"+ansiReset)
	}
	help := sgr(cDim, bg, false, false, false) + " Ln " + itoa(e.row+1) + ", Col " + itoa(e.col+1) + "  ·  " +
		sgr(cAccent, bg, false, false, false) + "Esc" + sgr(cDim, bg, false, false, false) + " save & close  ·  " +
		sgr(cAccent, bg, false, false, false) + "Ctrl+S" + sgr(cDim, bg, false, false, false) + " save  ·  " +
		sgr(cAccent, bg, false, false, false) + "Ctrl+Z / Ctrl+Y" + sgr(cDim, bg, false, false, false) + " undo / redo  ·  " +
		sgr(cAccent, bg, false, false, false) + "Ctrl+K / Ctrl+D" + sgr(cDim, bg, false, false, false) + " cut / copy line"
	out = append(out, border+"│"+mgPad(mgFit2(help, inner), inner, bg)+border+"│"+ansiReset)
	out = append(out, border+"╰"+strings.Repeat("─", inner)+"╯"+ansiReset)
	return strings.Join(out, "\n")
}
