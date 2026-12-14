package main

// ---- Stamper's table editor -----------------------------------------------------------
//
// A ╬ table area is kept in the .stamped file as a pipe table:
//
//	╬ table
//	| Name | Picture          | Mark |
//	|------|------------------|------|
//	| Ann  | ![cat](x.images/cat.png) | ★    |
//
// (the line of dashes: the first row is a header). Alt+3 on a table opens
// it here as a grid. Every change is written straight back into the text,
// lined up, so Ctrl+Z works as in the text and the file is always whole.
// Pictures are copied next to the .stamped file, into "<name>.images", and
// show in the grid as ▨ and their name.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

type stampGrid struct {
	cells [][]string
	head  bool   // the first row is a header
	align []int8 // per column, from the line of dashes: 0 as typed (left), 1 :--, 2 :--:, 3 --:
}

// dashAlign is how a cell of the line of dashes says its column sits.
func dashAlign(c string) int8 {
	l, r := strings.HasPrefix(c, ":"), strings.HasSuffix(c, ":") && len(c) > 1
	switch {
	case l && r:
		return 2
	case r:
		return 3
	case l:
		return 1
	}
	return 0
}

// alignOf is column c's alignment (0 when the columns changed since).
func (g stampGrid) alignOf(c int) int8 {
	if len(g.align) != g.cols() || c >= len(g.align) {
		return 0
	}
	return g.align[c]
}

// dashes is the line of dashes' cell for column c, w wide plus its two spaces.
func (g stampGrid) dashes(c, w int) string {
	switch g.alignOf(c) {
	case 1:
		return ":" + strings.Repeat("-", w+1)
	case 2:
		return ":" + strings.Repeat("-", w) + ":"
	case 3:
		return strings.Repeat("-", w+1) + ":"
	}
	return strings.Repeat("-", w+2)
}

// padAlign is s made w wide: on the left, in the middle (the spare space
// split evenly, the odd one on the right) or on the right.
func padAlign(s string, w int, a int8) string {
	n := max(w-runewidth.StringWidth(s), 0)
	switch a {
	case 2:
		return strings.Repeat(" ", n/2) + s + strings.Repeat(" ", n-n/2)
	case 3:
		return strings.Repeat(" ", n) + s
	}
	return s + strings.Repeat(" ", n)
}

var stampPicRe = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]*)\)`)

// cellShow is a cell as the grid and the codex show it: a picture as ▨ and its name.
func cellShow(s string) string {
	return stampPicRe.ReplaceAllStringFunc(s, func(p string) string {
		sm := stampPicRe.FindStringSubmatch(p)
		name := sm[1]
		if name == "" {
			name = filepath.Base(sm[2])
		}
		return "▨ " + name
	})
}

func splitPipes(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var out []string
	var cur strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch {
		case rs[i] == '\\' && i+1 < len(rs) && rs[i+1] == '|':
			cur.WriteRune('|')
			i++
		case rs[i] == '|':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(rs[i])
		}
	}
	return append(out, strings.TrimSpace(cur.String()))
}

func dashCells(cells []string) bool {
	for _, c := range cells {
		c = strings.Trim(c, ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

func parseStampGrid(lines []string) stampGrid {
	var g stampGrid
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		cells := splitPipes(l)
		if i == 1 && len(g.cells) == 1 && dashCells(cells) {
			g.head = true
			for _, c := range cells {
				g.align = append(g.align, dashAlign(c))
			}
			continue
		}
		g.cells = append(g.cells, cells)
	}
	if len(g.cells) == 0 {
		g.cells = [][]string{{""}}
	}
	g.even()
	return g
}

// even gives every row as many cells as the widest.
func (g *stampGrid) even() {
	n := 1
	for _, r := range g.cells {
		n = max(n, len(r))
	}
	for i, r := range g.cells {
		for len(r) < n {
			r = append(r, "")
		}
		g.cells[i] = r
	}
	for len(g.align) > 0 && len(g.align) < n {
		g.align = append(g.align, 0)
	}
}

func (g stampGrid) cols() int { return len(g.cells[0]) }

func (g stampGrid) widths(show func(string) string, least int) []int {
	w := make([]int, g.cols())
	for c := range w {
		w[c] = least
		for _, r := range g.cells {
			w[c] = max(w[c], runewidth.StringWidth(show(r[c])))
		}
	}
	return w
}

func padCell(s string, w int) string {
	return s + strings.Repeat(" ", max(w-runewidth.StringWidth(s), 0))
}

// text is the table as the file keeps it: a pipe table, lined up.
func (g stampGrid) text() []string {
	esc := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
	w := g.widths(esc, 3)
	row := func(cells []string) string {
		var sb strings.Builder
		sb.WriteString("|")
		for c, s := range cells {
			sb.WriteString(" " + padAlign(esc(s), w[c], g.alignOf(c)) + " |")
		}
		return sb.String()
	}
	var out []string
	for i, r := range g.cells {
		out = append(out, row(r))
		if i == 0 && g.head {
			var sb strings.Builder
			sb.WriteString("|")
			for c := range w {
				sb.WriteString(g.dashes(c, w[c]) + "|")
			}
			out = append(out, sb.String())
		}
	}
	return out
}

// boxed is the table drawn with box lines, as the codex shows it: rounded
// corners, and a double line under the header.
func (g stampGrid) boxed() []string {
	w := g.widths(cellShow, 1)
	rule := func(l, line, mid, r string) string {
		var sb strings.Builder
		sb.WriteString(l)
		for c := range w {
			if c > 0 {
				sb.WriteString(mid)
			}
			sb.WriteString(strings.Repeat(line, w[c]+2))
		}
		return sb.String() + r
	}
	out := []string{rule("╭", "─", "┬", "╮")}
	for i, r := range g.cells {
		var sb strings.Builder
		sb.WriteString("│")
		for c, s := range r {
			sb.WriteString(" " + padAlign(cellShow(s), w[c], g.alignOf(c)) + " │")
		}
		out = append(out, sb.String())
		if i == 0 && g.head && len(g.cells) > 1 {
			out = append(out, rule("╞", "═", "╪", "╡"))
		}
	}
	return append(out, rule("╰", "─", "┴", "╯"))
}

// pictures are the files the table's pictures point at, in order.
func (g stampGrid) pictures() []string {
	var out []string
	for _, r := range g.cells {
		for _, s := range r {
			for _, sm := range stampPicRe.FindAllStringSubmatch(s, -1) {
				out = append(out, sm[2])
			}
		}
	}
	return out
}

// ---- the editor ------------------------------------------------------------------------------

type stampTable struct {
	marker  int  // the table's stamp line
	r, c    int  // the chosen cell
	writing bool // typing into the chosen cell
	at      int  // where in the cell's words (runes) while writing
	syms    bool // the symbol strip is open
	sym     int
	top     int // the first row on screen
	hits    []stampHit
}

type stampHit struct{ x0, x1, y, r, c int }

// stampSymbols are the symbols Alt+S offers.
var stampSymbols = []string{"★", "☆", "✓", "✗", "●", "○", "◆", "◇", "■", "□", "▲", "▼", "►", "◄", "♥", "♦", "♣", "♠",
	"☀", "☁", "☂", "☺", "⚑", "⚠", "✦", "✎", "☐", "☑", "→", "←", "↑", "↓", "↔", "∞", "±", "×", "÷", "°", "€", "£", "§", "¶", "†", "•", "…", "—"}

func (m *Model) stampTableOpen(marker int) tea.Cmd {
	s := m.sp()
	s.tbl = &stampTable{marker: marker}
	m.buf.ClearSelect()
	m.say("╬  Table editor. Type to write · arrows move · Alt+arrows add a row or column · the keys are at the bottom · Esc back to the text.")
	return nil
}

// tblLines is where the table's rows are in the text: from, to.
func (m *Model) tblLines() (int, int) {
	t := m.stamp.tbl
	lines := m.buf.Lines
	if t.marker >= len(lines) {
		return len(lines), len(lines)
	}
	if k, ok := stampMarker(lines[t.marker]); !ok || k != skTable {
		return t.marker + 1, t.marker + 1
	}
	for _, a := range stampAreas(lines) {
		if a.marker == t.marker {
			return a.own(lines)
		}
	}
	return t.marker + 1, t.marker + 1
}

func (m *Model) tblGrid() stampGrid {
	from, to := m.tblLines()
	var rows []string
	for r := from; r < to; r++ {
		rows = append(rows, string(m.buf.Lines[r]))
	}
	g := parseStampGrid(rows)
	t := m.stamp.tbl
	t.r = min(max(t.r, 0), len(g.cells)-1)
	t.c = min(max(t.c, 0), g.cols()-1)
	return g
}

// tblWrite writes g back into the text, lined up. kind joins typing into one undo.
func (m *Model) tblWrite(g stampGrid, kind string) {
	b := m.buf
	from, to := m.tblLines()
	text := strings.Join(g.text(), "\n")
	if kind == "" {
		b.BreakUndo()
	}
	if to > from {
		b.Change(Pos{from, 0}, Pos{to - 1, len(b.Lines[to-1])}, text, kind)
	} else {
		mk := m.stamp.tbl.marker
		b.Change(Pos{mk, len(b.Lines[mk])}, Pos{mk, len(b.Lines[mk])}, "\n"+text, kind)
	}
	b.Cursor = b.Clamp(Pos{m.stamp.tbl.marker, 0})
	b.ClearSelect()
}

func (m *Model) stampTableClose() {
	t := m.stamp.tbl
	if from, to := m.tblLines(); to > from {
		m.lineUpTable(from, to) // back in the text, lined up (table_text.go)
	}
	m.stamp.tbl = nil
	m.buf.Cursor = m.buf.Clamp(Pos{t.marker + 1, 0})
	m.ensureVisible()
	m.say("Back to the text.")
}

func typed(k tea.Key) string {
	if k.Text == "" || k.Mod.Contains(tea.ModCtrl) || k.Mod.Contains(tea.ModAlt) {
		return ""
	}
	for _, r := range k.Text {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return k.Text
}

func (m *Model) stampTableKey(k tea.Key) tea.Cmd {
	t := m.stamp.tbl
	from, _ := m.tblLines()
	if k2, ok := stampMarker(m.buf.Lines[min(t.marker, len(m.buf.Lines)-1)]); !ok || k2 != skTable || from > len(m.buf.Lines) {
		m.stamp.tbl = nil // the table went (undo took it back)
		return nil
	}
	g := m.tblGrid()
	name := keyName(k)
	cell := []rune(g.cells[t.r][t.c])
	t.at = min(max(t.at, 0), len(cell))
	setCell := func(rs []rune, kind string) {
		g.cells[t.r][t.c] = string(rs)
		m.tblWrite(g, kind)
	}
	if t.syms {
		switch name {
		case "left":
			t.sym = (t.sym + len(stampSymbols) - 1) % len(stampSymbols)
		case "right":
			t.sym = (t.sym + 1) % len(stampSymbols)
		case "enter", "space":
			sym := []rune(stampSymbols[t.sym])
			if !t.writing {
				t.at = len(cell)
			}
			rs := append(append(append([]rune{}, cell[:t.at]...), sym...), cell[t.at:]...)
			t.at += len(sym)
			setCell(rs, "")
			m.say("Put in " + stampSymbols[t.sym] + ". Enter puts in another · Esc closes the symbols.")
		case "esc", "alt+s":
			t.syms = false
			m.say("")
		}
		return nil
	}
	if t.writing {
		switch name {
		case "esc", "enter":
			t.writing = false
			if name == "enter" && t.r+1 < len(g.cells) {
				t.r++
			}
			return nil
		case "tab", "up", "down":
			t.writing = false
		case "left":
			t.at = max(t.at-1, 0)
			return nil
		case "right":
			t.at = min(t.at+1, len(cell))
			return nil
		case "home":
			t.at = 0
			return nil
		case "end":
			t.at = len(cell)
			return nil
		case "backspace":
			if t.at > 0 {
				setCell(append(append([]rune{}, cell[:t.at-1]...), cell[t.at:]...), "table")
				t.at--
			}
			return nil
		case "delete":
			if t.at < len(cell) {
				setCell(append(append([]rune{}, cell[:t.at]...), cell[t.at+1:]...), "table")
			}
			return nil
		default:
			if s := typed(k); s != "" {
				rs := []rune(s)
				setCell(append(append(append([]rune{}, cell[:t.at]...), rs...), cell[t.at:]...), "table")
				t.at += len(rs)
				return nil
			}
		}
	}
	rows, cols := len(g.cells), g.cols()
	blankRow := func() []string { return make([]string, cols) }
	switch name {
	case "esc":
		m.stampTableClose()
	case "up":
		t.r = max(t.r-1, 0)
	case "down":
		t.r = min(t.r+1, rows-1)
	case "left":
		t.c = max(t.c-1, 0)
	case "right":
		t.c = min(t.c+1, cols-1)
	case "home":
		t.c = 0
	case "end":
		t.c = cols - 1
	case "tab":
		if t.c+1 < cols {
			t.c++
		} else if t.r+1 < rows {
			t.r, t.c = t.r+1, 0
		} else { // Tab on the last cell: a new row
			g.cells = append(g.cells, blankRow())
			t.r, t.c = t.r+1, 0
			m.tblWrite(g, "")
		}
	case "shift+tab":
		if t.c > 0 {
			t.c--
		} else if t.r > 0 {
			t.r, t.c = t.r-1, cols-1
		}
	case "enter":
		t.writing, t.at = true, len(cell)
	case "backspace":
		t.writing = true
		if len(cell) > 0 {
			setCell(cell[:len(cell)-1], "table")
		}
		t.at = len(cell) - 1
	case "delete":
		setCell(nil, "")
		m.say("Cell emptied. Ctrl+Z brings it back.")
	case "alt+down", "alt+up":
		at := t.r + 1
		if name == "alt+up" {
			at = t.r
		}
		g.cells = append(g.cells[:at], append([][]string{blankRow()}, g.cells[at:]...)...)
		t.r = at
		m.tblWrite(g, "")
	case "alt+right", "alt+left":
		at := t.c + 1
		if name == "alt+left" {
			at = t.c
		}
		for i, r := range g.cells {
			g.cells[i] = append(r[:at], append([]string{""}, r[at:]...)...)
		}
		t.c = at
		m.tblWrite(g, "")
	case "alt+shift+up", "alt+shift+down":
		to := t.r - 1
		if name == "alt+shift+down" {
			to = t.r + 1
		}
		if to >= 0 && to < rows {
			g.cells[t.r], g.cells[to] = g.cells[to], g.cells[t.r]
			t.r = to
			m.tblWrite(g, "")
		}
	case "alt+shift+left", "alt+shift+right":
		to := t.c - 1
		if name == "alt+shift+right" {
			to = t.c + 1
		}
		if to >= 0 && to < cols {
			for _, r := range g.cells {
				r[t.c], r[to] = r[to], r[t.c]
			}
			t.c = to
			m.tblWrite(g, "")
		}
	case "alt+d":
		if rows == 1 {
			g.cells[0] = blankRow()
		} else {
			g.cells = append(g.cells[:t.r], g.cells[t.r+1:]...)
		}
		m.tblWrite(g, "")
		m.say("Row deleted. Ctrl+Z brings it back.")
	case "alt+shift+d":
		for i, r := range g.cells {
			if cols == 1 {
				g.cells[i] = []string{""}
			} else {
				g.cells[i] = append(r[:t.c], r[t.c+1:]...)
			}
		}
		m.tblWrite(g, "")
		m.say("Column deleted. Ctrl+Z brings it back.")
	case "ctrl+d":
		cp := append([]string{}, g.cells[t.r]...)
		g.cells = append(g.cells[:t.r+1], append([][]string{cp}, g.cells[t.r+1:]...)...)
		t.r++
		m.tblWrite(g, "")
	case "alt+h":
		g.head = !g.head
		m.tblWrite(g, "")
		if g.head {
			m.say("The first row is the header.")
		} else {
			m.say("No header row.")
		}
	case "alt+i":
		return m.ask(pStampImage, "Picture for this cell (any format, Tab completes): ", "")
	case "alt+s":
		t.syms = true
		m.say("Symbols: Left / Right choose · Enter puts it in the cell · Esc closes.")
	case "ctrl+z", "ctrl+y":
		if name == "ctrl+z" {
			m.buf.Undo()
		} else {
			m.buf.Redo()
		}
		m.buf.Cursor = m.buf.Clamp(Pos{t.marker, 0})
		m.buf.ClearSelect()
	default:
		if s := typed(k); s != "" { // typing writes on at the end of the cell
			t.writing = true
			rs := append(append([]rune{}, cell...), []rune(s)...)
			setCell(rs, "table")
			t.at = len(rs)
		}
	}
	return nil
}

// stampUseImage puts picture path in the chosen cell, copied next to the file.
func (m *Model) stampUseImage(path string) tea.Cmd {
	if m.stamp == nil || m.stamp.tbl == nil {
		return nil
	}
	if _, ok := loadPicture(path); !ok {
		m.sayErr("That is not a picture sy can show (PNG, JPEG, GIF, WebP…). Nothing changed.")
		return nil
	}
	link := path
	if m.buf.Path != "" && !m.buf.Draft {
		stem := strings.TrimSuffix(filepath.Base(m.buf.Path), filepath.Ext(m.buf.Path))
		dir := filepath.Join(filepath.Dir(m.buf.Path), stem+".images")
		name, err := copyInto(dir, path)
		if err != nil {
			m.sayErr("Could not take that picture: " + err.Error())
			return nil
		}
		link = filepath.Join(stem+".images", name)
	}
	g := m.tblGrid()
	t := m.stamp.tbl
	base := filepath.Base(link)
	pic := "![" + strings.TrimSuffix(base, filepath.Ext(base)) + "](" + link + ")"
	cell := g.cells[t.r][t.c]
	if strings.TrimSpace(cell) != "" {
		cell += " "
	}
	g.cells[t.r][t.c] = cell + pic
	m.tblWrite(g, "")
	m.say("▨  Picture put in the cell (a copy is kept next to the file). In the codex it shows under the table.")
	return nil
}

// copyInto copies file path into dir (made if needed) and gives its name there.
func copyInto(dir, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for n := 2; ; n++ {
		dst := filepath.Join(dir, name)
		old, err := os.ReadFile(dst)
		if os.IsNotExist(err) {
			break
		}
		if err == nil && string(old) == string(data) {
			return name, nil // the same picture is there already
		}
		name = stem + "-" + itoa(n) + ext
	}
	return name, os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

// ---- drawing --------------------------------------------------------------------------------

func (m *Model) stampTableOn() bool { return m.inStamp() && m.stamp != nil && m.stamp.tbl != nil }

func (m *Model) stampTableHere(y int) bool {
	return m.stampTableOn() && !m.help && m.prompt == pNone && y >= textTop && y < textTop+m.textHeight()
}

// stampTableRows draws the table editor, h rows high, over the text.
func (m *Model) stampTableRows(h int) []string {
	t := m.stamp.tbl
	g := m.tblGrid()
	w := m.width
	green := stampKinds[skTable].color
	dim := mixHex(cBG, cText, 0.55)
	line := mixHex(cBG, green, 0.55)
	row := func(parts ...string) string { return strings.Join(parts, "") }
	pad := func(s string, used int) string {
		return s + sgr(cText, cBG, false, false, false) + strings.Repeat(" ", max(w-used, 0)) + ansiReset
	}
	var out []string
	t.hits = t.hits[:0]

	head := " ╬ Table · " + plural(len(g.cells), "row") + " × " + plural(g.cols(), "column") + " · line " + itoa(t.marker+1)
	if t.writing {
		head += " · writing"
	}
	head = codexClip(head, w)
	out = append(out, pad(row(sgr(green, mixHex(cBG, green, 0.18), true, false, false), head), runewidth.StringWidth(head)))

	keys := []string{
		" Type to write · Enter write / done · arrows or Tab move · Delete empty the cell · Esc back to the text",
		" Alt+arrows add a row / column · Alt+Shift+arrows move it · Alt+D delete row · Alt+Shift+D delete column · Ctrl+D copy row · Alt+H header · Alt+I picture · Alt+S symbol · Ctrl+Z undo",
	}
	foot := 2
	if t.syms {
		foot = 3
	}
	body := max(h-1-foot, 1)

	ws := g.widths(cellShow, 3)
	maxW := max((w-2)/max(g.cols(), 1)-3, 6)
	for c := range ws {
		ws[c] = min(ws[c], max(maxW, 12))
	}
	// the table sits in the middle of the screen, across and down
	total := 3 + g.cols() - 1
	for c := range ws {
		total += ws[c] + 2
	}
	off := max((w-total)/2, 0)
	lead := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", off)
	rule := func(l, h, mid, r string) string {
		var sb strings.Builder
		sb.WriteString(lead + sgr(line, cBG, false, false, false) + " " + l)
		used := off + 2
		for c := range ws {
			if c > 0 {
				sb.WriteString(mid)
				used++
			}
			sb.WriteString(strings.Repeat(h, ws[c]+2))
			used += ws[c] + 2
		}
		sb.WriteString(r)
		return pad(sb.String(), used+1)
	}
	var grid []string
	var gridRow []int // the table row each grid line shows (-1: a rule)
	grid = append(grid, rule("╭", "─", "┬", "╮"))
	gridRow = append(gridRow, -1)
	for i, r := range g.cells {
		var sb strings.Builder
		sb.WriteString(lead + sgr(line, cBG, false, false, false) + " │")
		x := off + 2
		for c, s := range r {
			shown := []rune(cellShow(s))
			chosen := i == t.r && c == t.c
			fg, bg := cText, cBG
			bold := g.head && i == 0
			if bold {
				bg = mixHex(cBG, green, 0.12)
			}
			if chosen {
				fg, bg = cBG, cEmber
				if t.writing {
					fg, bg = cText, mixHex(cBG, cEmber, 0.35)
				}
			}
			text := string(shown)
			if chosen && t.writing {
				// the writing place, shown as a bar between letters (words with pictures: at the end)
				raw := []rune(s)
				if string(raw) == string(shown) {
					text = string(raw[:min(t.at, len(raw))]) + "▏" + string(raw[min(t.at, len(raw)):])
				} else {
					text += "▏"
				}
			}
			if runewidth.StringWidth(text) > ws[c] {
				text = runewidth.Truncate(text, ws[c], "…")
			}
			sb.WriteString(sgr(fg, bg, bold || chosen, false, false) + " " + padCell(text, ws[c]) + " ")
			t.hits = append(t.hits, stampHit{x, x + ws[c] + 2, 0, i, c})
			x += ws[c] + 2
			sb.WriteString(sgr(line, cBG, false, false, false) + "│")
			x++
		}
		grid = append(grid, pad(sb.String(), x))
		gridRow = append(gridRow, i)
		if i == 0 && g.head && len(g.cells) > 1 {
			grid = append(grid, rule("╞", "═", "╪", "╡"))
			gridRow = append(gridRow, -1)
		}
	}
	grid = append(grid, rule("╰", "─", "┴", "╯"))
	gridRow = append(gridRow, -1)

	// keep the chosen row on screen
	at := 0
	for i, r := range gridRow {
		if r == t.r {
			at = i
		}
	}
	if at < t.top+1 {
		t.top = max(at-1, 0)
	}
	if at >= t.top+body-1 {
		t.top = at - body + 2
	}
	t.top = min(max(t.top, 0), max(len(grid)-body, 0))
	hits := t.hits
	t.hits = nil
	down := 0 // a short table: blank lines above it, so it sits in the middle
	if len(grid) < body {
		down = (body - len(grid)) / 2
	}
	for i := 0; i < body; i++ {
		gi := t.top + i - down
		if gi < 0 {
			out = append(out, pad("", 0))
			continue
		}
		if gi >= len(grid) {
			out = append(out, pad("", 0))
			continue
		}
		out = append(out, grid[gi])
		if r := gridRow[gi]; r >= 0 {
			for _, hh := range hits {
				if hh.r == r {
					hh.y = textTop + len(out) - 1
					t.hits = append(t.hits, hh)
				}
			}
		}
	}
	if t.syms {
		var sb strings.Builder
		sb.WriteString(sgr(dim, cBG, false, false, false) + " Symbols: ")
		used := 10
		first := max(t.sym-(w-14)/4+1, 0)
		for i := first; i < len(stampSymbols) && used+4 < w; i++ {
			if i == t.sym {
				sb.WriteString(sgr(cBG, cEmber, true, false, false))
			} else {
				sb.WriteString(sgr(cText, cBG, false, false, false))
			}
			sb.WriteString(" " + stampSymbols[i] + " ")
			sb.WriteString(sgr(cText, cBG, false, false, false) + " ")
			used += 4
		}
		out = append(out, pad(sb.String(), used))
	}
	for _, k := range keys {
		k = codexClip(k, w)
		out = append(out, pad(sgr(dim, cBG, false, false, false)+k, runewidth.StringWidth(k)))
	}
	for len(out) < h {
		out = append(out, pad("", 0))
	}
	return out[:h]
}

// stampTablePress: a click on a cell chooses it (a second click: write in it).
func (m *Model) stampTablePress(ms tea.Mouse) tea.Cmd {
	t := m.stamp.tbl
	if ms.Button != tea.MouseLeft {
		return nil
	}
	for _, hh := range t.hits {
		if hh.y == ms.Y && ms.X >= hh.x0 && ms.X < hh.x1 {
			if hh.r == t.r && hh.c == t.c {
				g := m.tblGrid()
				t.writing, t.at = true, len([]rune(g.cells[t.r][t.c]))
			} else {
				t.r, t.c, t.writing = hh.r, hh.c, false
			}
			return nil
		}
	}
	return nil
}

func (m *Model) stampTableWheel(up bool) tea.Cmd {
	t := m.stamp.tbl
	if up {
		t.r = max(t.r-1, 0)
	} else {
		t.r++
	}
	t.writing = false
	m.tblGrid() // keeps the row in the table
	return nil
}
