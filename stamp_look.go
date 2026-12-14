package main

// ---- Stamper's look: a frame round every stamped area ----------------------------------
//
// The file stays plain text; only the drawing changes (the user asked, 12 Dec
// 2026, for "aesthetic tables, aesthetic borders around blocks of text"):
//
//	╔═ ◆ title ══════════ page 1 ═╗     a title: a double gold frame, its words bold
//	║        The Lighthouse        ║
//	╚══════════════════════════════╝
//	╭─ ¶ text ─────────────────────╮     a text block: a rounded frame
//	│   The keeper climbed …       │
//	╰──────────────────────────────╯
//	 ╬ table   ╭──────┬───────╮          a table: drawn with table lines,
//	           │ Fish │ Count │          its header bold over a double line
//	           ╞══════╪═══════╡
//	           │ Cod  │ 3     │
//	           ╰──────┴───────╯
//	┌╌ ◇ diagram ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌┐     a diagram: a dashed frame
//	╶┈ ▁ footer ┈┈┈┈ end of page 1 ┈╴     a footer: a dotted rule, its words dim
//
// The stamp's own line is the frame's top. The blank line under an area is
// its bottom (no blank line: the next stamp's top closes it). The frame's
// sides take two columns either side of the text (stampFrameW): the left in
// the gutter, the right after the text, so the zone keeps its width.

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

const (
	frNone = iota
	frTop
	frSide
	frBottom
)

type stampEdge struct{ tl, h, tr, v, bl, br string }

var stampEdges = []stampEdge{
	skTitle:   {"╔", "═", "╗", "║", "╚", "╝"},
	skText:    {"╭", "─", "╮", "│", "╰", "╯"},
	skTable:   {" ", " ", " ", " ", " ", " "}, // the table draws its own lines
	skDiagram: {"┌", "╌", "┐", "╎", "└", "┘"},
	skFooter:  {"╶", "┈", "╴", " ", "╶", "╴"},
}

// stampFrames works out each line's place in its frame.
func stampFrames(s *stampState, lines [][]rune, areas []stampArea) {
	n := len(lines)
	s.roles = make([]int8, n+1) // row n: past the end of the file
	s.trole = make([]int8, n+1)
	s.tab = make([]int, n+1)
	for _, a := range areas {
		from, to := a.own(lines)
		s.roles[a.marker] = frTop
		side := from
		if a.kind == skText || a.kind == skDiagram {
			side = a.marker + 1 // blank lines inside a text block are inside its frame
		}
		for r := side; r < to; r++ {
			s.roles[r] = frSide
			s.kinds[r] = int8(a.kind)
		}
		closing := max(to, a.marker+1)
		if to <= from && a.kind != skFooter && closing < n && blankLine(lines[closing]) &&
			(closing+1 == n || closing+1 < a.end && blankLine(lines[closing+1])) {
			// an empty area: the blank line under its stamp is its inside, where
			// the words go, and the frame closes on the line after
			s.roles[closing] = frSide
			s.kinds[closing] = int8(a.kind)
			closing++
		}
		if closing < a.end && closing < n && blankLine(lines[closing]) || closing == n {
			// the blank line under it is the frame's bottom; the last area in the
			// file closes on the row past the end, so its frame is never left open
			s.roles[closing] = frBottom
			s.kinds[closing] = int8(a.kind)
		}
		if a.kind == skTable && to > from {
			s.tab[a.marker] = from
			s.tab[closing] = from
			head := to-from > 1 && dashCells(splitPipes(string(lines[from+1])))
			for r := from; r < to; r++ {
				s.tab[r] = from
				switch {
				case head && r == from:
					s.trole[r] = 1
				case head && r == from+1:
					s.trole[r] = 2
				default:
					s.trole[r] = 3
				}
			}
		}
	}
}

// stampFrameW is the room each side of the text the frames take.
func (m *Model) stampFrameW() int {
	if m.inStamp() && m.stampFileOK() {
		return 2
	}
	return 0
}

func stampEdgeColor(kind int) string { return mixHex(cBG, stampKinds[kind].color, 0.62) }

// stampEdgeLeft / stampEdgeRight are line r's two cells of frame, coloured (bg: the row's).
func (m *Model) stampEdgeLeft(r int, bg string) string {
	return m.stampEdgeSide(r, bg, true)
}

func (m *Model) stampEdgeRight(r int, bg string) string {
	return m.stampEdgeSide(r, bg, false)
}

func (m *Model) stampEdgeSide(r int, bg string, left bool) string {
	s := m.stampLook()
	if r < 0 || r >= len(s.roles) || s.roles[r] == frNone || s.kinds[r] < 0 {
		return sgr(cText, bg, false, false, false) + "  "
	}
	k := int(s.kinds[r])
	e := stampEdges[k]
	var a, b string
	switch s.roles[r] {
	case frTop:
		a, b = e.tl, e.h
		if !left {
			a, b = e.h, e.tr
		}
	case frBottom:
		a, b = e.bl, e.h
		if !left {
			a, b = e.h, e.br
		}
	default:
		a, b = e.v, " "
		if !left {
			a, b = " ", e.v
		}
	}
	return sgr(stampEdgeColor(k), bg, false, false, false) + a + b
}

// stampBand draws a stamp's line, tw wide: the top of its frame, with the
// stamp's symbol and name, and the page it is on.
func (m *Model) stampBand(sb *strings.Builder, line []rune, kind, r, tw int) {
	s := m.stampLook()
	k := stampKinds[kind]
	e := stampEdges[kind]
	edge := stampEdgeColor(kind)
	tint := mixHex(cBG, k.color, 0.2)
	// The stamp's symbol on both sides of its name, each in its own cell
	// (iconGap, modes.go), so the label is the same on both sides: " ◆·title·◆ ".
	words := " " + strings.Replace(strings.TrimSpace(string(line)), " ", iconGap, 1) + iconGap + k.sym + " "
	if m.left > 0 {
		words = ""
	}
	if kind == skTable {
		m.stampTableTop(sb, words, r, tw)
		return
	}
	label := ""
	switch kind {
	case skTitle:
		label = fmt.Sprintf(" page %d ", s.pages[r])
	case skFooter:
		label = fmt.Sprintf(" end of page %d ", s.pages[r])
	}
	ww := runewidth.StringWidth(words)
	if ww+1 > tw {
		words, ww = "", 0
	}
	lw := runewidth.StringWidth(label)
	if 1+ww+lw+1 > tw {
		label, lw = "", 0
	}
	used := 0
	if ww > 0 {
		sb.WriteString(sgr(edge, cBG, false, false, false) + e.h)
		sb.WriteString(sgr(k.color, tint, true, false, false) + words)
		used = 1 + ww
	}
	fill := tw - used - lw
	if lw > 0 {
		fill--
	}
	sb.WriteString(sgr(edge, cBG, false, false, false) + strings.Repeat(e.h, max(fill, 0)))
	if lw > 0 {
		sb.WriteString(sgr(k.color, cBG, false, true, false) + label)
		sb.WriteString(sgr(edge, cBG, false, false, false) + e.h)
	}
	sb.WriteString(m.stampEdgeRight(r, cBG))
	sb.WriteString(ansiReset)
	sb.WriteByte('\n')
}

// stampBottom draws the blank line under an area as the bottom of its frame.
func (m *Model) stampBottom(sb *strings.Builder, r, tw int, rowBG string) {
	s := m.stampLook()
	kind := int(s.kinds[r])
	if kind == skTable {
		m.stampTableBottom(sb, r, tw, rowBG)
		return
	}
	sb.WriteString(sgr(stampEdgeColor(kind), rowBG, false, false, false))
	sb.WriteString(strings.Repeat(stampEdges[kind].h, max(tw, 0)))
	sb.WriteString(m.stampEdgeRight(r, rowBG))
	sb.WriteString(ansiReset)
	sb.WriteByte('\n')
}

// stampTableRule is the line along the top or bottom of a table whose row is
// row: its | become corners and joins, the rest ─.
func stampTableRule(row []rune, l, mid, r string) string {
	var sb strings.Builder
	t := strings.TrimRight(string(row), " ")
	rs := []rune(t)
	last := -1
	for i, c := range rs {
		if c == '|' {
			last = i
		}
	}
	first := true
	for i, c := range rs {
		switch {
		case c == '|' && first:
			sb.WriteString(l)
			first = false
		case c == '|' && i == last:
			sb.WriteString(r)
		case c == '|':
			sb.WriteString(mid)
		case c == ' ' && first:
			sb.WriteRune(' ')
		default:
			sb.WriteString(strings.Repeat("─", max(runewidth.RuneWidth(c), 1)))
		}
	}
	return sb.String()
}

// stampTableAt is where table row r0 is drawn: its offset in the zone.
func (m *Model) stampTableAt(r0 int) int {
	if r0 <= 0 || r0 >= len(m.buf.Lines) {
		return 0
	}
	return m.rowOffset(r0, 0)
}

func (m *Model) stampTableTop(sb *strings.Builder, words string, r, tw int) {
	s := m.stampLook()
	k := stampKinds[skTable]
	tint := mixHex(cBG, k.color, 0.2)
	r0 := s.tab[r]
	rule := ""
	at := 0
	if r0 > 0 {
		rule = stampTableRule(m.buf.Lines[r0], "╭", "┬", "╮")
		at = m.stampTableAt(r0)
	}
	ww := runewidth.StringWidth(words)
	used := 0
	if ww > 0 && ww+1 <= at || rule == "" && ww <= tw {
		sb.WriteString(sgr(k.color, tint, true, false, false) + words)
		used = ww
	}
	if rule != "" && at >= used && at+runewidth.StringWidth(rule) <= tw {
		sb.WriteString(sgr(cText, cBG, false, false, false) + strings.Repeat(" ", at-used))
		sb.WriteString(sgr(stampEdgeColor(skTable), cBG, false, false, false) + rule)
		used = at + runewidth.StringWidth(rule)
	}
	sb.WriteString(sgr(cText, cBG, false, false, false) + strings.Repeat(" ", max(tw-used, 0)))
	sb.WriteString(m.stampEdgeRight(r, cBG))
	sb.WriteString(ansiReset)
	sb.WriteByte('\n')
}

func (m *Model) stampTableBottom(sb *strings.Builder, r, tw int, rowBG string) {
	s := m.stampLook()
	r0 := s.tab[r]
	used := 0
	if r0 > 0 && r > r0 {
		rule := stampTableRule(m.buf.Lines[r-1], "╰", "┴", "╯")
		at := m.stampTableAt(r0)
		if at >= 0 && at+runewidth.StringWidth(rule) <= tw {
			sb.WriteString(sgr(cText, rowBG, false, false, false) + strings.Repeat(" ", at))
			sb.WriteString(sgr(stampEdgeColor(skTable), rowBG, false, false, false) + rule)
			used = at + runewidth.StringWidth(rule)
		}
	}
	sb.WriteString(sgr(cText, rowBG, false, false, false) + strings.Repeat(" ", max(tw-used, 0)))
	sb.WriteString(m.stampEdgeRight(r, rowBG))
	sb.WriteString(ansiReset)
	sb.WriteByte('\n')
}

// stampGlyph is how letter c of line r is drawn: a table's | and - as table
// lines; a title bold in gold, a footer dim and slanted. ok false: as it is.
func (m *Model) stampGlyph(r, c int, line []rune, cl *cell) (string, bool) {
	s := m.stampLook()
	if r >= len(s.kinds) || s.kinds[r] < 0 || s.roles[r] != frSide {
		return "", false
	}
	switch int(s.kinds[r]) {
	case skTitle:
		cl.fg, cl.bold = stampKinds[skTitle].color, true
	case skFooter:
		cl.fg, cl.italic = mixHex(cBG, cText, 0.6), true
	case skTable:
		ch := line[c]
		role := s.trole[r]
		edge := stampEdgeColor(skTable)
		if role == 1 && ch != '|' {
			cl.bold, cl.fg = true, stampKinds[skTable].color
		}
		first, last := firstLast(line, '|')
		switch {
		case role == 2 && ch == '|':
			cl.fg = edge
			switch c {
			case first:
				return "╞", true
			case last:
				return "╡", true
			}
			return "╪", true
		case role == 2 && (ch == '-' || ch == ':'):
			cl.fg = edge
			return "═", true
		case ch == '|' && (c == 0 || line[c-1] != '\\'):
			cl.fg = edge
			return "│", true
		}
	}
	return "", false
}

// firstLast are the first and last places of x in line (-1: none).
func firstLast(line []rune, x rune) (int, int) {
	f, l := -1, -1
	for i, c := range line {
		if c == x {
			if f < 0 {
				f = i
			}
			l = i
		}
	}
	return f, l
}

// stampRole is line r's place in its frame (frNone outside Stamper).
func (m *Model) stampRole(r int) int {
	if m.stampFrameW() == 0 {
		return frNone
	}
	s := m.stampLook()
	if r < 0 || r >= len(s.roles) {
		return frNone
	}
	return int(s.roles[r])
}

// stampOffset: on a stamp's line the cursor sits on the stamp's name, where
// the top of the frame draws it, not where centring would put it.
func (m *Model) stampOffset(r int) (int, bool) {
	if m.stampFrameW() == 0 || r < 0 || r >= len(m.buf.Lines) {
		return 0, false
	}
	k, ok := stampMarker(m.buf.Lines[r])
	if !ok {
		return 0, false
	}
	lead := len([]rune(string(m.buf.Lines[r]))) - len([]rune(strings.TrimLeft(string(m.buf.Lines[r]), " \t")))
	if k == skTable {
		return max(1-lead, 0), true
	}
	return max(2-lead, 0), true
}
