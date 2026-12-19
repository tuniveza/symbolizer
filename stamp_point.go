package main

// ---- Stamper by pointing: the menu panel, stamping the highlight, dragging frames ----------
//
// The owner asked, 19 Dec 2026, for Stamper to be "more textual graphical":
// stamping by pointing at things instead of typing.
//
//   - Ctrl+T shows a panel: a small drawing of every frame, its key and what
//     it is for. A key or a click on a row chooses it.
//   - A stamp (a toolbar button or Alt+1…5) on highlighted lines stamps
//     exactly those lines: stamps inside them go, and what follows them
//     keeps the stamp it had.
//   - A frame's top (the stamp's line) can be dragged up or down: the area
//     starts there. Its bottom (the blank line under it) can be dragged too:
//     the area ends there. The file stays plain text with stamp lines; one
//     drag is one undo step.

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"
)

// ---- the menu panel ----------------------------------------------------------------------

type stampMenuHit struct {
	y0, y1 int // its rows on screen, y1 not included
	act    string
}

type stampMenuRow struct {
	lines []string
	act   string
}

// stampPreview is a small drawing of a frame of this kind, w cells wide.
func stampPreview(kind, w int, bg string, tight bool) []string {
	k := stampKinds[kind]
	e := stampEdges[kind]
	edge := st(stampEdgeColor(kind), bg)
	name := st(k.color, mixHex(bg, k.color, 0.2)).Bold(true).Render(" " + k.sym + iconGap + k.word + " ")
	nw := lipgloss.Width(name)
	top := func(l, h, r string) string {
		return edge.Render(l+h) + name + edge.Render(strings.Repeat(h, max(0, w-3-nw))+r)
	}
	inner := func(words string, s lipgloss.Style) string {
		in := w - 4
		words = runewidth.Truncate(words, in, "…")
		gap := in - runewidth.StringWidth(words)
		return edge.Render(e.v+" ") + s.Render(strings.Repeat(" ", gap/2)+words+strings.Repeat(" ", gap-gap/2)) + edge.Render(" "+e.v)
	}
	bottom := func() string { return edge.Render(e.bl + strings.Repeat(e.h, max(0, w-2)) + e.br) }
	plain := st(cStatusText, bg)
	switch kind {
	case skTitle:
		if tight {
			return []string{top(e.tl, e.h, e.tr)}
		}
		return []string{top(e.tl, e.h, e.tr), inner("The Lighthouse", st(cGlow, bg).Bold(true)), bottom()}
	case skText:
		if tight {
			return []string{top(e.tl, e.h, e.tr)}
		}
		return []string{top(e.tl, e.h, e.tr), inner("The keeper climbed…", plain), bottom()}
	case skTable:
		line := st(stampEdgeColor(kind), bg)
		cw := max(3, (w-nw-4)/2)
		row := func(l, m, r, a, b string) string {
			return strings.Repeat(" ", nw+1) + line.Render(l+a+m+b+r)
		}
		pad := func(s string) string {
			g := cw - runewidth.StringWidth(s)
			return " " + s + strings.Repeat(" ", max(0, g-1))
		}
		first := " " + name + line.Render("╭"+strings.Repeat("─", cw)+"┬"+strings.Repeat("─", cw)+"╮")
		if tight {
			return []string{first}
		}
		return []string{
			first,
			row("│", "│", "│", pad("Fish"), pad("3")),
			row("╰", "┴", "╯", strings.Repeat("─", cw), strings.Repeat("─", cw)),
		}
	case skDiagram:
		if tight {
			return []string{top(e.tl, e.h, e.tr)}
		}
		return []string{top(e.tl, e.h, e.tr), inner("○ ──▶ ○", st(k.color, bg)), bottom()}
	case skFooter:
		if tight {
			return []string{top(e.tl, e.h, e.tr)}
		}
		return []string{top(e.tl, e.h, e.tr), inner("the end of the page", st(cDim, bg).Italic(true)), edge.Render(" " + strings.Repeat(e.h, max(0, w-2)) + " ")}
	}
	return nil
}

var stampKindWhat = []string{
	"a page's title: it starts a page",
	"words: everything up to the next stamp",
	"a table: Alt + 3 again edits it",
	"a diagram: everything up to the next stamp",
	"the end of a page (it may be empty)",
}

// stampMenuRows is what the panel holds, row by row. level 0: everything;
// 1: one line per frame; 2: no words beside the frames either (small windows).
func stampMenuRows(bg string, level int) []stampMenuRow {
	tight := level > 0
	key := func(k string) string { return st(cEmber, mixHex(bg, cEmber, 0.18)).Bold(true).Render(" " + k + " ") }
	words := st(cStatusText, bg)
	dim := st(cDim, bg).Italic(true)
	var rows []stampMenuRow
	pw := 26
	for i := range stampKinds {
		pv := stampPreview(i, pw, bg, tight)
		var lines []string
		for j, l := range pv {
			left := strings.Repeat(" ", 3)
			right := ""
			if j == 0 {
				left = key(string(rune('1' + i)))
				if level < 2 {
					right = "  " + words.Render(stampKindWhat[i])
				}
			}
			lines = append(lines, left+"  "+l+right)
		}
		rows = append(rows, stampMenuRow{lines, string(rune('1' + i))})
	}
	more := []struct{ k, w, act string }{
		{"0", "unstamp: the stamp goes, its words stay", "0"},
		{"A", "stamp the rest: titles, text blocks and footers", "rest"},
		{"C", "make the codex: the pages as a book", "codex"},
		{"W", "make a web page of it", "web"},
	}
	if !tight {
		rows = append(rows, stampMenuRow{[]string{""}, ""})
	}
	for _, x := range more {
		w := x.w
		if level == 2 {
			w, _, _ = strings.Cut(w, ":")
		}
		rows = append(rows, stampMenuRow{[]string{key(x.k) + "  " + words.Render(w)}, x.act})
	}
	if !tight {
		rows = append(rows, stampMenuRow{[]string{""}, ""})
	}
	hint := "a key or a click chooses · on highlighted lines it stamps just those · Esc closes"
	if tight {
		hint = "a key or a click · Esc closes"
	}
	rows = append(rows, stampMenuRow{[]string{dim.Render(hint)}, ""})
	return rows
}

// stampMenuBox draws the panel and says where its rows are inside it
// (rows from the box's top).
func (m *Model) stampMenuBox() (string, []stampMenuHit) {
	bg := cBarBG
	var box string
	var hits []stampMenuHit
	for level := 0; level <= 2; level++ {
		tight := level > 0
		rows := stampMenuRows(bg, level)
		title := glowText("◆  S T A M P S", bg)
		var lines []string
		hits = hits[:0]
		top := 1 + 1 // the border, then the title
		if !tight {
			top++ // a blank line under the title
		}
		y := top
		for _, r := range rows {
			lines = append(lines, r.lines...)
			if r.act != "" {
				hits = append(hits, stampMenuHit{y, y + len(r.lines), r.act})
			}
			y += len(r.lines)
		}
		w := 0
		for _, l := range lines {
			w = max(w, lipgloss.Width(l))
		}
		fill := lipgloss.NewStyle().Background(hex(bg)).Width(w)
		body := []string{fill.Align(lipgloss.Center).Render(title)}
		if !tight {
			body = append(body, fill.Render(""))
		}
		for _, l := range lines {
			body = append(body, fill.Render(l))
		}
		box = stHelpBox.Background(hex(bg)).BorderBackground(hex(bg)).Render(strings.Join(body, "\n"))
		if lipgloss.Height(box) <= m.height-2 && lipgloss.Width(box) <= m.width {
			break
		}
	}
	return box, hits
}

// stampMenuOverlay puts the panel over the screen, and keeps where its rows are.
func (m *Model) stampMenuOverlay(content string) string {
	box, hits := m.stampMenuBox()
	bh := lipgloss.Height(box)
	y := max(1, (m.height-bh)/2) // where overlay puts it (modes.go)
	for i := range hits {
		hits[i].y0 += y
		hits[i].y1 += y
	}
	s := m.sp()
	s.menuHits = hits
	return m.overlay(content, box)
}

// stampMenuClick: a click with the panel open chooses the row clicked;
// anywhere else closes the panel.
func (m *Model) stampMenuClick(y int) tea.Cmd {
	s := m.sp()
	for _, h := range s.menuHits {
		if y >= h.y0 && y < h.y1 {
			return m.stampAct(h.act)
		}
	}
	s.menu = false
	return nil
}

// ---- stamping the highlighted lines --------------------------------------------------------

// stampSelLines: the highlighted lines (to not included), when something is highlighted.
func (m *Model) stampSelLines() (int, int, bool) {
	b := m.buf
	s, e, ok := b.Selection()
	if !ok || s == e {
		return 0, 0, false
	}
	to := e.Row + 1
	if e.Col == 0 && e.Row > s.Row {
		to = e.Row
	}
	return s.Row, to, true
}

func linesOf(b *Buffer) []string {
	out := make([]string, len(b.Lines))
	for i, l := range b.Lines {
		out[i] = string(l)
	}
	return out
}

func runeLines(ls []string) [][]rune {
	out := make([][]rune, len(ls))
	for i, l := range ls {
		out[i] = []rune(l)
	}
	return out
}

// stampLinesText is lines with lines from..to (to not included) stamped as
// kind, exactly: stamps inside them go, a stamp right above them is taken
// over, and what follows them keeps the stamp it had. at is the new stamp's
// line; ok is false when there is nothing there but blank lines.
func stampLinesText(lines []string, kind, from, to int) (out []string, at int, ok bool) {
	rl := runeLines(lines)
	blank := func(r int) bool { return strings.TrimSpace(lines[r]) == "" }
	isMark := func(r int) bool { _, ok := stampMarker(rl[r]); return ok }
	for from < to && (blank(from) || isMark(from)) {
		from++
	}
	for to > from && blank(to-1) {
		to--
	}
	if from >= to {
		return nil, 0, false
	}
	areas := stampAreas(rl)
	in := func(r int) int { // the area line r is in, -1: none
		for i, a := range areas {
			if r > a.marker && r < a.end {
				return i
			}
		}
		return -1
	}
	drop := map[int]bool{}
	if from > 0 && isMark(from-1) {
		drop[from-1] = true // the stamp right above: this stamp takes its place
	}
	for r := from; r < to; r++ {
		if isMark(r) {
			drop[r] = true
		}
	}
	// what follows the lines: does any of it belong to the area the last line was in?
	keep := -1 // the kind to stamp it with again
	after := to
	if ai := in(to - 1); ai >= 0 && to < len(lines) && !isMark(to) {
		a := areas[ai]
		_, ownTo := a.own(rl)
		for r := to; r < ownTo; r++ {
			if !blank(r) {
				keep, after = a.kind, r
				break
			}
		}
	}
	for r := 0; r < len(lines); r++ {
		if r == from {
			at = len(out)
			out = append(out, stampLine(kind))
		}
		if keep >= 0 && r == after {
			out = append(out, stampLine(keep))
		} else if keep < 0 && r == to && !blank(r) && !isMark(r) && kind != skText && kind != skDiagram {
			out = append(out, "") // a title, table or footer owns only its paragraph: end it here
		}
		if drop[r] {
			continue
		}
		out = append(out, lines[r])
	}
	return out, at, true
}

// stampLines stamps lines from..to (to not included) as kind, as one undo step.
func (m *Model) stampLines(kind, from, to int) tea.Cmd {
	b := m.buf
	out, at, ok := stampLinesText(linesOf(b), kind, from, to)
	if !ok {
		m.say("Only blank lines are highlighted: nothing to stamp.")
		return nil
	}
	b.BreakUndo()
	setLines(b, out)
	b.ClearSelect()
	b.Cursor = b.Clamp(Pos{at + 1, 0})
	m.ensureVisible()
	m.say(stampKinds[kind].sym + "  Stamped the highlighted lines as a " + stampKinds[kind].name + ". Ctrl+Z takes it back.")
	if kind == skTable {
		return m.stampTableOpen(at)
	}
	return nil
}

// setLines makes the buffer's lines want, changing only the lines that
// differ, as one change.
func setLines(b *Buffer, want []string) {
	if len(want) == 0 {
		want = []string{""}
	}
	old := len(b.Lines)
	p := 0
	for p < old && p < len(want) && string(b.Lines[p]) == want[p] {
		p++
	}
	s := 0
	for s < old-p && s < len(want)-p && string(b.Lines[old-1-s]) == want[len(want)-1-s] {
		s++
	}
	oldMid, newMid := old-s-p, len(want)-s-p
	text := strings.Join(want[p:p+newMid], "\n")
	switch {
	case oldMid == 0 && newMid == 0:
		return
	case oldMid > 0 && newMid > 0:
		last := old - s - 1
		b.Change(Pos{p, 0}, Pos{last, len(b.Lines[last])}, text, "")
	case oldMid == 0: // lines put in
		if p < old {
			b.Change(Pos{p, 0}, Pos{p, 0}, text+"\n", "")
		} else {
			b.Change(Pos{old - 1, len(b.Lines[old-1])}, Pos{old - 1, len(b.Lines[old-1])}, "\n"+text, "")
		}
	default: // lines taken out
		if old-s < old {
			b.Change(Pos{p, 0}, Pos{old - s, 0}, "", "")
		} else if p > 0 {
			b.Change(Pos{p - 1, len(b.Lines[p-1])}, Pos{old - 1, len(b.Lines[old-1])}, "", "")
		} else {
			b.Change(Pos{0, 0}, Pos{old - 1, len(b.Lines[old-1])}, "", "")
		}
	}
}

// ---- dragging a frame's edge -------------------------------------------------------------

type stampDrag struct {
	bottom  bool     // the bottom edge (else the top: the stamp's line)
	row     int      // the edge's line when the drag began
	orig    []string // the lines when it began
	cur     Pos      // the cursor then
	applied bool     // a change is in (one undo step, taken back before the next)
	moved   bool
	said    string
}

// stampEdgeAt: is screen row y a frame's top or bottom that can be dragged,
// and which line it is.
func (m *Model) stampEdgeAt(y int) (row int, bottom, ok bool) {
	if !m.inStamp() || !m.stampFileOK() || m.stampTableOn() {
		return 0, false, false
	}
	top := m.textY()
	if y < top || y >= top+m.textHeight() {
		return 0, false, false
	}
	r := m.screenRows()[y-top].r
	if r >= len(m.buf.Lines) {
		return 0, false, false
	}
	s := m.stampLook()
	if r >= len(s.roles) || s.kinds[r] < 0 || int(s.kinds[r]) == skTable {
		return 0, false, false // a table has its own editor
	}
	switch s.roles[r] {
	case frTop:
		return r, false, true
	case frBottom:
		return r, true, true
	}
	return 0, false, false
}

// stampPress: a click on a frame's edge may start a drag. The click still
// puts the cursor there; only moving the mouse drags.
func (m *Model) stampPress(ms tea.Mouse) bool {
	r, bottom, ok := m.stampEdgeAt(ms.Y)
	if !ok || ms.Button != tea.MouseLeft {
		return false
	}
	m.mouseClick(ms)
	m.dragging = false
	m.buf.ClearSelect()
	m.sp().drag = &stampDrag{bottom: bottom, row: r, orig: linesOf(m.buf), cur: m.buf.Cursor}
	return true
}

// stampDragRow is the line under screen row y (held inside the text).
func (m *Model) stampDragRow(y int) int {
	top := m.textY()
	y = max(top, min(y, top+m.textHeight()-1))
	return min(m.screenRows()[y-top].r, len(m.buf.Lines))
}

// stampDragText is the lines with the edge at line edge (bottom: the blank
// line under an area; else a stamp's line) moved to line r. what says what
// the area holds now; ok is false when nothing changes.
func stampDragText(lines []string, edge int, bottom bool, r int) (out []string, what string, ok bool) {
	rl := runeLines(lines)
	areas := stampAreas(rl)
	ai := -1
	for i, a := range areas {
		if (!bottom && a.marker == edge) || (bottom && edge > a.marker && edge < a.end) {
			ai = i
		}
	}
	if ai < 0 {
		return nil, "", false
	}
	a := areas[ai]
	at := a.marker // the area's stamp line, afterwards
	moveMarker := func(mk, lo, hi, t int) ([]string, bool) {
		t = max(lo, min(t, hi)) // the stamp goes right above line t
		if t == mk || t == mk+1 {
			return nil, false
		}
		if mk == a.marker {
			at = t
			if t > mk {
				at = t - 1
			}
		}
		var out []string
		for i, l := range lines {
			if i == t {
				out = append(out, lines[mk])
			}
			if i != mk {
				out = append(out, l)
			}
		}
		if t == len(lines) {
			out = append(out, lines[mk])
		}
		return out, true
	}
	if !bottom {
		lo := 0
		if ai > 0 {
			lo = areas[ai-1].marker + 1
		}
		t := r
		if r > a.marker {
			t = r + 1
		}
		out, ok = moveMarker(a.marker, lo, a.end, t)
	} else if a.kind == skText || a.kind == skDiagram {
		// a text block runs to the next stamp: its bottom moves with that stamp
		if ai+1 >= len(areas) {
			return nil, "", false
		}
		next := areas[ai+1]
		out, ok = moveMarker(next.marker, a.marker+1, next.end, r+1)
	} else {
		// a title or footer owns its paragraph: the blank line under it moves
		from, _ := a.own(rl)
		switch {
		case r > edge: // later: the blank lines down to r go, so the paragraphs join
			for i, l := range lines {
				if i >= edge && i <= min(r, a.end-1) && strings.TrimSpace(l) == "" {
					ok = true
					continue
				}
				out = append(out, l)
			}
		case r < edge: // earlier: a blank line at r ends it
			r = max(r, from+1)
			if r >= edge {
				return nil, "", false
			}
			out = append(append(append(out, lines[:r]...), ""), lines[r:]...)
			ok = true
		}
	}
	if !ok {
		return nil, "", false
	}
	// what the area holds now
	nl := runeLines(out)
	for _, b := range stampAreas(nl) {
		if b.marker != at {
			continue
		}
		f, t := b.own(nl)
		if t <= f {
			what = stampKinds[a.kind].sym + "  The " + stampKinds[a.kind].name + " is empty now."
		} else {
			what = fmt.Sprintf("%s  The %s holds lines %d–%d now.", stampKinds[a.kind].sym, stampKinds[a.kind].name, f+1, t)
		}
	}
	if what == "" {
		what = stampKinds[a.kind].sym + "  Moved the " + stampKinds[a.kind].name + "'s edge."
	}
	return out, what, true
}

// stampDragMotion moves the edge with the mouse, live: the last move is
// taken back and the new one made, so the whole drag stays one undo step.
func (m *Model) stampDragMotion(ms tea.Mouse) tea.Cmd {
	d := m.sp().drag
	b := m.buf
	r := m.stampDragRow(ms.Y)
	out, what, ok := stampDragText(d.orig, d.row, d.bottom, r)
	if d.applied {
		b.TakeBack()
		d.applied = false
	}
	d.moved = true
	if !ok {
		b.Cursor = b.Clamp(d.cur)
		return nil
	}
	b.BreakUndo()
	setLines(b, out)
	b.BreakUndo()
	b.Cursor = b.Clamp(Pos{r, 0})
	d.applied, d.said = true, what
	m.say(what)
	return nil
}

// stampDragEnd lets go of the edge.
func (m *Model) stampDragEnd() tea.Cmd {
	s := m.sp()
	d := s.drag
	s.drag = nil
	m.dragging = false
	if d.applied {
		m.say(d.said + " Ctrl+Z takes it back.")
	} else if d.moved {
		m.say("The edge stays where it was: it cannot pass another stamp, and a text block runs to the next stamp.")
	}
	return nil
}
