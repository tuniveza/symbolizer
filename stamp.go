package main

// ---- Stamper mode: stamp areas of text, then make codex pages of them ----------------
//
// Stamper works like Text mode. On top of that, areas of a .stamped file can
// be stamped by hand with a symbol saying what they are:
//
//	◆ title      ¶ text      ╬ table      ◇ diagram      ▁ footer
//
// A stamp is a line of its own ("◆ title") above the area it stamps, so the
// file stays plain text and every edit, undo and copy keeps the stamps where
// they belong. An area runs to the next stamp. A title, footer or table owns
// only the paragraph right under its stamp (a blank line right under it: it
// is empty); a text block or diagram owns everything up to the next stamp.
//
// A page starts with a title; a footer (it may be empty) or the next title
// ends it, and the last page needs a footer. Ctrl+T opens the stamp menu (A there, or Alt+Shift+A,
// stamps the rest: each page's first paragraph a title, every other
// paragraph a text block, and an empty footer on a last page without one).
// Tables and diagrams are never stamped by guessing: they are asked for.
//
// C in the menu (or Alt+Shift+C) makes the stamped pages into a codex (codex.go): the
// title at the top, the blocks under it, the footer at the bottom. Doing it
// again updates the same codex.
//
// The keys (stampKey):
//
//	Alt+1 title · Alt+2 text · Alt+3 table (on a table: edit it) · Alt+4 diagram · Alt+5 footer · Alt+0 unstamp
//	Ctrl+T the stamp panel · Alt+Shift+A stamp the rest · Alt+Shift+C make the codex
//	Alt+Shift+W make a web page (site_out.go)
//
// No function keys: they are hard to reach on a laptop (the user asked, 12 Dec 2026).
//
// By pointing (the owner asked, 19 Dec 2026, for stamping that is "more
// textual graphical"; stamp_point.go, stamp_bar.go):
//
//	the toolbar   every stamp a button in its colour: a click stamps the paragraph, or the highlighted lines
//	Ctrl+T        a panel with a drawing of every frame; a key or a click on a row chooses
//	drag a frame  its top (the stamp line) moves where the area starts; its bottom where it ends
//
// The table editor is in stamp_table.go. Diagrams will come from Draw mode.

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const stampMode = 10 // its place in modes

func (m *Model) inStamp() bool { return m.mode == stampMode }

const (
	skTitle = iota
	skText
	skTable
	skDiagram
	skFooter
)

type stampKind struct{ word, sym, name, color string }

var stampKinds = []stampKind{
	{"title", "◆", "title", "#ffb400"},
	{"text", "¶", "text block", "#7cc6fe"},
	{"table", "╬", "table", "#52b788"},
	{"diagram", "◇", "diagram", "#c8b6ff"},
	{"footer", "▁", "footer", "#ff8f8f"},
}

func stampLine(kind int) string { return stampKinds[kind].sym + " " + stampKinds[kind].word }

// stampMarker: is line a stamp ("◆ title"), and of which kind.
func stampMarker(line []rune) (int, bool) {
	s := strings.TrimSpace(string(line))
	if len(s) < 3 || len(s) > 16 {
		return -1, false
	}
	for i, k := range stampKinds {
		if strings.EqualFold(s, k.sym+" "+k.word) {
			return i, true
		}
	}
	return -1, false
}

func blankLine(l []rune) bool { return strings.TrimSpace(string(l)) == "" }

// stampArea is one stamped area: its stamp line, and the lines up to the next stamp.
type stampArea struct {
	kind   int
	marker int // the stamp's line
	end    int // one past its last line
}

// own is the lines the area holds: from, to (to not included).
func (a stampArea) own(lines [][]rune) (int, int) {
	from := a.marker + 1
	if a.kind == skText || a.kind == skDiagram {
		to := a.end
		for to > from && blankLine(lines[to-1]) {
			to--
		}
		for from < to && blankLine(lines[from]) {
			from++
		}
		return from, to
	}
	to := from
	for to < a.end && !blankLine(lines[to]) {
		to++
	}
	return from, to
}

func stampAreas(lines [][]rune) []stampArea {
	var out []stampArea
	for r, l := range lines {
		if k, ok := stampMarker(l); ok {
			if n := len(out); n > 0 {
				out[n-1].end = r
			}
			out = append(out, stampArea{kind: k, marker: r, end: len(lines)})
		}
	}
	return out
}

// stampLoose are the paragraphs no stamp holds: each one's first line, in order.
func stampLoose(lines [][]rune, areas []stampArea) []int {
	held := make([]bool, len(lines))
	for _, a := range areas {
		held[a.marker] = true
		from, to := a.own(lines)
		for r := from; r < to; r++ {
			held[r] = true
		}
	}
	var out []int
	for r := 0; r < len(lines); r++ {
		if held[r] || blankLine(lines[r]) {
			continue
		}
		out = append(out, r)
		for r+1 < len(lines) && !held[r+1] && !blankLine(lines[r+1]) {
			r++
		}
	}
	return out
}

// ---- the state ----------------------------------------------------------------------

type stampState struct {
	v     int    // the buffer version kinds and pages are for
	kinds []int8 // each line: its area's kind (-1: none)
	marks []bool // each line: a stamp
	pages []int  // each line: its page (1 the first)
	roles []int8 // each line: its place in its area's frame (stamp_look.go)
	trole []int8 // each line of a table: 1 its header row, 2 the line under it, 3 a row
	tab   []int  // each line of a table (and its stamp and closing line): the table's first row
	menu  bool   // Ctrl+T: the next key is a choice from the stamp menu (its panel: stamp_point.go)
	tbl   *stampTable

	barHits  []stampBarHit  // the toolbar's buttons (stamp_bar.go)
	menuHits []stampMenuHit // the menu panel's rows, on screen (stamp_point.go)
	drag     *stampDrag     // a frame's edge being dragged (stamp_point.go)
}

func (m *Model) sp() *stampState {
	if m.stamp == nil {
		m.stamp = &stampState{v: -1}
	}
	return m.stamp
}

// stampLook brings kinds, marks and pages up to date with the text.
func (m *Model) stampLook() *stampState {
	s := m.sp()
	if s.v == m.buf.Version() && len(s.kinds) == len(m.buf.Lines)+1 {
		return s
	}
	lines := m.buf.Lines
	s.v = m.buf.Version()
	s.kinds = make([]int8, len(lines)+1) // one more: the row past the end, where the last area's frame closes (stamp_look.go)
	s.marks = make([]bool, len(lines))
	s.pages = make([]int, len(lines))
	for i := range s.kinds {
		s.kinds[i] = -1
	}
	page, ended, titled := 1, false, false
	areas := stampAreas(lines)
	ai := 0
	for r := range lines {
		for ai < len(areas) && areas[ai].end <= r {
			ai++
		}
		if ai < len(areas) && areas[ai].marker == r {
			k := areas[ai].kind
			if ended || k == skTitle && titled { // a footer ended the page, or a new title starts one
				page++
				ended, titled = false, false
			}
			if k == skTitle {
				titled = true
			}
			s.marks[r] = true
			s.kinds[r] = int8(areas[ai].kind)
			if areas[ai].kind == skFooter {
				ended = true
			}
		}
		if ai < len(areas) && r > areas[ai].marker {
			if from, to := areas[ai].own(lines); r >= from && r < to {
				s.kinds[r] = int8(areas[ai].kind)
			}
		}
		s.pages[r] = page
	}
	stampFrames(s, lines, areas) // stamp_look.go
	return s
}

// stampFileOK: stamps go in .stamped files (and a new draft, before it has a name).
func (m *Model) stampFileOK() bool {
	if m.buf.Binary {
		return false
	}
	if strings.EqualFold(filepath.Ext(m.buf.Path), ".stamped") {
		return true
	}
	return m.buf.Draft && blankText(m.buf)
}

func blankText(b *Buffer) bool {
	for _, l := range b.Lines {
		if !blankLine(l) {
			if _, ok := stampMarker(l); !ok {
				return false
			}
		}
	}
	return true
}

func (m *Model) stampNotHere() {
	m.sayErr("Stamps go in .stamped files, so this file stays as it is. Alt+A saves it under a new name: end it with .stamped.")
}

// ---- keys ----------------------------------------------------------------------------

func (m *Model) stampKey(k tea.Key) (tea.Cmd, bool) {
	s := m.sp()
	if s.tbl != nil {
		return m.stampTableKey(k), true // stamp_table.go
	}
	name := keyName(k)
	if s.menu {
		s.menu = false
		m.msg = ""
		ch := strings.ToLower(k.Text)
		if ch == "" {
			ch = name
		}
		switch ch {
		case "1", "2", "3", "4", "5":
			return m.stampHere(int(ch[0] - '1')), true
		case "0", "u":
			return m.unstampHere(), true
		case "a":
			return m.stampRest(), true
		case "c":
			return m.stampToCodex(), true
		case "w":
			return m.stampToWebsite(), true // site_out.go
		}
		if name != "esc" {
			m.say("Nothing stamped.")
		}
		return nil, true
	}
	switch name {
	case "ctrl+t":
		s.menu = true // the panel shows (stamp_point.go)
		m.msg = ""
		return nil, true
	case "alt+1", "alt+2", "alt+3", "alt+4", "alt+5":
		return m.stampHere(int(name[4] - '1')), true
	case "alt+0":
		return m.unstampHere(), true
	case "alt+shift+a":
		return m.stampRest(), true
	case "alt+shift+c":
		return m.stampToCodex(), true
	case "alt+shift+w":
		return m.stampToWebsite(), true // site_out.go
	case "tab", "shift+tab":
		if m.stampFileOK() {
			return m.stampStep(name == "tab"), true
		}
	}
	return nil, false
}

// stampElem is one element of the page: a stamped area (its stamp line and
// the lines it holds) or a paragraph not stamped yet.
type stampElem struct {
	from, to int // its lines, to not included
	at       int // where Tab puts the cursor: its first line of words
	kind     int // -1: not stamped
}

func stampElems(lines [][]rune) []stampElem {
	var out []stampElem
	taken := make([]bool, len(lines))
	for _, a := range stampAreas(lines) {
		from, to := a.own(lines)
		at := a.marker
		if to > from {
			at = from
		}
		end := max(to, a.marker+1)
		for r := a.marker; r < end; r++ {
			taken[r] = true
		}
		out = append(out, stampElem{a.marker, end, at, a.kind})
	}
	for r := 0; r < len(lines); r++ {
		if taken[r] || blankLine(lines[r]) {
			continue
		}
		e := stampElem{from: r, at: r, kind: -1}
		for r < len(lines) && !taken[r] && !blankLine(lines[r]) {
			r++
		}
		e.to = r
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].from < out[j].from })
	return out
}

// stampStep is Tab / Shift+Tab in Stamper: the cursor goes to the start of
// the next / previous element (the owner asked, 14 Dec 2026), round at the ends.
func (m *Model) stampStep(next bool) tea.Cmd {
	b := m.buf
	els := stampElems(b.Lines)
	if len(els) == 0 {
		m.say("Nothing on the page yet to go to.")
		return nil
	}
	r := b.Cursor.Row
	in := -1 // the element the cursor is in
	for i, e := range els {
		if r >= e.from && r < e.to {
			in = i
		}
	}
	go_ := -1
	if next {
		for i, e := range els {
			if e.from > r && i != in {
				go_ = i
				break
			}
		}
		if go_ < 0 {
			go_ = 0
		}
	} else {
		start := r
		if in >= 0 {
			start = els[in].from
		}
		for i := len(els) - 1; i >= 0; i-- {
			if els[i].from < start {
				go_ = i
				break
			}
		}
		if go_ < 0 {
			go_ = len(els) - 1
		}
	}
	e := els[go_]
	b.ClearSelect()
	b.Cursor, b.WantCol = Pos{e.at, 0}, -1
	m.ensureVisible()
	what := "not stamped"
	if e.kind >= 0 {
		k := stampKinds[e.kind]
		what = k.sym + " " + k.name
	}
	m.say(fmt.Sprintf("%s · %d of %d · Tab next, Shift+Tab back", what, go_+1, len(els)))
	return nil
}

// stampTarget: the area the cursor is in (-1: none), and the first line of
// what the cursor is on: the highlight's first line, else its paragraph.
func (m *Model) stampTarget() (int, int) {
	b := m.buf
	areas := stampAreas(b.Lines)
	r := b.Cursor.Row
	if s, _, ok := b.Selection(); ok {
		r = s.Row
	} else if !blankLine(b.Lines[r]) {
		for r > 0 && !blankLine(b.Lines[r-1]) {
			if _, ok := stampMarker(b.Lines[r-1]); ok {
				break
			}
			if _, ok := stampMarker(b.Lines[r]); ok {
				break
			}
			r--
		}
	}
	in := -1
	for i, a := range areas {
		if r >= a.marker && r < a.end {
			in = i
		}
	}
	return in, r
}

// stampHere stamps what the cursor is on as kind. On a stamp (or right under
// one) it changes that stamp. Alt+3 on a table opens the table editor.
func (m *Model) stampHere(kind int) tea.Cmd {
	if !m.stampFileOK() {
		m.stampNotHere()
		return nil
	}
	b := m.buf
	if from, to, ok := m.stampSelLines(); ok {
		return m.stampLines(kind, from, to) // exactly the highlighted lines (stamp_point.go)
	}
	_, r := m.stampTarget()
	at := -1 // a stamp to change
	if _, ok := stampMarker(b.Lines[r]); ok {
		at = r
	} else if r > 0 {
		if _, ok := stampMarker(b.Lines[r-1]); ok {
			at = r - 1
		}
	}
	if at >= 0 {
		old, _ := stampMarker(b.Lines[at])
		if old == kind {
			if kind == skTable {
				return m.stampTableOpen(at)
			}
			m.say(stampKinds[kind].sym + "  Already a " + stampKinds[kind].name + ".")
			return nil
		}
		b.BreakUndo()
		b.Change(Pos{at, 0}, Pos{at, len(b.Lines[at])}, stampLine(kind), "")
		b.Cursor = Pos{min(at+1, len(b.Lines)-1), 0}
		m.say(stampKinds[kind].sym + "  Now a " + stampKinds[kind].name + " (was a " + stampKinds[old].name + ").")
		if kind == skTable {
			return m.stampTableOpen(at)
		}
		return nil
	}
	b.BreakUndo()
	if kind == skTable && blankLine(b.Lines[r]) {
		// a new table: 3 columns, a header row and 2 rows to fill
		g := stampGrid{head: true, cells: [][]string{{"", "", ""}, {"", "", ""}, {"", "", ""}}}
		b.Change(Pos{r, 0}, Pos{r, len(b.Lines[r])}, stampLine(skTable)+"\n"+strings.Join(g.text(), "\n"), "")
		m.ensureVisible()
		return m.stampTableOpen(r)
	}
	if blankLine(b.Lines[r]) { // an empty area (an empty footer, say)
		b.Change(Pos{r, 0}, Pos{r, len(b.Lines[r])}, stampLine(kind)+"\n", "")
	} else {
		b.Change(Pos{r, 0}, Pos{r, 0}, stampLine(kind)+"\n", "")
	}
	b.Cursor = Pos{r + 1, 0}
	m.ensureVisible()
	m.say(stampKinds[kind].sym + "  Stamped a " + stampKinds[kind].name + ".")
	if kind == skTable && !blankLine(b.Lines[r+1]) {
		return m.stampTableOpen(r)
	}
	return nil
}

// unstampHere takes the stamp off the area the cursor is in (its words stay).
func (m *Model) unstampHere() tea.Cmd {
	if !m.stampFileOK() {
		m.stampNotHere()
		return nil
	}
	b := m.buf
	in, _ := m.stampTarget()
	if in < 0 {
		m.say("Nothing here is stamped.")
		return nil
	}
	a := stampAreas(b.Lines)[in]
	b.BreakUndo()
	if a.marker+1 < len(b.Lines) {
		b.Change(Pos{a.marker, 0}, Pos{a.marker + 1, 0}, "", "")
	} else {
		b.Change(Pos{a.marker, 0}, Pos{a.marker, len(b.Lines[a.marker])}, "", "")
	}
	b.Cursor = b.Clamp(Pos{a.marker, 0})
	m.say(stampKinds[a.kind].sym + "  Unstamped (the words stay).")
	return nil
}

// stampRestText is text with every loose paragraph stamped (each page's
// first a title, the others text blocks) and an empty footer ending a last
// page that has none. added is how many lines went in before each line.
func stampRestText(lines [][]rune) (out []string, titles, texts int, footer bool, added []int) {
	areas := stampAreas(lines)
	loose := map[int]bool{}
	for _, r := range stampLoose(lines, areas) {
		loose[r] = true
	}
	marker := map[int]int{}
	for _, a := range areas {
		marker[a.marker] = a.kind
	}
	added = make([]int, len(lines)+1)
	inPage := false
	n := 0
	for r, l := range lines {
		if k, ok := marker[r]; ok {
			inPage = k != skFooter
		} else if loose[r] {
			k := skText
			if !inPage {
				k = skTitle
				titles++
			} else {
				texts++
			}
			if r > 0 && !blankLine(lines[r-1]) {
				if _, ok := marker[r-1]; !ok {
					out = append(out, "") // keep blocks apart
					n++
				}
			}
			out = append(out, stampLine(k))
			n++
			inPage = true
		}
		added[r] = n
		out = append(out, string(l))
	}
	added[len(lines)] = n
	if inPage {
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		out = append(out, "", stampLine(skFooter), "")
		footer = true
	}
	return
}

// stampRest: Alt+Shift+A, or A in the menu.
func (m *Model) stampRest() tea.Cmd {
	if !m.stampFileOK() {
		m.stampNotHere()
		return nil
	}
	b := m.buf
	out, titles, texts, footer, added := stampRestText(b.Lines)
	if titles+texts == 0 && !footer {
		m.say("Everything is stamped already.")
		return nil
	}
	cur := b.Cursor
	cur.Row += added[min(cur.Row, len(added)-1)]
	last := len(b.Lines) - 1
	b.BreakUndo()
	b.Change(Pos{0, 0}, Pos{last, len(b.Lines[last])}, strings.Join(out, "\n"), "")
	b.Cursor = b.Clamp(cur)
	m.ensureVisible()
	var said []string
	if titles > 0 {
		said = append(said, plural(titles, "title"))
	}
	if texts > 0 {
		said = append(said, plural(texts, "text block"))
	}
	if footer {
		said = append(said, "an empty footer at the end")
	}
	m.say("Stamped " + strings.Join(said, ", ") + ". Ctrl+Z takes it back.")
	return nil
}

// ---- pages ---------------------------------------------------------------------------

type stampPage struct {
	areas []stampArea
}

// stampPages checks the stamps and gives the pages. problem says what is in
// the way (and at which line), "" when it is all stamped.
func stampPages(lines [][]rune) (pages []stampPage, problem string, at int) {
	areas := stampAreas(lines)
	if len(areas) == 0 {
		return nil, "Nothing is stamped yet. Alt+Shift+A stamps titles, text blocks and footers for you.", 0
	}
	if loose := stampLoose(lines, areas); len(loose) > 0 {
		return nil, fmt.Sprintf("Line %d has no stamp yet. Alt+Shift+A stamps the rest (titles, text blocks, footers).", loose[0]+1), loose[0]
	}
	var cur *stampPage
	for _, a := range areas {
		if a.kind == skTitle {
			cur = nil // every title starts a new page (the owner said yes, 14 Dec 2026)
		}
		if cur == nil {
			if a.kind != skTitle {
				return nil, fmt.Sprintf("Page %d starts with a %s (line %d). Every page starts with a title: Alt+1.", len(pages)+1, stampKinds[a.kind].name, a.marker+1), a.marker
			}
			pages = append(pages, stampPage{})
			cur = &pages[len(pages)-1]
		}
		cur.areas = append(cur.areas, a)
		if a.kind == skFooter {
			cur = nil
		}
	}
	if cur != nil {
		last := cur.areas[len(cur.areas)-1]
		return nil, fmt.Sprintf("Page %d has no footer yet. Alt+5 stamps one (it can stay empty).", len(pages)), last.marker
	}
	return pages, "", 0
}

// stampWords is an area's words, line by line as they are written (the
// owner's lists stay lists), at most one blank line between paragraphs.
func stampWords(lines [][]rune, from, to int) string {
	var out []string
	for r := from; r < to; r++ {
		l := strings.TrimSpace(string(lines[r]))
		if l == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, l)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// ---- the codex ---------------------------------------------------------------------------

// keepSpaces makes every space of a table or diagram a blank braille cell
// (U+2800: it shows as a space, and kitty draws it itself), so the codex
// keeps the columns lined up: it lays words out with strings.Fields, which
// folds a run of spaces, even ones that do not break, into one.
func keepSpaces(s string) string { return strings.ReplaceAll(s, " ", "\u2800") }

// The codex borders (codexBorders, 1 the first) round a text block and a
// diagram: the same as in the editor (stamp_look.go).
const (
	stampBorderText    = 2 // rounded
	stampBorderDiagram = 5 // dashed
)

// The layout of a codex page made here: the title at the top, and under it
// the blocks, with the footer kept at the bottom ("title and text": the
// blocks get three quarters of the page, so a table is not squeezed).
const stampLayout = 1

func stampCodexKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return "stamped-codex " + strings.ReplaceAll(path, "=", "%3D")
}

// stampToCodex: Alt+Shift+C, or C in the menu. It asks which codex the
// pages go in (the owner asked, 14 Dec 2026: "ask to be a page in a codex of
// choice"): a new one, or any codex there is. The one used last for this
// file is first.
func (m *Model) stampToCodex() tea.Cmd {
	if !m.stampFileOK() {
		m.stampNotHere()
		return nil
	}
	pages, problem, at := stampPages(m.buf.Lines)
	if problem != "" {
		m.buf.Cursor = m.buf.Clamp(Pos{at, 0})
		m.ensureVisible()
		m.sayErr(problem)
		return nil
	}
	m.saveNow()
	title := stampCodexTitle(m.buf.Lines, pages)
	last := loadSettings()[stampCodexKey(m.buf.Path)]
	n := plural(len(pages), "page")
	p := &picker{
		title: "Which codex should these pages go in?",
		note:  n + " from " + filepath.Base(m.buf.Path) + ". A codex keeps its other pages; doing it again replaces only the pages this file put there.",
		keys:  "Up / Down chooses.  Enter puts the pages there.  Esc: nothing.",
	}
	put := func(id string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.stampPutInCodex(id) }
	}
	newItem := pickItem{
		label: stHelpKey.Render("+ ") + stHelpText.Render("a new codex: “"+title+"”"),
		open:  put(""),
	}
	var rest []pickItem
	var lastItem *pickItem
	for _, e := range codexList() {
		label := stHelpKey.Render("◇ ") + stHelpText.Render("“"+e.title+"”") + stHelpNew.Render("  ·  "+plural(e.pages, "page")+"  ·  changed "+when(e.at))
		it := pickItem{label: label, open: put(e.id)}
		if e.id == last {
			it.label += stModified.Background(hex(cBG)).Render("  ·  used last time")
			lastItem = &it
			continue
		}
		rest = append(rest, it)
	}
	if lastItem != nil {
		p.items = append(p.items, *lastItem)
	}
	p.items = append(p.items, newItem)
	p.items = append(p.items, rest...)
	m.picker = p
	return nil
}

// stampCodexTitle is the first title's words: a new codex's name.
func stampCodexTitle(lines [][]rune, pages []stampPage) string {
	tf, tt := pages[0].areas[0].own(lines)
	return strings.Join(strings.Fields(stampWords(lines, tf, tt)), " ") // a codex's name: one line
}

// stampPutInCodex makes the stamped pages and puts them in codex id ("": a
// new codex). Pages this file put there before are replaced, where they
// were; the codex's other pages stay as they are.
func (m *Model) stampPutInCodex(id string) tea.Cmd {
	pages, problem, at := stampPages(m.buf.Lines)
	if problem != "" {
		m.buf.Cursor = m.buf.Clamp(Pos{at, 0})
		m.ensureVisible()
		m.sayErr(problem)
		return nil
	}
	m.saveNow()
	lines := m.buf.Lines
	title := stampCodexTitle(lines, pages)
	key := stampCodexKey(m.buf.Path)
	from := m.buf.Path
	if abs, err := filepath.Abs(from); err == nil {
		from = abs
	}
	var cf *codexFile
	fresh := id == "" // a new codex: it takes the first title's name
	if id != "" {
		old, err := loadCodex(id)
		if err != nil {
			m.sayErr("Could not open that codex: " + err.Error())
			return nil
		}
		cf = old
	} else {
		id = newCodexID()
		cf = newCodexFile(title)
		cf.Room = -1 // like one made in Codex mode: it gets its own room on Design
		cf.Pages = nil
	}
	// where this file's pages were: replaced there. A codex this file made
	// before pages were marked is all its own.
	mine := func(p *codexPage) bool { return p.From == from }
	marked := false
	for _, p := range cf.Pages {
		marked = marked || p.From != ""
	}
	if !marked && loadSettings()[key] == id {
		mine = func(*codexPage) bool { return true }
	}
	all := len(cf.Pages) > 0
	for _, p := range cf.Pages {
		all = all && mine(p)
	}
	if all {
		fresh = true // every page is this file's: the codex takes its title too
	}
	at = -1
	var kept []*codexPage
	for _, p := range cf.Pages {
		if mine(p) {
			if at < 0 {
				at = len(kept)
			}
			continue
		}
		kept = append(kept, p)
	}
	again := at >= 0
	if at < 0 {
		at = len(kept)
	}
	if fresh {
		cf.Title = title
	}
	missing := 0
	dir := filepath.Dir(m.buf.Path)
	room := m.stampRoom(cf)
	var made []*codexPage
	for _, pg := range pages {
		var heads []*codexEl
		var items []stampItem
		add := func(e *codexEl) { items = append(items, stampItem{el: e}) }
		for _, a := range pg.areas {
			from, to := a.own(lines)
			switch a.kind {
			case skTitle:
				heads = append(heads, &codexEl{Kind: ceText, Slot: 0, Text: stampWords(lines, from, to), Head: 1})
			case skText:
				add(&codexEl{Kind: ceText, Slot: 1, Text: stampWords(lines, from, to), Align: 1, VAlign: 1, Border: stampBorderText})
			case skDiagram:
				var rows []string
				for r := from; r < to; r++ {
					rows = append(rows, strings.TrimRight(string(lines[r]), " \t"))
				}
				add(&codexEl{Kind: ceText, Slot: 1, Text: keepSpaces(strings.Join(rows, "\n")), Align: 1, VAlign: 1, Border: stampBorderDiagram})
			case skTable:
				var rows []string
				for r := from; r < to; r++ {
					rows = append(rows, string(lines[r]))
				}
				g := parseStampGrid(rows)
				items = append(items, stampItem{el: &codexEl{Kind: ceText, Slot: 1, Text: keepSpaces(strings.Join(g.boxed(), "\n")), Align: 0, VAlign: 1}, grid: &g}) // the table in the middle of the page (the user asked, 13 Dec 2026)
				for _, pic := range g.pictures() {
					src := pic
					if !filepath.IsAbs(src) {
						src = filepath.Join(dir, src)
					}
					name, err := codexCopyIn(id, src)
					if err != nil {
						missing++
						continue
					}
					add(&codexEl{Kind: ceImage, Slot: 1, Image: name, Whole: true})
				}
			case skFooter:
				if w := stampWords(lines, from, to); w != "" {
					add(&codexEl{Kind: ceText, Slot: 1, Text: w, VAlign: 2})
				}
			}
		}
		made = append(made, stampFlow(heads, items, room, from)...) // as many codex pages as it needs (stamp_flow.go)
	}
	for _, p := range made {
		for _, e := range p.Els {
			e.ID = cf.NextID
			cf.NextID++
		}
	}
	cf.Pages = append(append(append([]*codexPage{}, kept[:at]...), made...), kept[at:]...)
	if err := saveCodex(id, cf); err != nil {
		m.sayErr("Could not make the codex: " + err.Error())
		return nil
	}
	saveSetting(key, id)
	did := "Put"
	switch {
	case fresh && !again:
		did = "Made the codex “" + cf.Title + "”:"
	case again:
		did = "Updated"
	}
	where := fmt.Sprintf("pages %d–%d of %d", at+1, at+len(made), len(cf.Pages))
	if len(made) == 1 {
		where = fmt.Sprintf("page %d of %d", at+1, len(cf.Pages))
	}
	msg := fmt.Sprintf("%s %s in “%s” (%s). Alt+M, then Codex, opens it.", did, plural(len(made), "page"), cf.Title, where)
	if strings.HasPrefix(did, "Made") {
		msg = fmt.Sprintf("%s %s. Alt+M, then Codex, opens it.", did, plural(len(made), "page"))
	}
	if missing > 0 {
		msg += " " + plural(missing, "picture") + " could not be found, so they were left out."
	}
	m.say(msg)
	return nil
}

// ---- entering and leaving ---------------------------------------------------------------------

func (m *Model) enterStamp() {
	if stampTextFile(m.buf.Path) && !m.buf.Draft && !m.buf.Binary {
		m.stampTwinIn() // work on its .stamped twin; it says so (stamp_sync.go)
		return
	}
	m.say(modes[stampMode].Icon() + "  Stamper. Alt+1 title · Alt+2 text · Alt+3 table · Alt+4 diagram · Alt+5 footer · Alt+0 unstamp · Ctrl+T all of it · Alt+Shift+A stamp the rest · Alt+Shift+C codex · Alt+Shift+W web page.")
	if !m.stampFileOK() {
		m.say(modes[stampMode].Icon() + "  Stamper. Stamps go in .stamped files: open one, or Alt+A saves this file under a name ending in .stamped.")
	}
}

func (m *Model) leaveStamp() {
	if m.stamp != nil {
		m.stamp.tbl = nil
		m.stamp.menu = false
	}
	m.stampTwinsOut() // the text files' twins give their tabs back to them (stamp_sync.go)
}

// stampedPath: does path end in .stamped (opening one goes to Stamper mode).
func stampedPath(path string) bool { return strings.EqualFold(filepath.Ext(path), ".stamped") }

// stampOpened is told a file was opened: a .stamped file in Text mode goes to Stamper mode.
func (m *Model) stampOpened() tea.Cmd {
	if sitePath(m.buf.Path) && fileExists(m.buf.Path) && !m.inWeb() {
		return m.webOpenedFile(m.buf.Path) // a .website file: Web mode (web_mode.go)
	}
	if m.mode == 0 && stampedPath(m.buf.Path) {
		return m.setMode(stampMode)
	}
	return m.stampTwinIn() // in Stamper, a text file opens as its .stamped twin (stamp_sync.go)
}

// ---- drawing ----------------------------------------------------------------------------------

// stampHelp is Stamper's part of F1's help (help.go).
var stampHelp = helpGroup{"Stamper mode", false, []helpLine{
	{"How it works", "write as in Text mode, in a .stamped file; stamp each area with what it is. Opening a .stamped file goes to Stamper by itself"},
	{"Text files", "a .txt, .text or .md file is stamped in a copy ending in .stamped; the original never gets stamps and keeps the same text. Leaving Stamper brings the original back"},
	{"Alt + 1 … 5", "stamp what the cursor is on (its paragraph, or exactly the highlighted lines: stamps inside them go, what follows keeps its stamp): 1 ◆ title · 2 ¶ text block · 3 ╬ table · 4 ◇ diagram · 5 ▁ footer. On a stamp: change it"},
	{"The toolbar", "every stamp is a button in its own colour, under the text: click one to stamp the paragraph the cursor is in, or the highlighted lines. Unstamp, Ctrl + T and the rest are buttons too"},
	{"Drag a frame", "drag a frame's top (the stamp's line) up or down: the area starts there. Drag its bottom (the blank line under it): the area ends there. A text block's bottom moves the next stamp. One drag is one Ctrl + Z. Tables keep their own editor"},
	{"Alt + 0", "take the stamp off (the words stay)"},
	{"Tab / Shift + Tab", "go to the next / previous element: each stamped area, and each paragraph not stamped yet"},
	{"Ctrl + T", "the stamp panel: a small drawing of every frame with its key, and unstamp, stamp the rest, codex and web page. A key or a click on a row chooses; Esc closes"},
	{"Alt + Shift + A", "stamp the rest: each page's first paragraph a title, every other paragraph a text block, an empty footer on a last page without one. Tables and diagrams are only stamped by hand"},
	{"Alt + Shift + C", "make codex pages: one per stamped page (title at the top, blocks in the middle, footer at the bottom). It asks which codex they go in: a new one or any you have, the last one used first. Again: replaces only the pages this file put there"},
	{"Alt + Shift + W", "make a one-page website: the stamped pages, one after the other, become a .website file in ~/web (Web mode opens it) and a real web page beside it, in ~/web/<name>/: Emberistal, everything centred. Nothing stamped (or not finished): the words are read for what they are (headings, lists, tables, quotes …). Again: writes the same website again"},
	{"Pages", "every title starts a new page; a footer ends one (it may be empty), and the last page needs one"},
	{"Alt + 3 on a table", "the table editor: arrows move · type to write · Enter write / done · Tab next cell · Alt + arrows add a row or column · Alt + Shift + arrows move it · Alt + D delete the row · Alt + Shift + D delete the column · Ctrl + D copy the row · Alt + H header row · Alt + I a picture · Alt + S a symbol · Ctrl + Z undo · Esc back to the text"},
	{"Tables", "a table's rows share one left edge, centred as a block; when the cursor leaves a table its columns are lined up (Ctrl + Z puts it back)"},
	{"Diagrams", "stamp them by hand for now; they will come from Draw mode"},
}}
