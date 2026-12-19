package main

// ---- Web mode's editor: markup, CSS or a whole .website file, over the page --------------------
//
// E, S and A in Web mode open a box over the page with the text to edit:
// the page's markup written out as indented HTML, its CSS (the site's and
// the page's own, one text, a line between them), or the whole .website
// file. It is sy's own text editor (the owner asked, 19 Dec 2026: "emmet
// with tab complete and proper textual editing"): every Text mode key works
// in it (Shift highlights, Ctrl + C / X / V, Ctrl + Z / Y, Alt + arrows,
// Ctrl + F find …), and Emmet too: Tab expands an abbreviation (ul>li*3,
// m10 in CSS), Ctrl + E wraps, tags close and rename themselves.
//
// Its lines are centred in the box, as sy centres prose (the owner asked,
// 19 Dec 2026); Alt + J puts them on the left and back. Ctrl + T puts in a
// common part of a web page: a button that goes to a page, a header, a
// table, a navigation bar, a card … (web_parts.go). Esc saves and closes
// it; the page under it shows the change straight away.
//
// While it is open its text is the buffer sy edits (m.buf); the file on
// screen comes back when it closes. Keys that would open, close or switch
// files are kept out meanwhile.

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

type webEditor struct {
	title, lang string // lang: "html", "css" or "website"
	buf         *Buffer
	start       int // the buffer's version when it opened: changed since?
	save        func(m *Model, text string) string

	prev struct { // what sy was editing, put back on closing
		buf               *Buffer
		top, topSub, left int
		wrap              bool
		savePaused        bool
	}

	top, left int // what shows in the box
	coloursV  int
	colours   [][]string

	x0, y0, textX, textY, textH, textW, gut int // where it was drawn, for the mouse
}

// webEditFiles: where each kind of text is kept while it is edited (sy's
// own folder: its autosave may write it there; the .website file is only
// written on Esc or Ctrl + S).
var webEditFiles = map[string]string{"html": "page.html", "css": "style.css", "website": "site.website"}

// webEditOpen opens the editor over the page with text.
func (m *Model) webEditOpen(title, lang, text string, save func(m *Model, text string) string) {
	if m.web.edit != nil {
		m.webEditClose(true)
	}
	dir := filepath.Join(dataDirOf(), "web-edit")
	_ = os.MkdirAll(dir, 0o755)
	b := NewBuffer()
	b.Path = filepath.Join(dir, webEditFiles[lang])
	b.Indent = "  "
	b.Insert(text, "")
	b.Cursor, b.Anchor = Pos{}, nil
	b.undo, b.redo = nil, nil
	on := true
	b.Centre = &on // its lines centred (Alt + J: on the left)
	e := &webEditor{title: title, lang: lang, buf: b, save: save}
	e.prev.buf, e.prev.top, e.prev.topSub, e.prev.left, e.prev.wrap, e.prev.savePaused = m.buf, m.top, m.topSub, m.left, m.wrap, m.savePaused
	m.saveNow()
	m.buf = b
	m.top, m.topSub, m.left, m.wrap = 0, 0, 0, false
	m.sugg = nil
	m.resetHighlighter()
	e.start = b.Version()
	m.web.edit = e
}

// webEditClose closes the editor and puts back the file sy was editing; keep: save what was written.
func (m *Model) webEditClose(keep bool) {
	w := m.web
	e := w.edit
	if e == nil {
		return
	}
	w.edit = nil
	text := e.buf.Text()
	changed := e.buf.Version() != e.start
	m.buf = e.prev.buf
	m.top, m.topSub, m.left, m.wrap, m.savePaused = e.prev.top, e.prev.topSub, e.prev.left, e.prev.wrap, e.prev.savePaused
	m.sugg = nil
	m.resetHighlighter()
	m.storeTab() // the tab on screen holds its own file again
	if keep && changed {
		e.save(m, text)
		m.webSave("Kept.")
	}
}

func (m *Model) webEditMarkup() {
	d := m.web.doc
	p := m.webPage()
	if p == nil {
		return
	}
	name := p.Name
	m.webEditOpen("✎  Markup  ·  "+p.Title, "html", p.HTML, func(m *Model, text string) string {
		if pg := d.site.page(name); pg != nil {
			pg.HTML = trimBlankLines(text)
		}
		return ""
	})
	m.say("The page's markup. Tab expands Emmet (ul>li*3) · Ctrl+T puts in a button, header, table … · Esc saves and closes.")
}

func (m *Model) webEditCSS() {
	d := m.web.doc
	p := m.webPage()
	if p == nil {
		return
	}
	name := p.Name
	m.webEditOpen("✎  CSS  ·  every page, then “"+p.Title+"” alone", "css", strings.TrimRight(webCSSOf(d.site, p), "\n"), func(m *Model, text string) string {
		siteCSS, pageCSS := splitWebCSS(text)
		d.site.CSS = siteCSS
		if pg := d.site.page(name); pg != nil {
			pg.CSS = pageCSS
		}
		return ""
	})
	m.say("The CSS: above the “only this page” line every page's, under it this page's own. Tab expands Emmet (m10) · Ctrl+T common rules · Esc saves and closes.")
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
	m.webEditOpen("✎  The whole website  ·  "+shortPath(d.path), "website", strings.TrimRight(d.site.text(), "\n"), func(m *Model, text string) string {
		page := d.page
		d.site = parseSite(text)
		if d.site.page(page) == nil {
			d.page = d.site.Home
		}
		return ""
	})
	m.say("All of " + shortPath(d.path) + ": every page, its markup and CSS. ✦ lines start each part. Esc saves and closes.")
}

// webEditSave keeps what is written without closing.
func (m *Model) webEditSave() {
	e := m.web.edit
	if e.buf.Version() == e.start {
		m.say("Nothing new to save.")
		return
	}
	e.save(m, e.buf.Text())
	e.start = e.buf.Version()
	m.webSave("Saved.")
}

// webEditBlocked are Text mode's keys that open, close or switch files and
// tabs: not while a page is being edited.
var webEditBlocked = map[string]bool{
	"alt+shift+s": true, "alt+S": true, "alt+o": true, "ø": true, "ctrl+l": true, "ctrl+o": true, "ctrl+b": true,
	"ctrl+w": true, "alt+c": true, "alt+n": true, "alt+tab": true, "ctrl+pgup": true, "ctrl+pgdown": true,
	"ctrl+n": true, "alt+f": true, "alt+a": true, "alt+z": true,
}

// ---- keys ------------------------------------------------------------------------------------------

func (m *Model) webEditKey(k tea.Key) tea.Cmd {
	name := m.altGrName(k)
	switch {
	case name == "esc" && m.buf.Anchor != nil:
		m.buf.ClearSelect() // the first Esc lets go of the highlight; the next closes
		return nil
	case name == "esc":
		m.webEditClose(true)
		return nil
	case name == "ctrl+s" || name == "ß":
		m.webEditSave()
		return nil
	case name == "ctrl+t":
		m.webPartsMenu() // web_parts.go
		return nil
	case webEditBlocked[name]:
		m.say("Not in the page editor: Esc saves and closes it first.")
		return nil
	}
	cmd := m.editKey(k) // Text mode's keys, Emmet's Tab and Ctrl + E (web.go)
	m.sugg = nil        // its word suggestions are not drawn here, so they must not take Tab or Enter
	return cmd
}

// webEditPaste: pasted words go in as Text mode puts them in.
func (m *Model) webEditPaste(s string) tea.Cmd {
	cmd := m.pasteText(s)
	m.sugg = nil
	return cmd
}

func (m *Model) webEditClick(ms tea.Mouse) {
	e := m.web.edit
	b := m.buf
	if ms.Button != tea.MouseLeft || ms.Y < e.textY || ms.Y >= e.textY+e.textH || ms.X < e.textX || ms.X >= e.textX+e.textW {
		return
	}
	r := min(e.top+ms.Y-e.textY, len(b.Lines)-1)
	off, left := e.lineOffset(m, r)
	x := ms.X - e.textX - off + left
	b.ClearSelect()
	b.Cursor = b.Clamp(Pos{r, xToCol(b.Lines[r], max(0, x))})
	b.WantCol = -1
}

func (m *Model) webEditWheel(n int) {
	e := m.web.edit
	e.top = max(0, min(e.top+n, len(m.buf.Lines)-1))
}

// ---- drawing ------------------------------------------------------------------------------------

// lineOffset: how far line r sits from the text's left edge (centred), and
// how far the text is scrolled sideways (a line too long to centre).
func (e *webEditor) lineOffset(m *Model, r int) (off, left int) {
	b := m.buf
	if r < 0 || r >= len(b.Lines) {
		return 0, 0
	}
	l := b.Lines[r]
	w := colToX(l, len(l))
	if m.centred() && w < e.textW-1 {
		return (e.textW - 1 - w) / 2, 0
	}
	if r == b.Cursor.Row {
		return 0, e.left
	}
	return 0, min(e.left, max(0, w-e.textW+1))
}

// paintCode draws one line w cells wide from cell left, its letters in
// their colours on bg; cur is the cursor's letter (-1: none), letters from
// selA up to selB are highlighted.
func paintCode(rs []rune, colours []string, left, w int, bg string, cur, selA, selB int) string {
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
		if r == '\t' {
			r, rw = ' ', 1
		}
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
		switch {
		case i == cur:
			b.WriteString(sgr(cBG, cAccent, false, false, false))
			last = ""
		case i >= selA && i < selB:
			if last != "sel" {
				b.WriteString(sgr(cSelectedText, cSelection, false, false, false))
				last = "sel"
			}
		case key != last:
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

// webEditBox is the editor drawn as a box over the screen.
func (m *Model) webEditBox() string {
	e := m.web.edit
	b := m.buf
	bw := max(40, m.width-6)
	bh := max(8, m.height-4)
	bg := cBarBG
	inner := bw - 2
	gut := len(itoa(len(b.Lines))) + 3
	tw := inner - 2*gut // the numbers on the left, as much room on the right: the text sits in the middle
	th := bh - 5        // border 2, title, rule, help line
	e.textH, e.textW, e.gut = th, tw, gut
	// keep the cursor in view
	cur := b.Cursor
	if cur.Row < e.top {
		e.top = cur.Row
	}
	if cur.Row >= e.top+th {
		e.top = cur.Row - th + 1
	}
	e.top = max(0, min(e.top, max(0, len(b.Lines)-1)))
	cx := colToX(b.Lines[cur.Row], cur.Col)
	if off, _ := e.lineOffset(m, cur.Row); off == 0 {
		if cx < e.left {
			e.left = max(0, cx-8)
		}
		if cx >= e.left+tw-1 {
			e.left = cx - tw + 8
		}
	} else {
		e.left = 0
	}
	e.x0, e.y0 = max(0, (m.width-bw)/2), max(1, (m.height-bh)/2)
	e.textX, e.textY = e.x0+1+gut, e.y0+3
	if e.colours == nil || e.coloursV != b.Version() {
		ls := make([]string, len(b.Lines))
		for i, l := range b.Lines {
			ls[i] = string(l)
		}
		e.colours, e.coloursV = webColours(ls, e.lang), b.Version()
	}
	sa, se, hasSel := b.Selection()
	border := sgr(cEmber, bg, false, false, false)
	var out []string
	out = append(out, border+"╭"+strings.Repeat("─", inner)+"╮"+ansiReset)
	title := glowText(e.title, bg)
	if b.Version() != e.start {
		title += sgr(cWarning, bg, false, true, false) + "  · changed"
	}
	out = append(out, border+"│"+webCentre(title, inner, bg)+border+"│"+ansiReset)
	out = append(out, border+"├"+sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", inner)+border+"┤"+ansiReset)
	for i := 0; i < th; i++ {
		r := e.top + i
		row := ""
		if r < len(b.Lines) {
			numFG, lbg := cLineNumber, bg
			if r == cur.Row {
				numFG, lbg = cCurrentNum, cCurrentLine
			}
			num := sgr(numFG, lbg, false, false, false) + strings.Repeat(" ", gut-1-len(itoa(r+1))) + itoa(r+1) + " "
			cc := -1
			if r == cur.Row {
				cc = cur.Col
			}
			selA, selB := -1, -1
			if hasSel && r >= sa.Row && r <= se.Row {
				selA, selB = 0, len(b.Lines[r])+1
				if r == sa.Row {
					selA = sa.Col
				}
				if r == se.Row {
					selB = se.Col
				}
			}
			off, left := e.lineOffset(m, r)
			col := []string(nil)
			if r < len(e.colours) {
				col = e.colours[r]
			}
			row = num + webBlank(off, lbg) + paintCode(b.Lines[r], col, left, tw-off, lbg, cc, selA, selB) + webBlank(gut, lbg)
		} else {
			row = sgr(cGutterLine, bg, false, false, false) + strings.Repeat(" ", gut-2) + "~ " + webBlank(tw+gut, bg)
		}
		out = append(out, border+"│"+row+border+"│"+ansiReset)
	}
	key := func(k, words string) string {
		return sgr(cAccent, bg, false, false, false) + k + sgr(cDim, bg, false, false, false) + " " + words
	}
	dot := sgr(cGutterLine, bg, false, false, false) + "  ·  "
	help := sgr(cDim, bg, false, false, false) + "Ln " + itoa(cur.Row+1) + ", Col " + itoa(cur.Col+1)
	for _, kw := range [][2]string{{"Esc", "save & close"}, {"Tab", "Emmet"}, {"Ctrl+T", "add a part"}, {"Ctrl+S", "save"}, {"Ctrl+Z / Y", "undo / redo"}, {"Alt+J", "centre / left"}} {
		if next := help + dot + key(kw[0], kw[1]); ansi.StringWidth(next) <= inner-2 {
			help = next // only the keys that fit
		}
	}
	out = append(out, border+"│"+webCentre(help, inner, bg)+border+"│"+ansiReset)
	out = append(out, border+"╰"+strings.Repeat("─", inner)+"╯"+ansiReset)
	return strings.Join(out, "\n")
}
