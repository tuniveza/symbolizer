package main

// ---- Web mode: drag and drop on the page -------------------------------------------------------
//
// The owner asked, 19 Dec 2026, for drag and drop website building while
// editing on the page (web_page.go):
//
//	drag a block       up or down the page: it moves there
//	drag a part        from the tray beside the page (a heading, words, a
//	                   button to a page, a picture, a card, a table …) onto
//	                   the page: it goes in there, its words ready to type
//	click a part       it goes in under the chosen block
//
// While dragging, a glowing line shows where it will land. Letting go over
// the tray, or with no line showing, drops nothing. Each drop is one change:
// Ctrl + Z takes it back. Only the moved or added element is written.

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

type webPress struct {
	x, y   int
	unit   int  // the block pressed (-1: a part of the tray)
	part   int  // the tray's part pressed (-1: a block)
	wasSel bool // the block was chosen already: a click opens its words
	moved  bool // dragged, not clicked
	drop   webDrop
}

// webDrop is where a drag lands: above or under block unit (-1: at the end of an empty page).
type webDrop struct {
	unit  int
	after bool
	ok    bool
}

// the tray's look for each part
var partIcons = map[string]string{
	"Button to a page": "‹›", "Button to an address": "‹›", "Link to a page": "↗", "Header": "▔", "Navigation": "≡",
	"Heading": "◆", "Paragraph": "¶", "Table": "╬", "List": "•", "Numbered list": "1.", "Card": "▢", "Picture": "▣",
	"Video": "▶", "Quote": "❝", "Code": "{}", "Divider": "─", "Section": "§", "Fold-out": "▾", "Form": "[]", "Footer": "▁",
}

// webTrayW is the tray's width beside the page (0: no room for it).
func (m *Model) webTrayW() int {
	if m.width < 90 {
		return 0
	}
	return max(28, min(34, m.width/4))
}

func (m *Model) webTrayPress(ms tea.Mouse) {
	pe := m.web.pe
	i := ms.Y - pe.trayY
	if i < 0 || i >= len(webMarkupParts) {
		return
	}
	if pe.field != nil {
		m.webFieldKeep()
	}
	pe.press = &webPress{x: ms.X, y: ms.Y, unit: -1, part: i}
	m.say("✦ " + webMarkupParts[i].name + ": drag it onto the page, or let go here to put it under the chosen block.")
}

func (m *Model) webDragMotion(ms tea.Mouse) tea.Cmd {
	w := m.web
	pe := w.pe
	pr := pe.press
	if !pr.moved {
		if abs(ms.Y-pr.y) < 1 && abs(ms.X-pr.x) < 3 {
			return nil
		}
		pr.moved = true
		if pr.unit >= 0 {
			m.say("Moving it: let go where the line glows · let go off the page: it stays.")
		} else {
			m.say("✦ " + webMarkupParts[pr.part].name + ": let go where the line glows.")
		}
	}
	if pw, _ := m.webCols(); ms.X >= pw || ms.Y < w.bodyY-1 {
		pr.drop = webDrop{} // over the tray or the head: nothing
		return nil
	}
	bh := m.webBodyH()
	if ms.Y <= w.bodyY && w.doc.scroll > 0 { // near the edges: the page scrolls
		w.doc.scroll--
	} else if ms.Y >= w.bodyY+bh-1 {
		w.doc.scroll++
	}
	pr.drop = m.webDropAt(ms.Y)
	return nil
}

func (m *Model) webDragEnd(ms tea.Mouse) tea.Cmd {
	pe := m.web.pe
	pr := pe.press
	pe.press = nil
	if !pr.moved { // a click
		switch {
		case pr.part >= 0:
			m.webTrayPut(pr.part, nil, true)
		case pr.wasSel:
			m.webFieldOpen("", false)
		}
		return nil
	}
	if !pr.drop.ok {
		m.say("Nothing dropped.")
		return nil
	}
	L := m.webLayout()
	var near *elRef
	if pr.drop.unit >= 0 && pr.drop.unit < len(L.units) {
		r := L.units[pr.drop.unit]
		near = &r
	}
	if pr.unit >= 0 {
		if near != nil && pr.unit < len(L.units) {
			m.webDropBlock(L.units[pr.unit], *near, pr.drop.after)
		}
		return nil
	}
	m.webTrayPut(pr.part, near, pr.drop.after)
	return nil
}

// webTrayPut puts part i of the tray beside block near (nil: the chosen one).
func (m *Model) webTrayPut(i int, near *elRef, after bool) {
	pt := webMarkupParts[i]
	if !pt.page {
		m.webInsertPart(pt, nil, near, after)
		return
	}
	d := m.web.doc
	pp := &picker{title: pt.name + ": which page?", note: "Following it in Web mode switches to that page; on the web it opens it.", keys: "Up / Down chooses.  Enter puts it in.  Esc: nothing."}
	for _, pg := range d.site.Pages {
		pg := pg
		pp.items = append(pp.items, pickItem{
			label: stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name),
			open:  func(m *Model) tea.Cmd { m.webInsertPart(pt, pg, near, after); return nil },
		})
	}
	m.picker = pp
}

// webDropBlock moves block from to just above (or under) block near.
func (m *Model) webDropBlock(from, near elRef, after bool) {
	p := m.webPage()
	if p == nil {
		return
	}
	_, all := srcTree(p.HTML)
	e, t := findSrc(all, from), findSrc(all, near)
	if e == nil || t == nil {
		return
	}
	t = liftOut(t, e.ref.tag)
	if insideOnly[e.ref.tag] && t.ref.tag != e.ref.tag {
		m.say("A " + tagWord(e.ref.tag) + " only moves among others like it. Ctrl+T adds a new block anywhere.")
		return
	}
	out, at, why := srcMoveTo(p.HTML, e, t, after)
	if why != "" {
		m.say("The " + tagWord(e.ref.tag) + " stays: " + why + ".")
		return
	}
	m.webSnapshot()
	p.HTML = out
	m.webChanged(at, "Moved the "+tagWord(e.ref.tag)+".")
}

// webDropAt is where a drag at screen row y lands.
func (m *Model) webDropAt(y int) webDrop {
	w := m.web
	pe := w.pe
	pr := pe.press
	L := m.webLayout()
	if L == nil {
		return webDrop{}
	}
	if len(L.units) == 0 {
		return webDrop{unit: -1, after: true, ok: pr.part >= 0}
	}
	last := len(L.units) - 1
	i := w.doc.scroll + y - w.bodyY
	line := -1
	switch {
	case i < 0:
		line = 0
	case i >= len(pe.rowLine):
		return m.dropFor(last, true)
	default:
		line = pe.rowLine[i]
		if line < 0 { // the line showing where it lands: it stays
			return pr.drop
		}
	}
	if line >= len(L.lines) {
		return m.dropFor(last, true)
	}
	u := L.lines[line].unit
	if u < 0 { // a blank line: above the next block
		for k := line + 1; k < len(L.lines); k++ {
			if L.lines[k].unit >= 0 {
				return m.dropFor(L.lines[k].unit, false)
			}
		}
		return m.dropFor(last, true)
	}
	if pr.unit >= 0 { // a block moving: over one above it, above that one; below, under
		if u == pr.unit {
			return webDrop{}
		}
		return m.dropFor(u, u > pr.unit)
	}
	r := L.unitRows[u]
	return m.dropFor(u, r[0] == r[1] || line >= r[0]+(r[1]-r[0]+1)/2)
}

func (m *Model) dropFor(u int, after bool) webDrop {
	pr := m.web.pe.press
	if pr.unit >= 0 && (u == pr.unit || !after && u == pr.unit+1 || after && u == pr.unit-1) {
		return webDrop{} // where it is already
	}
	return webDrop{unit: u, after: after, ok: true}
}

// webDropRow is the layout line the drop line is drawn above (len: at the end).
func (m *Model) webDropRow(L *webLayout) (bool, int) {
	pr := m.web.pe.press
	if pr == nil || !pr.moved || !pr.drop.ok {
		return false, 0
	}
	u := pr.drop.unit
	if u < 0 || u >= len(L.units) {
		return true, len(L.lines)
	}
	r := L.unitRows[u]
	if pr.drop.after {
		return true, min(r[1]+1, len(L.lines))
	}
	if r[0] > 0 && len(L.lines[r[0]-1].runs) == 0 {
		return true, r[0] - 1
	}
	return true, r[0]
}

// webDropLine is the glowing line where a drag will land, cw wide.
func (m *Model) webDropLine(cw int, bg string) string {
	pr := m.web.pe.press
	label := " ✦ here ✦ "
	if pr != nil && pr.part >= 0 {
		label = " ✦ " + webMarkupParts[pr.part].name + " here ✦ "
	}
	lw := runewidth.StringWidth(label)
	side := max(2, (cw-4-lw)/2)
	line := sgr(cEmber, bg, true, false, false) + strings.Repeat("━", side) + sgr(cGlow, bg, true, false, false) + label + sgr(cEmber, bg, true, false, false) + strings.Repeat("━", side)
	return webCentre(line, cw, bg)
}

// webTrayPanel draws the tray of parts beside the page, w wide and h high.
func (m *Model) webTrayPanel(w, h int) []string {
	pe := m.web.pe
	bg := cBarBG
	edge := sgr(cGutterLine, cBG, false, false, false) + "▕" + ansiReset
	var out []string
	line := func(s string, rbg string) { out = append(out, edge+mgPad(s, w-1, rbg)+ansiReset) }
	line(sgr(cEmber, bg, true, false, false)+" ✦ Parts "+sgr(cDim, bg, false, false, false)+"· drag them in", bg)
	out = append(out, edge+sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", w-1)+ansiReset)
	pe.trayY = textTop + len(out)
	for i, pt := range webMarkupParts {
		rbg := bg
		if pe.press != nil && pe.press.part == i {
			rbg = cSelection
		}
		icon := partIcons[pt.name]
		if icon == "" {
			icon = "✦"
		}
		line(sgr(cAccent, rbg, true, false, false)+"  "+padRight(icon, 3)+sgr(cStatusText, rbg, false, false, false)+pt.name, rbg)
	}
	out = append(out, edge+webBlank(w-1, bg))
	for _, t := range []string{"Drag a part onto the page,", "or click it: it goes under", "the chosen block.", "Drag a block to move it."} {
		line(sgr(cDim, bg, false, true, false)+"  "+t, bg)
	}
	for len(out) < h {
		out = append(out, edge+webBlank(w-1, bg))
	}
	return out[:h]
}
