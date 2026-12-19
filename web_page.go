package main

// ---- Web mode: editing a page on the page, with no markup or CSS to type --------------------------
//
// The owner asked, 19 Dec 2026: "make editing websites in web mode more
// editable in a textual graphical sense rather than having to write out
// markup and css by hand". W on a website's page turns on page editing:
//
//	↑ ↓  Tab        choose a block: a heading, a paragraph, a list item, a picture, a button …
//	Enter, or type  change its words, right there on the page (**bold** *slanted* `code` [words](page))
//	Alt + S         its look: colours, size, weight, lining up, font, space, corners, border,
//	                width, shadow; for this block, every block like it on the page, or on every page
//	Alt + G         the whole site's look: page colour, words colour, font, size, width
//	Ctrl + T        add a block under it (a heading, a paragraph, a button to a page, a card …)
//	Alt + ↑ ↓       move it up or down
//	Alt + K         change its kind: big heading, heading, small heading, paragraph, quote
//	Delete          take it out (press twice)
//	Alt + E         its markup, in the editor (for what has more than words: tables, forms …)
//	Alt + L         the page its link or button goes to (link mode)
//	Ctrl + Z / Y    undo / redo · Esc done
//
// The mouse: a click chooses a block, a click on the chosen one changes its
// words; in the look panel a click chooses a line, and on its value changes it.
// Drag and drop (the owner asked, 19 Dec 2026; web_drag.go): drag a block up
// or down the page to move it, or drag a part from the tray beside the page
// (a heading, words, a button, a picture, a card …) onto the page to add it
// there. A glowing line shows where it lands; a click on a part in the tray
// puts it under the chosen block.
//
// Every change is written into the markup or the CSS (web_src.go,
// web_css.go), saved, and the web pages written again. The text view shows
// the colours, weight, slant and lining up chosen; sizes, fonts, space and
// borders show in the real web browser (Alt + O).

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

type webPageEdit struct {
	sel        int // the chosen block (a unit of the layout)
	page       string
	field      *webField
	look       *webLook
	undo, redo []webSnap
	delAsk     bool

	press *webPress // the mouse held down on a block or a part (web_drag.go)
	trayW int       // the parts tray's width, as drawn (0: none)
	trayY int       // where its first part was drawn

	rowLine        []int // what each row drawn is: a layout line, or -2-k: the field's row k
	fieldX, fieldW int   // where the field's words were drawn
	fieldRows      [][2]int
}

type webSnap struct{ text, page string }

type webField struct {
	ref    elRef
	what   string // "words", "code", "picture" or "address"
	text   []rune
	pos    int
	anchor int // where a highlight starts (-1: none)
}

func (m *Model) webPageOn() {
	w := m.web
	if w.pe == nil {
		w.pe = &webPageEdit{page: w.doc.page}
	}
	L := m.webLayout()
	if L == nil || len(L.units) == 0 {
		m.say("Page editing. This page is empty: Ctrl+T adds a heading, words, a button … · Esc done.")
		return
	}
	w.pe.sel = max(0, min(w.pe.sel, len(L.units)-1))
	m.webSeeUnit()
	m.say("Page editing: ↑↓ choose a block · Enter or type changes its words · drag blocks, or parts from the tray · Alt+S its look · Esc done.")
}

// ---- what is chosen ---------------------------------------------------------------------------

func (m *Model) webUnit() (elRef, bool) {
	pe := m.web.pe
	L := m.webLayout()
	if pe == nil || L == nil || len(L.units) == 0 {
		return elRef{}, false
	}
	pe.sel = max(0, min(pe.sel, len(L.units)-1))
	return L.units[pe.sel], true
}

// webChosen is the chosen block in the markup, with the markup.
func (m *Model) webChosen() (*sitePage, *srcEl, []*srcEl) {
	p := m.webPage()
	ref, ok := m.webUnit()
	if p == nil || !ok {
		return p, nil, nil
	}
	_, all := srcTree(p.HTML)
	return p, findSrc(all, ref), all
}

var tagWords = map[string]string{
	"h1": "big heading", "h2": "heading", "h3": "small heading", "h4": "small heading", "h5": "small heading", "h6": "small heading",
	"p": "paragraph", "li": "list item", "img": "picture", "blockquote": "quote", "pre": "code block", "hr": "divider",
	"table": "table", "a": "button", "button": "button", "figure": "picture", "figcaption": "caption", "iframe": "video",
	"video": "video", "audio": "sound", "nav": "navigation", "header": "header", "footer": "footer", "section": "section",
	"div": "box", "article": "card", "summary": "fold-out's line", "details": "fold-out", "form": "form", "main": "main part",
	"aside": "side note", "dt": "term", "dd": "meaning", "address": "address",
}

func tagWord(tag string) string {
	if w, ok := tagWords[tag]; ok {
		return w
	}
	return "block"
}

// webUnitWords is the chosen block's first words, as the page shows them.
func (m *Model) webUnitWords(u int) string {
	L := m.webLayout()
	if L == nil || u < 0 || u >= len(L.units) {
		return ""
	}
	r := L.unitRows[u]
	var parts []string
	for i := r[0]; i <= r[1] && i < len(L.lines); i++ {
		parts = append(parts, runsText(L.lines[i].runs))
	}
	t := squash(strings.ReplaceAll(strings.Join(parts, " "), "\u00a0", " "))
	return runewidth.Truncate(t, 40, "…")
}

func (m *Model) webSayUnit() {
	ref, ok := m.webUnit()
	if !ok {
		return
	}
	words := m.webUnitWords(m.web.pe.sel)
	if words != "" {
		words = ": “" + words + "”"
	}
	m.say("◆ " + tagWord(ref.tag) + words)
}

// webSeeUnit scrolls so the chosen block shows.
func (m *Model) webSeeUnit() {
	d := m.web.doc
	L := m.webLayout()
	if L == nil || len(L.units) == 0 {
		return
	}
	pe := m.web.pe
	r := L.unitRows[max(0, min(pe.sel, len(L.units)-1))]
	h := m.webBodyH()
	extra := 0
	if pe.field != nil {
		extra = len(pe.fieldRows) + 2
	}
	last := r[1] + extra
	if r[0] < d.scroll+1 {
		d.scroll = max(0, r[0]-2)
	} else if last >= d.scroll+h-1 {
		d.scroll = max(0, min(last-h+3, r[0]-1))
	}
}

// ---- changing the site, with undo ------------------------------------------------------------

func (m *Model) webSnapshot() {
	d := m.web.doc
	pe := m.web.pe
	pe.undo = append(pe.undo, webSnap{d.site.text(), d.page})
	if len(pe.undo) > 300 {
		pe.undo = pe.undo[1:]
	}
	pe.redo = nil
}

// webChanged saves after a change and chooses the element that starts at
// at in the page's markup (-1: the same number of block as before).
func (m *Model) webChanged(at int, said string) {
	m.webSave("")
	if at >= 0 {
		m.webChooseAt(at)
	}
	m.webSeeUnit()
	if said != "" {
		m.say(said + " Ctrl+Z takes it back.")
	}
}

func (m *Model) webChooseAt(at int) {
	p := m.webPage()
	L := m.webLayout()
	if p == nil || L == nil {
		return
	}
	_, all := srcTree(p.HTML)
	best, bestStart := -1, 1<<30
	for u, ref := range L.units {
		if e := findSrc(all, ref); e != nil && e.start >= at && e.start < bestStart {
			best, bestStart = u, e.start
		}
	}
	if best >= 0 {
		m.web.pe.sel = best
	}
}

func (m *Model) webUndo(redo bool) {
	d := m.web.doc
	pe := m.web.pe
	from, to := &pe.undo, &pe.redo
	if redo {
		from, to = &pe.redo, &pe.undo
	}
	if len(*from) == 0 {
		m.say(map[bool]string{false: "Nothing to undo.", true: "Nothing to redo."}[redo])
		return
	}
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, webSnap{d.site.text(), d.page})
	d.site = parseSite(s.text)
	d.page = s.page
	if d.site.page(d.page) == nil {
		d.page = d.site.Home
	}
	m.webSave("")
	m.webSeeUnit()
	m.say(map[bool]string{false: "Undone.", true: "Done again."}[redo])
}

// ---- keys -------------------------------------------------------------------------------------

// webPageKey: the keys while editing on the page; ok false lets Web mode have it.
func (m *Model) webPageKey(name string, k tea.Key) (tea.Cmd, bool) {
	w := m.web
	pe := w.pe
	d := w.doc
	if pe.page != d.page { // another page: start at its top
		pe.page, pe.sel, pe.field, pe.delAsk = d.page, 0, nil, false
	}
	if pe.field != nil {
		return m.webFieldKey(name, k), true
	}
	if pe.look != nil {
		return m.webLookKey(name), true
	}
	if pe.delAsk && name != "delete" {
		pe.delAsk = false
		m.say("It stays.")
	}
	L := m.webLayout()
	n := 0
	if L != nil {
		n = len(L.units)
	}
	step := func(by int) {
		if n == 0 {
			m.say("This page is empty: Ctrl+T adds a block.")
			return
		}
		pe.sel = max(0, min(pe.sel+by, n-1))
		m.webSeeUnit()
		m.webSayUnit()
	}
	switch name {
	case "up", "shift+tab":
		step(-1)
	case "down", "tab":
		step(1)
	case "home":
		step(-n)
	case "end":
		step(n)
	case "pgup", "pgdown":
		return nil, false // scrolls
	case "esc":
		w.pe = nil
		m.say("Page editing off. W turns it on again.")
	case "enter":
		m.webFieldOpen("", false)
	case "alt+s":
		m.webLookOpen(false)
	case "alt+g":
		m.webLookOpen(true)
	case "ctrl+t":
		m.webAddMenu()
	case "alt+up", "alt+down":
		m.webMoveBlock(map[bool]int{true: -1, false: 1}[name == "alt+up"])
	case "alt+k":
		m.webKindMenu()
	case "delete":
		m.webDeleteBlock()
	case "alt+e":
		m.webBlockMarkup()
	case "alt+l":
		m.webBlockLink()
	case "ctrl+z":
		m.webUndo(false)
	case "ctrl+y", "ctrl+shift+z":
		m.webUndo(true)
	default:
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
			m.webFieldOpen(t, false)
			return nil, true
		}
		return nil, false
	}
	return nil, true
}

// ---- the words of a block, changed on the page -------------------------------------------------

// webFieldOpen opens the chosen block's words to change; typed is put at
// their end; all highlights them (so typing writes over them).
func (m *Model) webFieldOpen(typed string, all bool) {
	pe := m.web.pe
	p, e, _ := m.webChosen()
	if p == nil || e == nil {
		if typed != "" || all {
			m.say("Choose a block first (↑↓), or Ctrl+T adds one.")
		}
		return
	}
	f := &webField{ref: e.ref, anchor: -1}
	switch e.ref.tag {
	case "hr":
		m.say("A divider has no words. Delete takes it out · Ctrl+T adds a block under it.")
		return
	case "img":
		f.what, f.text = "picture", []rune(e.attr("src"))
	case "iframe", "video", "audio", "embed":
		f.what, f.text = "address", []rune(e.attr("src"))
	default:
		words, ok := wordsOf(p.HTML, e)
		if !ok {
			m.webBlockMarkup()
			m.say("This " + tagWord(e.ref.tag) + " holds more than words (pictures, boxes, a table …), so its markup opened. Esc saves and closes.")
			return
		}
		f.what, f.text = "words", []rune(words)
		if e.ref.tag == "pre" {
			f.what = "code"
		}
	}
	f.pos = len(f.text)
	if all {
		f.anchor, f.pos = 0, len(f.text)
	}
	pe.field = f
	if typed != "" {
		m.webFieldPut(typed)
	}
	m.webSeeUnit()
	switch f.what {
	case "picture":
		m.say("The picture's file or address (a file beside the website, or https://…). Enter keeps it · Esc as it was.")
	case "address":
		m.say("The video's address. Enter keeps it · Esc as it was.")
	default:
		m.say("Type its words. **bold** *slanted* `code` · Ctrl+B Ctrl+I Ctrl+K link to a page · Alt+Enter new line · Enter keeps · Esc as it was.")
	}
}

func (f *webField) selection() (int, int, bool) {
	if f.anchor < 0 || f.anchor == f.pos {
		return 0, 0, false
	}
	return min(f.anchor, f.pos), max(f.anchor, f.pos), true
}

func (m *Model) webFieldPut(t string) {
	f := m.web.pe.field
	if f == nil {
		return
	}
	if f.what != "words" && f.what != "code" {
		t = strings.ReplaceAll(t, "\n", "")
	}
	if a, b, ok := f.selection(); ok {
		f.text = append(f.text[:a:a], f.text[b:]...)
		f.pos = a
	}
	f.anchor = -1
	rs := []rune(t)
	f.text = append(f.text[:f.pos:f.pos], append(rs, f.text[f.pos:]...)...)
	f.pos += len(rs)
}

// webFieldWrap puts marks round the highlighted words (or none, the cursor between them).
func (m *Model) webFieldWrap(open, shut string) {
	f := m.web.pe.field
	a, b, ok := f.selection()
	if !ok {
		a, b = f.pos, f.pos
	}
	inner := string(f.text[a:b])
	if strings.HasPrefix(inner, open) && strings.HasSuffix(inner, shut) && len(inner) >= len(open)+len(shut) { // on again: off
		inner = inner[len(open) : len(inner)-len(shut)]
		open, shut = "", ""
	}
	t := open + inner + shut
	f.text = append(f.text[:a:a], append([]rune(t), f.text[b:]...)...)
	if ok {
		f.anchor, f.pos = a, a+len([]rune(t))
	} else {
		f.anchor, f.pos = -1, a+len([]rune(open))
	}
}

func (m *Model) webFieldKey(name string, k tea.Key) tea.Cmd {
	pe := m.web.pe
	f := pe.field
	shift := strings.Contains(name, "shift+")
	move := func(to int) {
		if shift {
			if f.anchor < 0 {
				f.anchor = f.pos
			}
		} else {
			f.anchor = -1
		}
		f.pos = max(0, min(to, len(f.text)))
	}
	row := func() (int, int) { // the row the cursor is on, and its column
		for i, r := range pe.fieldRows {
			if f.pos >= r[0] && (f.pos < r[1] || i == len(pe.fieldRows)-1 || f.pos == r[1] && pe.fieldRows[i+1][0] > r[1]) {
				return i, f.pos - r[0]
			}
		}
		return 0, f.pos
	}
	switch strings.TrimPrefix(name, "shift+") {
	case "esc":
		pe.field = nil
		m.say("As it was.")
		return nil
	case "enter":
		if !shift {
			m.webFieldKeep()
			return nil
		}
		m.webFieldPut("\n")
		return nil
	case "alt+enter":
		m.webFieldPut("\n")
		return nil
	case "left":
		if a, _, ok := f.selection(); ok && !shift {
			move(a)
			return nil
		}
		move(f.pos - 1)
	case "right":
		if _, b, ok := f.selection(); ok && !shift {
			move(b)
			return nil
		}
		move(f.pos + 1)
	case "ctrl+left", "alt+left":
		i := f.pos
		for i > 0 && f.text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.text[i-1] != ' ' && f.text[i-1] != '\n' {
			i--
		}
		move(i)
	case "ctrl+right", "alt+right":
		i := f.pos
		for i < len(f.text) && f.text[i] == ' ' {
			i++
		}
		for i < len(f.text) && f.text[i] != ' ' && f.text[i] != '\n' {
			i++
		}
		move(i)
	case "home":
		r, c := row()
		_ = r
		move(f.pos - c)
	case "end":
		r, _ := row()
		if r < len(pe.fieldRows) {
			move(pe.fieldRows[r][1])
		}
	case "ctrl+home":
		move(0)
	case "ctrl+end":
		move(len(f.text))
	case "up", "down":
		r, c := row()
		r += map[bool]int{true: -1, false: 1}[strings.HasSuffix(name, "up")]
		if r < 0 {
			move(0)
		} else if r >= len(pe.fieldRows) {
			move(len(f.text))
		} else {
			fr := pe.fieldRows[r]
			move(min(fr[0]+c, fr[1]))
		}
	case "backspace":
		if _, _, ok := f.selection(); ok {
			m.webFieldPut("")
			return nil
		}
		if f.pos > 0 {
			f.text = append(f.text[:f.pos-1:f.pos-1], f.text[f.pos:]...)
			f.pos--
		}
		f.anchor = -1
	case "delete":
		if _, _, ok := f.selection(); ok {
			m.webFieldPut("")
			return nil
		}
		if f.pos < len(f.text) {
			f.text = append(f.text[:f.pos:f.pos], f.text[f.pos+1:]...)
		}
		f.anchor = -1
	case "ctrl+backspace", "alt+backspace", "ctrl+w":
		i := f.pos
		for i > 0 && f.text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.text[i-1] != ' ' && f.text[i-1] != '\n' {
			i--
		}
		f.text = append(f.text[:i:i], f.text[f.pos:]...)
		f.pos, f.anchor = i, -1
	case "ctrl+a":
		f.anchor, f.pos = 0, len(f.text)
	case "ctrl+u":
		f.text, f.pos, f.anchor = nil, 0, -1
	case "ctrl+b":
		if f.what == "words" {
			m.webFieldWrap("**", "**")
		}
	case "ctrl+i":
		if f.what == "words" {
			m.webFieldWrap("*", "*")
		}
	case "ctrl+e", "ctrl+`":
		if f.what == "words" {
			m.webFieldWrap("`", "`")
		}
	case "ctrl+k":
		if f.what == "words" {
			m.webFieldLink()
		}
	case "ctrl+c", "ctrl+x":
		if a, b, ok := f.selection(); ok {
			cmd := writeClipboard(string(f.text[a:b]))
			if strings.HasSuffix(name, "x") {
				m.webFieldPut("")
			}
			return cmd
		}
	default:
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
			m.webFieldPut(t)
		}
	}
	return nil
}

// webFieldLink is Ctrl + K: the highlighted words (or the word at the
// cursor) become a link to a page of the site, chosen from a list.
func (m *Model) webFieldLink() {
	d := m.web.doc
	f := m.web.pe.field
	a, b, ok := f.selection()
	if !ok {
		a, b = f.pos, f.pos
		for a > 0 && f.text[a-1] != ' ' && f.text[a-1] != '\n' {
			a--
		}
		for b < len(f.text) && f.text[b] != ' ' && f.text[b] != '\n' {
			b++
		}
	}
	words := string(f.text[a:b])
	p := &picker{title: "🔗 Link “" + runewidth.Truncate(words, 30, "…") + "” to which page?", note: "On the page it is lit as a link; Enter on it in Web mode goes there.", keys: "Up / Down chooses.  Enter links it.  Esc: nothing."}
	for _, pg := range d.site.Pages {
		pg := pg
		p.items = append(p.items, pickItem{
			label: stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name),
			open: func(m *Model) tea.Cmd {
				ff := m.web.pe.field
				if ff == nil {
					return nil
				}
				w := words
				if w == "" {
					w = pg.Title
				}
				t := "[" + w + "](" + pg.Name + ")"
				ff.text = append(ff.text[:a:a], append([]rune(t), ff.text[b:]...)...)
				ff.pos, ff.anchor = a+len([]rune(t)), -1
				return nil
			},
		})
	}
	m.picker = p
}

// webFieldKeep writes the words into the markup.
func (m *Model) webFieldKeep() {
	pe := m.web.pe
	f := pe.field
	pe.field = nil
	p := m.webPage()
	if p == nil {
		return
	}
	_, all := srcTree(p.HTML)
	e := findSrc(all, f.ref)
	if e == nil {
		m.sayErr("Could not find that block in the markup any more.")
		return
	}
	text := string(f.text)
	var out string
	switch f.what {
	case "picture", "address":
		out = srcSetAttr(p.HTML, e, "src", strings.TrimSpace(text))
	case "code":
		target := e
		if len(e.kids) == 1 && e.kids[0].ref.tag == "code" {
			target = e.kids[0]
		}
		out = srcSetInner(p.HTML, target, htmlEscape(text))
	default:
		if strings.TrimSpace(text) == "" {
			m.say("No words: the block stays as it was. Delete takes it out.")
			return
		}
		out = srcSetInner(p.HTML, e, markupOfWords(strings.TrimSpace(text)))
	}
	if out == p.HTML {
		m.say("No change.")
		return
	}
	m.webSnapshot()
	start := e.start
	p.HTML = out
	m.webChanged(start, "Kept.")
}

// ---- adding, moving, taking out, changing the kind ---------------------------------------------

// partText is a part's markup, filled in for site s (pg: the page it goes to).
func partText(pt webPart, pg *sitePage, s *site) string {
	text := pt.text
	if pg != nil {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "{href}", pg.Name), "{title}", htmlEscape(pg.Title))
	}
	if strings.Contains(text, "{nav}") {
		var nav []string
		for i, q := range s.Pages {
			a := `<a href="` + q.Name + `">` + htmlEscape(q.Title) + `</a>`
			if i == 0 {
				a = `<a href="` + q.Name + `">¦` + htmlEscape(q.Title) + `</a>`
			}
			nav = append(nav, "  "+a)
		}
		text = "<nav>\n" + strings.Join(nav, "\n") + "\n</nav>"
	}
	return strings.ReplaceAll(text, "{home}", s.Home)
}

// webAddMenu is Ctrl + T: a block to add under the chosen one.
func (m *Model) webAddMenu() {
	d := m.web.doc
	_, e, _ := m.webChosen()
	parts := webMarkupParts
	where := "under the chosen block"
	if e == nil {
		where = "on the page"
	}
	if e != nil && e.ref.tag == "li" {
		parts = append([]webPart{{"Another list item", "one more item in this list, under this one", "<li>¦New item</li>", false}}, parts...)
	}
	p := &picker{title: "Add a block " + where, note: "It goes in " + where + ", and its words are ready to type.", keys: "Up / Down chooses.  Enter adds it.  Esc: nothing."}
	for _, pt := range parts {
		pt := pt
		p.items = append(p.items, pickItem{
			label: stHelpKey.Render("✦ ") + stHelpText.Render(pt.name) + stHelpNew.Render("  ·  "+pt.what),
			open: func(m *Model) tea.Cmd {
				if !pt.page {
					m.webAddPart(pt, nil)
					return nil
				}
				pp := &picker{title: pt.name + ": which page?", note: "Following it in Web mode switches to that page; on the web it opens it.", keys: "Up / Down chooses.  Enter adds it.  Esc: nothing."}
				for _, pg := range d.site.Pages {
					pg := pg
					pp.items = append(pp.items, pickItem{
						label: stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name),
						open:  func(m *Model) tea.Cmd { m.webAddPart(pt, pg); return nil },
					})
				}
				m.picker = pp
				return nil
			},
		})
	}
	m.picker = p
}

func (m *Model) webAddPart(pt webPart, pg *sitePage) { m.webInsertPart(pt, pg, nil, true) }

// webInsertPart puts part pt in beside block near (nil: the chosen one):
// under it (after) or above it; pg is the page a button goes to.
func (m *Model) webInsertPart(pt webPart, pg *sitePage, near *elRef, after bool) {
	d := m.web.doc
	p, e, all := m.webChosen()
	if p == nil {
		return
	}
	if near != nil {
		_, all = srcTree(p.HTML)
		e = findSrc(all, *near)
	}
	text := partText(pt, pg, d.site)
	typeHere := strings.Contains(text, "¦")
	text = strings.Replace(text, "¦", "", 1)
	beside := e
	if e != nil && pt.name != "Another list item" { // a part goes beside the list, table … the block is in
		beside = liftOut(e, "")
	}
	m.webSnapshot()
	var out string
	var at int
	if after || beside == nil {
		out, at = srcInsertAfter(p.HTML, beside, text)
	} else {
		out, at = srcInsertBefore(p.HTML, beside, text)
	}
	p.HTML = out
	m.webChanged(at, "Added: "+strings.ToLower(pt.name)+".")
	if typeHere {
		if _, ne, _ := m.webChosen(); ne != nil {
			if _, ok := wordsOf(p.HTML, ne); ok || ne.ref.tag == "img" || ne.ref.tag == "iframe" {
				m.webFieldOpen("", true)
				m.say("Added: " + strings.ToLower(pt.name) + ". Type its words (they are highlighted, so typing writes over them) · Enter keeps · Ctrl+Z takes it out.")
			}
		}
	}
}

// liftOut is the block e is in that something with tag can go beside: a
// list item goes beside list items, anything else beside the list.
func liftOut(e *srcEl, tag string) *srcEl {
	for insideOnly[e.ref.tag] && e.ref.tag != tag && e.parent != nil && e.parent.parent != nil {
		e = e.parent
	}
	return e
}

// insideOnly: tags that belong inside another (a list, a table, a fold-out, a picture)
var insideOnly = map[string]bool{"li": true, "tr": true, "td": true, "th": true, "thead": true, "tbody": true, "summary": true, "figcaption": true, "dt": true, "dd": true, "option": true, "ul": false}

func (m *Model) webMoveBlock(step int) {
	p, e, _ := m.webChosen()
	if e == nil {
		return
	}
	out, at, ok := srcMove(p.HTML, e, step)
	if !ok {
		m.say("The " + tagWord(e.ref.tag) + " is already at the " + map[bool]string{true: "top", false: "bottom"}[step < 0] + " of its part.")
		return
	}
	m.webSnapshot()
	p.HTML = out
	m.webChanged(at, "")
	m.say("Moved the " + tagWord(e.ref.tag) + " " + map[bool]string{true: "up", false: "down"}[step < 0] + ". Ctrl+Z takes it back.")
}

func (m *Model) webDeleteBlock() {
	pe := m.web.pe
	p, e, _ := m.webChosen()
	if e == nil {
		return
	}
	if !pe.delAsk {
		pe.delAsk = true
		m.say("Press Delete again to take out the " + tagWord(e.ref.tag) + ". Any other key keeps it.")
		return
	}
	pe.delAsk = false
	m.webSnapshot()
	out, at := srcDelete(p.HTML, e)
	p.HTML = out
	m.webChanged(at, "Took out the "+tagWord(e.ref.tag)+".")
}

var kindChoices = []struct{ tag, name, what string }{
	{"h1", "Big heading", "the page's title"},
	{"h2", "Heading", "a part of the page"},
	{"h3", "Small heading", "a smaller part"},
	{"p", "Paragraph", "plain words"},
	{"blockquote", "Quote", "words someone said"},
}

func (m *Model) webKindMenu() {
	p, e, _ := m.webChosen()
	if e == nil {
		return
	}
	switch e.ref.tag {
	case "h1", "h2", "h3", "h4", "h5", "h6", "p", "blockquote", "div":
	default:
		m.say("Only headings, paragraphs and quotes change their kind. A " + tagWord(e.ref.tag) + " stays one.")
		return
	}
	pk := &picker{title: "The " + tagWord(e.ref.tag) + " becomes …", note: "Its words and look stay.", keys: "Up / Down chooses.  Enter changes it.  Esc: as it was."}
	for i, kc := range kindChoices {
		kc := kc
		label := stHelpText.Render(kc.name) + stHelpNew.Render("  ·  "+kc.what)
		if kc.tag == e.ref.tag {
			label += stHelpNew.Render("  ·  now")
			pk.sel = i
		}
		pk.items = append(pk.items, pickItem{label: label, open: func(m *Model) tea.Cmd {
			pp, ee, _ := m.webChosen()
			if ee == nil || ee.ref.tag == kc.tag {
				return nil
			}
			out := srcRetag(pp.HTML, kc.tag, ee)
			if out == pp.HTML {
				m.sayErr("Could not change it.")
				return nil
			}
			m.webSnapshot()
			start := ee.start
			pp.HTML = out
			m.webChanged(start, "Now a "+strings.ToLower(kc.name)+".")
			return nil
		}})
	}
	_ = p
	m.picker = pk
}

// webBlockMarkup is Alt + E: the chosen block's markup, in the editor.
func (m *Model) webBlockMarkup() {
	p, e, _ := m.webChosen()
	if e == nil {
		m.webEditMarkup()
		return
	}
	name, ref := p.Name, e.ref
	d := m.web.doc
	m.webEditOpen("✎  Markup of this "+tagWord(e.ref.tag)+"  ·  "+p.Title, "html", p.HTML[e.start:e.end], func(m *Model, text string) string {
		pg := d.site.page(name)
		if pg == nil {
			return ""
		}
		_, all := srcTree(pg.HTML)
		ee := findSrc(all, ref)
		if ee == nil {
			return ""
		}
		if m.web.pe != nil {
			m.webSnapshot()
		}
		pg.HTML = pg.HTML[:ee.start] + strings.TrimRight(text, "\n") + pg.HTML[ee.end:]
		return ""
	})
	m.say("This " + tagWord(e.ref.tag) + "'s markup. Tab expands Emmet · Ctrl+T puts in a part · Esc saves and closes.")
}

// webBlockLink is Alt + L: link mode for the chosen block's link, button or picture.
func (m *Model) webBlockLink() {
	d := m.web.doc
	L := m.webLayout()
	if L == nil {
		return
	}
	if _, ok := m.webUnit(); !ok {
		return
	}
	r := L.unitRows[m.web.pe.sel]
	for i, ln := range L.links {
		if ln.row >= r[0] && ln.row <= r[1] && ln.el >= 0 {
			d.link = i
			m.webLinkMode()
			return
		}
	}
	m.say("This block has no link, button or picture to send to a page. Ctrl+T adds a button.")
}

// ---- the mouse --------------------------------------------------------------------------------

func (m *Model) webPageClick(ms tea.Mouse) bool {
	w := m.web
	pe := w.pe
	if pe.look != nil && ms.X >= m.width-pe.look.w {
		m.webLookClick(ms)
		return true
	}
	if pe.look == nil && pe.trayW > 0 && ms.X >= m.width-pe.trayW {
		m.webTrayPress(ms) // the parts tray (web_drag.go)
		return true
	}
	i := w.doc.scroll + ms.Y - w.bodyY
	if ms.Y < w.bodyY || i < 0 || i >= len(pe.rowLine) {
		return true
	}
	line := pe.rowLine[i]
	if line <= -2 { // in the field: the cursor goes there
		f := pe.field
		k := -2 - line
		if f != nil && k < len(pe.fieldRows) {
			fr := pe.fieldRows[k]
			col := ms.X - w.colX - pe.fieldX
			pos := fr[0]
			for x := 0; pos < fr[1] && x+runewidth.RuneWidth(f.text[pos]) <= col; pos++ {
				x += runewidth.RuneWidth(f.text[pos])
			}
			f.pos, f.anchor = pos, -1
		}
		return true
	}
	if pe.field != nil {
		m.webFieldKeep()
	}
	L := m.webLayout()
	if L == nil || line < 0 || line >= len(L.lines) || L.lines[line].unit < 0 {
		return true
	}
	u := L.lines[line].unit
	// a block pressed: chosen now; let go where it was, a click (on the
	// chosen one: its words); dragged, it moves (web_drag.go)
	pe.press = &webPress{x: ms.X, y: ms.Y, unit: u, part: -1, wasSel: u == pe.sel}
	if u != pe.sel {
		pe.sel = u
		m.webSayUnit()
	}
	return true
}

// ---- drawing ----------------------------------------------------------------------------------

// wrapField folds the field's words into rows at most w wide: each row's start and end.
func wrapField(t []rune, w int) [][2]int {
	w = max(w, 4)
	var rows [][2]int
	start := 0
	for start <= len(t) {
		x, end, lastSpace := 0, start, -1
		for end < len(t) && t[end] != '\n' {
			cw := runewidth.RuneWidth(t[end])
			if x+cw > w {
				break
			}
			if t[end] == ' ' {
				lastSpace = end
			}
			x += cw
			end++
		}
		switch {
		case end >= len(t):
			rows = append(rows, [2]int{start, len(t)})
			return rows
		case t[end] == '\n':
			rows = append(rows, [2]int{start, end})
			start = end + 1
		case lastSpace > start:
			rows = append(rows, [2]int{start, lastSpace + 1})
			start = lastSpace + 1
		default:
			rows = append(rows, [2]int{start, end})
			start = end
		}
	}
	return rows
}

// webPageAll draws every row of the page while editing on it, cw wide: the
// chosen block marked, and the field in its place while its words are changed.
func (m *Model) webPageAll(L *webLayout, cw int, bg string) []string {
	pe := m.web.pe
	pe.rowLine = pe.rowLine[:0]
	var rows []string
	sel := [2]int{-1, -2}
	if len(L.units) > 0 {
		pe.sel = max(0, min(pe.sel, len(L.units)-1))
		sel = L.unitRows[pe.sel]
	}
	tint := mixHex(bg, cEmber, 0.13)
	mark := sgr(cEmber, bg, true, false, false) + "▌" + ansiReset
	drop, dropAt := m.webDropRow(L) // a drag: the line where it lands (web_drag.go)
	for i := 0; i < len(L.lines); i++ {
		if drop && i == dropAt {
			rows = append(rows, m.webDropLine(cw, bg))
			pe.rowLine = append(pe.rowLine, -1)
			if len(L.lines[i].runs) == 0 { // it takes a blank line's place
				continue
			}
		}
		in := i >= sel[0] && i <= sel[1]
		if in && pe.field != nil {
			for k, r := range m.webFieldRows(cw, bg) {
				rows = append(rows, r)
				pe.rowLine = append(pe.rowLine, -2-k+1) // top line: -1 (not a field row)
			}
			i = sel[1]
			continue
		}
		if in {
			rows = append(rows, mark+" "+L.paint(i, cw-2, -1, tint))
		} else {
			rows = append(rows, "  "+L.paint(i, cw-2, -1, bg))
		}
		pe.rowLine = append(pe.rowLine, i)
	}
	if drop && dropAt >= len(L.lines) {
		rows = append(rows, m.webDropLine(cw, bg))
		pe.rowLine = append(pe.rowLine, -1)
	}
	if len(L.units) == 0 && pe.field == nil {
		rows = append(rows, webCentre(sgr(cDim, bg, false, true, false)+"Ctrl+T adds a heading, words, a button, a picture …", cw, bg))
		pe.rowLine = append(pe.rowLine, -1)
	}
	return rows
}

// webFieldRows draws the field: a box with the words being typed, cw wide.
func (m *Model) webFieldRows(cw int, bg string) []string {
	pe := m.web.pe
	f := pe.field
	bw := min(cw-2, 76)
	tw := bw - 4
	pe.fieldRows = wrapField(f.text, tw)
	left := (cw - bw) / 2
	pe.fieldX, pe.fieldW = left+2, tw
	edge := cEmber
	fbg := mixHex(bg, cEmber, 0.08)
	title := map[string]string{"words": " ✎ its words ", "code": " ✎ its code ", "picture": " ▣ the picture's file ", "address": " ▶ the video's address "}[f.what]
	hint := " Enter keeps · Esc as it was "
	top := sgr(edge, bg, false, false, false) + "╭─" + sgr(cGlow, bg, true, false, false) + title +
		sgr(edge, bg, false, false, false) + strings.Repeat("─", max(0, bw-4-runewidth.StringWidth(title))) + "─╮"
	bottomFill := max(0, bw-4-runewidth.StringWidth(hint))
	bottom := sgr(edge, bg, false, false, false) + "╰─" + sgr(cDim, bg, false, true, false) + hint + sgr(edge, bg, false, false, false) + strings.Repeat("─", bottomFill) + "─╯"
	a, b, hasSel := f.selection()
	out := []string{webBlank(left, bg) + top + webBlank(cw-left-bw, bg)}
	for _, r := range pe.fieldRows {
		var sb strings.Builder
		sb.WriteString(webBlank(left, bg) + sgr(edge, bg, false, false, false) + "│" + sgr(cText, fbg, false, false, false) + " ")
		used := 0
		for i := r[0]; i < r[1]; i++ {
			ch := string(f.text[i])
			fg, cbg := cText, fbg
			if f.what == "words" && strings.ContainsRune("*`[]()", f.text[i]) {
				fg = cDim
			}
			if hasSel && i >= a && i < b {
				cbg = cSelection
			}
			if i == f.pos {
				fg, cbg = cBG, cAccent
			}
			sb.WriteString(sgr(fg, cbg, false, false, false) + ch)
			used += runewidth.StringWidth(ch)
		}
		if f.pos == r[1] && (r[1] == len(f.text) || f.text[r[1]] == '\n') && used < tw+1 {
			sb.WriteString(sgr(cBG, cAccent, false, false, false) + " ")
			used++
		}
		sb.WriteString(sgr(cText, fbg, false, false, false) + strings.Repeat(" ", max(0, tw-used+1)))
		sb.WriteString(sgr(edge, bg, false, false, false) + "│" + webBlank(cw-left-bw, bg))
		out = append(out, sb.String())
	}
	return append(out, webBlank(left, bg)+bottom+webBlank(cw-left-bw, bg))
}

// webPageHint is the line of keys while editing on the page.
func (m *Model) webPageSets() [][]string {
	pe := m.web.pe
	switch {
	case pe.field != nil && pe.field.what == "words":
		return [][]string{{"Enter keep", "Esc as it was", "Ctrl+B bold", "Ctrl+I slanted", "Ctrl+K link to a page", "Alt+Enter new line", "Shift+arrows highlight"}, {"Enter keep", "Esc as it was", "Ctrl+B bold", "Ctrl+I slanted", "Ctrl+K link"}, {"Enter keep", "Esc back"}}
	case pe.field != nil:
		return [][]string{{"Enter keep", "Esc as it was", "Shift+arrows highlight"}, {"Enter keep", "Esc back"}}
	case pe.look != nil:
		return [][]string{{"↑↓ choose", "← → change", "Enter next", "Esc done", "Ctrl+Z undo", "Alt+O see it in the browser"}, {"↑↓ choose", "← → change", "Esc done"}}
	}
	return [][]string{
		{"↑↓ choose", "Enter or type: its words", "drag to move", "Alt+S look", "Ctrl+T add", "Alt+↑↓ move", "Delete take out", "Alt+K kind", "Alt+G site look", "Alt+E markup", "Ctrl+Z undo", "Esc done"},
		{"↑↓ choose", "Enter words", "drag to move", "Alt+S look", "Ctrl+T add", "Delete", "Esc done"},
		{"↑↓", "Enter", "Alt+S", "Ctrl+T", "Esc"},
	}
}

var _ = fmt.Sprintf
