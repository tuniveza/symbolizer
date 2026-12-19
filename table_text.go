package main

// ---- Text tables: centred as one block, lined up -----------------------------------------
//
// A table written as text (rows of | cells |, as Markdown and Stamper's ╬
// tables keep them) is shown and kept tidy (the owner asked, 14 Dec 2026:
// "centered correctly, spaced correctly, symmetrized correctly"):
//
//   - on centred lines its rows share one left edge: the block of rows is
//     centred as a whole, so its | line up down the table instead of each row
//     being centred by itself;
//   - when the cursor leaves a table, its rows are lined up: each column as
//     wide as its widest cell, one space each side, the dashes under the
//     header as wide as the column, and :--: / --: kept (cells then sit in
//     the middle / on the right). Ctrl+Z puts it back as it was.
//
// Lined up are Markdown tables (a line of dashes under the first row) in
// prose files, and every ╬ table in Stamper.

import (
	"strings"
)

type tableTidy struct {
	b     *Buffer // the buffer the cursor was in a table of
	row   int     // the line it was on
	shift tableShift
}

// tableShift keeps each table row's shared offset until the text or the zone changes.
type tableShift struct {
	b       *Buffer
	ver, tw int
	at      map[int]int // row -> offset (-1: none)
}

// pipeRow: is l a row of a text table (it starts with |, after any spaces).
func pipeRow(l []rune) bool {
	for _, c := range l {
		switch c {
		case ' ', '\t':
			continue
		case '|':
			return true
		}
		return false
	}
	return false
}

// pipeSpan is the run of table rows around row r: from, to (to not included).
func pipeSpan(lines [][]rune, r int) (int, int) {
	if r < 0 || r >= len(lines) || !pipeRow(lines[r]) {
		return r, r
	}
	from, to := r, r+1
	for from > 0 && pipeRow(lines[from-1]) {
		from--
	}
	for to < len(lines) && pipeRow(lines[to]) {
		to++
	}
	return from, to
}

// tableOffset is the offset every row of row r's table shares on centred
// lines: the widest row in the middle. ok false: r is not in a table of two
// rows or more, or it does not fit.
func (m *Model) tableOffset(r int) (int, bool) {
	b := m.buf
	if r < 0 || r >= len(b.Lines) || !pipeRow(b.Lines[r]) {
		return 0, false
	}
	tw := m.textWidth()
	c := &m.tidy.shift
	if c.b != b || c.ver != b.Version() || c.tw != tw || c.at == nil {
		*c = tableShift{b: b, ver: b.Version(), tw: tw, at: map[int]int{}}
	}
	v, ok := c.at[r]
	if !ok {
		from, to := pipeSpan(b.Lines, r)
		v = -1
		if to-from >= 2 {
			w := 0
			for i := from; i < to; i++ {
				l := []rune(strings.TrimRight(string(b.Lines[i]), " \t"))
				w = max(w, colToX(l, len(l)))
			}
			if w < tw-1 {
				v = (tw - 1 - w) / 2
			}
		}
		for i := from; i < to; i++ {
			c.at[i] = v
		}
	}
	return max(v, 0), v >= 0
}

// tidyBlock is the table at row r that gets lined up: from, to, ok.
func (m *Model) tidyBlock(r int) (int, int, bool) {
	lines := m.buf.Lines
	from, to := pipeSpan(lines, r)
	if to-from < 2 {
		return 0, 0, false
	}
	if m.inStamp() && m.stampFileOK() && from > 0 {
		if k, ok := stampMarker(lines[from-1]); ok && k == skTable {
			return from, to, true // a ╬ table
		}
	}
	if !m.proseFile() || !dashCells(splitPipes(string(lines[from+1]))) {
		return 0, 0, false
	}
	return from, to, true // a Markdown table
}

// proseFile: text, Markdown or .stamped, where text tables are lined up.
func (m *Model) proseFile() bool {
	if stampedPath(m.buf.Path) {
		return true
	}
	switch m.hl.Name {
	case "Text", "Markdown", "plaintext", "markdown":
		return true
	}
	return false
}

// tableTidyCheck runs after every key and click: a table the cursor has
// just left is lined up.
func (m *Model) tableTidyCheck() {
	b := m.buf
	if b == nil || b.Binary || (m.mode != 0 && !m.inStamp()) || m.stampTableOn() {
		m.tidy.b = nil
		return
	}
	cur := b.Cursor.Row
	if t := m.tidy; t.b == b && t.row != cur && t.row < len(b.Lines) {
		if from, to, ok := m.tidyBlock(t.row); ok && (cur < from || cur >= to) {
			m.lineUpTable(from, to)
		}
	}
	m.tidy.b = nil
	if _, _, ok := m.tidyBlock(cur); ok {
		m.tidy.b, m.tidy.row = b, cur
	}
}

// lineUpTable writes rows from..to lined up. Nothing changes if they are already.
func (m *Model) lineUpTable(from, to int) {
	b := m.buf
	rows := make([]string, 0, to-from)
	for r := from; r < to; r++ {
		rows = append(rows, string(b.Lines[r]))
	}
	l := b.Lines[from]
	lead := string(l[:len(l)-len([]rune(strings.TrimLeft(string(l), " \t")))])
	want := parseStampGrid(rows).text()
	for i := range want {
		want[i] = lead + want[i]
	}
	if strings.Join(want, "\n") == strings.Join(rows, "\n") {
		return
	}
	cur, anchor, wc := b.Cursor, b.Anchor, b.WantCol
	b.BreakUndo()
	b.Change(Pos{from, 0}, Pos{to - 1, len(b.Lines[to-1])}, strings.Join(want, "\n"), "")
	b.BreakUndo()
	if len(want) == to-from { // the same rows: the cursor, outside them, stays where it is
		b.Cursor, b.Anchor, b.WantCol = b.Clamp(cur), anchor, wc
	}
}
