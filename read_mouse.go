package main

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// read_mouse.go — buttons and the mouse in Read mode and in the reader
// panel beside the code (owner asked, 9 Dec 2026: "sane controls and
// options; so can open, close, select and so on").
//
//	Shelves   click a PDF: choose it · double-click: read it · click a shelf: show it
//	          the wheel moves through the list
//	Reader    the wheel scrolls the page
//	Buttons   the bottom row: Open, Shelf ‹ ›, Look again / Shelves, Page ‹ ›,
//	          View, Fit — and in the panel ✕ Close
//	Panel     a click in it gives it the keys; a click in the code takes them back

// readHit is a place the last drawing put something the mouse can use.
type readHit struct {
	x0, x1, y int // screen cells: x0 ≤ x < x1
	act       string
	arg       int
}

// readBtn is a button on the reader's bottom row.
type readBtn struct{ label, key, act string }

// hitAt is what is under the mouse at x, y.
func (r *readState) hitAt(x, y int) (readHit, bool) {
	for _, h := range r.hits {
		if h.y == y && x >= h.x0 && x < h.x1 {
			return h, true
		}
	}
	return readHit{}, false
}

func (r *readState) addHit(x0, x1, y int, act string, arg int) {
	r.hits = append(r.hits, readHit{x0: r.ox + x0, x1: r.ox + x1, y: r.oy + y, act: act, arg: arg})
}

// readBar draws the buttons on row y of the reader, w wide, and keeps
// where each is. A ✕ Close button sits at the right end. When the row is
// narrow the keys are left off, then the buttons that do not fit.
func (m *Model) readBar(w, y int, lead string, btns []readBtn) string {
	r := m.read
	var main []readBtn
	var closeBtn *readBtn
	for i := range btns {
		if btns[i].act == "close" {
			closeBtn = &btns[i]
		} else {
			main = append(main, btns[i])
		}
	}
	text := func(b readBtn, keys bool) (string, string) {
		if keys && b.key != "" {
			return " " + b.label + " ", b.key + " "
		}
		return " " + b.label + " ", ""
	}
	width := func(keys bool) int {
		n := runewidthOf(lead)
		for _, b := range btns {
			l, k := text(b, keys)
			n += 1 + runewidthOf(l) + runewidthOf(k)
		}
		return n + 1
	}
	keys := width(true) <= w

	var sb strings.Builder
	x := 0
	put := func(s string, fg, bg string, bold, italic bool) {
		sb.WriteString(mgRender(seg{text: s, fg: fg, bg: bg, bold: bold, italic: italic}))
		x += runewidthOf(s)
	}
	button := func(b readBtn) {
		l, k := text(b, keys)
		x0 := x
		fg := cStatusText
		if b.act == "close" {
			fg = cEmber
		}
		put(l, fg, cBarBG, true, false)
		if k != "" {
			put(k, cDim, cBarBG, false, false)
		}
		r.addHit(x0, x, y, b.act, 0)
	}
	closeW := 0
	if closeBtn != nil {
		l, k := text(*closeBtn, keys)
		closeW = 1 + runewidthOf(l) + runewidthOf(k)
	}
	if lead != "" && runewidthOf(lead)+closeW < w {
		put(lead, cDim, cBG, false, true)
	}
	for _, b := range main {
		l, k := text(b, keys)
		if x+1+runewidthOf(l)+runewidthOf(k)+closeW > w {
			break
		}
		put(" ", cText, cBG, false, false)
		button(b)
	}
	if closeBtn != nil && x+closeW <= w {
		put(strings.Repeat(" ", w-x-closeW+1), cText, cBG, false, false)
		button(*closeBtn)
	}
	return mgPad(sb.String(), w, cBG)
}

// readLibBar is the shelves' buttons.
func (m *Model) readLibBar(w, y int, focus bool) string {
	r := m.read
	btns := []readBtn{{"Open", "⏎", "open"}, {"‹ Shelf", "←", "shelf-"}, {"Shelf ›", "→", "shelf+"}, {"Look again", "F5", "rescan"}}
	if r.query != "" {
		btns = []readBtn{{"Open", "⏎", "open"}, {"Clear search", "Esc", "clear"}, {"Look again", "F5", "rescan"}}
	}
	lead := ""
	if r.panel && !m.inRead() {
		btns = append(btns, readBtn{"✕ Close", "", "close"})
		if !focus {
			lead = " click or AltGr+R for keys "
		}
	}
	return m.readBar(w, y, lead, btns)
}

// readDocBar is the reader's buttons.
func (m *Model) readDocBar(d *readDoc, w, y int, focus bool) string {
	r := m.read
	fit := "Fit: width"
	if d.fitPage {
		fit = "Fit: page"
	}
	btns := []readBtn{{"‹ Shelves", "⌫", "shelves"}, {"‹ Page", "PgUp", "prev"}, {"Page ›", "PgDn", "next"},
		{"View: " + readViewNames[d.view], "Tab", "view"}, {fit, "Z", "fit"}}
	lead := ""
	if r.panel && !m.inRead() {
		btns = append(btns, readBtn{"✕ Close", "", "close"})
		if !focus {
			lead = " click or AltGr+R for keys "
		}
	}
	return m.readBar(w, y, lead, btns)
}

// readClick is a click on the reader, in Read mode or in the panel.
func (m *Model) readClick(ms tea.Mouse) tea.Cmd {
	m.readEnsure()
	r := m.read
	if ms.Button != tea.MouseLeft {
		return nil
	}
	inPanel := r.panel && !m.inRead()
	if inPanel && !r.focus {
		r.focus = true
		m.say("The keys go to the reader. Esc, or a click in the code, gives them back.")
	}
	h, ok := r.hitAt(ms.X, ms.Y)
	if !ok {
		if cmd, on := m.readIndexClick(ms.X, ms.Y); on {
			return cmd // a line of a contents page: go where it points (read_index.go)
		}
		return nil
	}
	if h.act == "close" {
		m.readPanelClose()
		return nil
	}
	if r.doc != nil {
		switch h.act {
		case "shelves":
			r.doc.jump = ""
			return m.readDocKey("backspace", "")
		case "prev":
			return m.readDocKey("pgup", "")
		case "next":
			return m.readDocKey("pgdown", "")
		case "view":
			return m.readDocKey("tab", "")
		case "fit":
			return m.readDocKey("z", "")
		}
		return nil
	}
	switch h.act {
	case "pdf":
		again := h.arg == r.sel && time.Since(r.lastClick) < 400*time.Millisecond
		r.sel, r.lastClick = h.arg, time.Now()
		if again {
			r.lastClick = time.Time{}
			return m.readLibKey("enter", tea.Key{})
		}
	case "shelf":
		r.shelf, r.sel, r.top = h.arg, 0, 0
	case "open":
		return m.readLibKey("enter", tea.Key{})
	case "shelf-":
		return m.readLibKey("left", tea.Key{})
	case "shelf+":
		return m.readLibKey("right", tea.Key{})
	case "rescan":
		return m.readLibKey("f5", tea.Key{})
	case "clear":
		return m.readLibKey("esc", tea.Key{})
	}
	return nil
}

// readWheel: the list moves, or the page scrolls.
func (m *Model) readWheel(n int) {
	m.readEnsure()
	r := m.read
	if r.doc != nil {
		r.doc.scroll = max(0, r.doc.scroll+n*3) // the drawing keeps it inside the page
		return
	}
	r.sel = max(0, min(r.sel+n, len(r.rows())-1))
}

// readPanelHere: is screen cell x, y on the reader panel beside the code?
func (m *Model) readPanelHere(x, y int) bool {
	if m.readBig() != "" {
		return true // the page is big: clicks go to the reader
	}
	pw := m.readPanelW()
	return pw > 0 && x >= m.width-pw && y >= textTop && y < textTop+m.textHeight()
}

// readHere: does a click at y go to Read mode's own screen?
func (m *Model) readHere(y int) bool {
	if m.inRead() && m.readBig() == "full" {
		return true
	}
	return m.inRead() && y >= textTop && y < textTop+m.textHeight()
}
