package main

// ---- Stamped pages onto codex pages: nothing cut off --------------------------------------
//
// A stamped page's blocks go in the text area of a codex page under its
// title. When they do not all fit (the owner, 14 Dec 2026: "it doesn't convert
// to codex format correctly": a long list was cut after two lines), the rest
// carries on over the next codex pages, each a page of one area. A block too
// long for a page is split between lines (a table between rows, its header
// row again on top); nothing is left out. What fits is worked out for this
// window, as Codex mode will show the page in it.

import (
	"strings"
)

// stampRoom is the room on a codex page in this window: the width of the
// text area, and its rows under a title and on a page of one area.
type stampRoom struct{ w, first, whole int }

func (m *Model) stampRoom(cf *codexFile) stampRoom {
	band := 0
	if m.codexBandFits() {
		band = codexBandH
	}
	pw, ph := codexPageSize(m.width, m.boardH()-band, cf.Tall)
	_, _, iw, ih := codexInner(0, 0, pw, ph)
	if strings.TrimSpace(cf.Header) != "" && ih > 4 {
		ih--
	}
	if strings.TrimSpace(cf.Footer) != "" && ih > 4 {
		ih--
	}
	body := codexSlotRects(stampLayout, iw, ih)[1]
	whole := codexSlotRects(0, iw, ih)[0]
	return stampRoom{w: body[2], first: max(body[3], 3), whole: max(whole[3], 3)}
}

// stampItem is one thing for a page's text area; a table keeps its grid so
// it can be split between rows.
type stampItem struct {
	el   *codexEl
	grid *stampGrid
}

// rows is how many rows it takes w wide.
func (it stampItem) rows(w int) int {
	e := it.el
	if e.Kind == ceImage {
		return 6
	}
	l, t, r, b := codexBorderPad(e)
	return len(codexWrap(e.Text, min(max(w-l-r, 1), codexReadW))) + t + b
}

// split cuts it so the first part takes at most n rows. ok false: not even
// one line fits.
func (it stampItem) split(n, w int) (stampItem, stampItem, bool) {
	e := it.el
	if e.Kind == ceImage {
		return it, it, false
	}
	part := func(text string) stampItem {
		c := *e
		c.Text = text
		return stampItem{el: &c}
	}
	if it.grid != nil {
		g := *it.grid
		head := 0
		if g.head {
			head = 1
		}
		for k := len(g.cells) - 1; k > head; k-- {
			a := g
			a.cells = g.cells[:k]
			pa := part(keepSpaces(strings.Join(a.boxed(), "\n")))
			if pa.rows(w) <= n {
				b := g
				b.cells = append(append([][]string{}, g.cells[:head]...), g.cells[k:]...)
				pb := part(keepSpaces(strings.Join(b.boxed(), "\n")))
				pa.grid, pb.grid = &a, &b
				return pa, pb, true
			}
		}
		return it, it, false
	}
	lines := strings.Split(e.Text, "\n")
	for k := len(lines) - 1; k > 0; k-- {
		pa := part(strings.TrimRight(strings.Join(lines[:k], "\n"), "\n"))
		if strings.TrimSpace(pa.el.Text) == "" || pa.rows(w) > n {
			continue
		}
		rest := strings.TrimLeft(strings.Join(lines[k:], "\n"), "\n")
		if strings.TrimSpace(rest) == "" {
			break
		}
		return pa, part(rest), true
	}
	return it, it, false
}

// stampFlow lays a stamped page out on as many codex pages as it needs:
// heads (its titles) on the first, items under them and on after.
func stampFlow(heads []*codexEl, items []stampItem, room stampRoom, from string) []*codexPage {
	var out []*codexPage
	page := &codexPage{Layout: stampLayout, From: from, Els: heads}
	slot, room1, used := 1, room.first, 0
	next := func() {
		out = append(out, page)
		page = &codexPage{Layout: 0, From: from} // a page of one area: the words carry on
		slot, room1, used = 0, room.whole, 0
	}
	// The row between things is left out by Codex mode when they would not
	// fit with it (codexSlot), so only the things' own rows count.
	place := func(it stampItem) {
		used += it.rows(room.w)
		it.el.Slot = slot
		page.Els = append(page.Els, it.el)
	}
	for _, it := range items {
		for {
			if used+it.rows(room.w) <= room1 {
				place(it)
				break
			}
			if a, b, ok := it.split(room1-used, room.w); ok {
				place(a)
				it = b
				next()
				continue
			}
			if used == 0 { // not even a line fits on an empty page: it goes as it is
				place(it)
				break
			}
			next()
		}
	}
	return append(out, page)
}
