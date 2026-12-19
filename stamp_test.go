package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// stampTest is Stamper mode on a .stamped file holding text, with its own
// settings and data folders (never the owner's).
func stampTest(t *testing.T, text string) (*Model, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "book.stamped")
	os.WriteFile(path, []byte(text), 0o644)
	m.openPath(path)
	if !m.inStamp() {
		t.Fatalf("opening a .stamped file should go to Stamper mode, mode %d", m.mode)
	}
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	return m, path
}

func TestStampMarker(t *testing.T) {
	for in, want := range map[string]int{"◆ title": skTitle, "  ¶ Text ": skText, "╬ table": skTable, "◇ diagram": skDiagram, "▁ footer": skFooter} {
		if k, ok := stampMarker([]rune(in)); !ok || k != want {
			t.Errorf("%q: %d %v", in, k, ok)
		}
	}
	for _, in := range []string{"title", "◆ titles", "¶ text and more", ""} {
		if _, ok := stampMarker([]rune(in)); ok {
			t.Errorf("%q should not be a stamp", in)
		}
	}
}

// Alt+Shift+A stamps the rest: titles at page starts, text blocks, an empty footer at the end.
func TestStampRest(t *testing.T) {
	m, _ := stampTest(t, "The Lighthouse\n\nThe keeper climbed.\nEvery night.\n\nThe sea was loud.\n\n▁ footer\npage one\n\nSecond Page\n\nMore words.")
	press(m, "alt+shift+a")
	want := "◆ title\nThe Lighthouse\n\n¶ text\nThe keeper climbed.\nEvery night.\n\n¶ text\nThe sea was loud.\n\n▁ footer\npage one\n\n◆ title\nSecond Page\n\n¶ text\nMore words.\n\n▁ footer\n"
	if got := m.buf.Text(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	press(m, "alt+shift+a")
	if !strings.Contains(m.msg, "already") {
		t.Fatalf("again: %q", m.msg)
	}
	press(m, "ctrl+z")
	if strings.Contains(m.buf.Text(), "◆") {
		t.Fatalf("Ctrl+Z should take it all back in one go:\n%s", m.buf.Text())
	}
}

// Alt+1…5 stamp the paragraph the cursor is on; on a stamp they change it; Alt+0 takes it off.
func TestStampByHand(t *testing.T) {
	m, _ := stampTest(t, "Hello there\nsecond line\n\nmore")
	m.buf.Cursor = Pos{1, 3}
	press(m, "alt+1")
	if got := m.buf.Text(); got != "◆ title\nHello there\nsecond line\n\nmore" {
		t.Fatalf("alt+1: %q", got)
	}
	press(m, "alt+2") // the cursor is right under the stamp: it changes
	if got := m.buf.Text(); got != "¶ text\nHello there\nsecond line\n\nmore" {
		t.Fatalf("alt+2: %q", got)
	}
	press(m, "alt+0")
	if got := m.buf.Text(); got != "Hello there\nsecond line\n\nmore" {
		t.Fatalf("alt+0: %q", got)
	}
	// the menu: Ctrl+T then 5
	m.buf.Cursor = Pos{2, 0}
	press(m, "ctrl+t")
	if !m.sp().menu || !strings.Contains(screenText(m), "S T A M P S") {
		t.Fatal("Ctrl+T shows the stamp panel")
	}
	press(m, "5")
	if got := m.buf.Text(); got != "Hello there\nsecond line\n▁ footer\n\nmore" {
		t.Fatalf("Ctrl+T, 5 on a blank line: an empty footer: %q", got)
	}
}

// Other files are never stamped.
func TestStampOnlyStamped(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	path := filepath.Join(t.TempDir(), "main.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	m.openPath(path)
	m.setMode(stampMode)
	press(m, "alt+1")
	if m.buf.Text() != "package main" || !m.msgErr {
		t.Fatalf("a .go file got stamped: %q %q", m.buf.Text(), m.msg)
	}
}

func TestStampPagesProblems(t *testing.T) {
	cases := map[string]string{
		"just words":                         "Nothing is stamped",
		"¶ text\nhi\n\n▁ footer\n":           "starts with a text block",
		"◆ title\nHi\n\n¶ text\nwords\n":     "no footer",
		"◆ title\nHi\n\nloose\n\n▁ footer\n": "Line 4",
	}
	for text, want := range cases {
		_, problem, _ := stampPages(toLines(text))
		if !strings.Contains(problem, want) {
			t.Errorf("%q: %q, want %q", text, problem, want)
		}
	}
	pages, problem, _ := stampPages(toLines("◆ title\nA\n\n▁ footer\n\n◆ title\nB\n▁ footer\n"))
	if problem != "" || len(pages) != 2 {
		t.Fatalf("%q %d", problem, len(pages))
	}
}

func toLines(s string) [][]rune {
	var out [][]rune
	for _, l := range strings.Split(s, "\n") {
		out = append(out, []rune(l))
	}
	return out
}

func TestStampGrid(t *testing.T) {
	g := parseStampGrid([]string{"| Name | Age |", "|---|---|", "| Ann | 40 |", "| a\\|b | ★ |"})
	if !g.head || len(g.cells) != 3 || g.cells[2][0] != "a|b" || g.cells[2][1] != "★" {
		t.Fatalf("%+v", g)
	}
	text := g.text()
	if text[0] != "| Name | Age |" || text[1] != "|------|-----|" || text[3] != `| a\|b | ★   |` {
		t.Fatalf("%q", text)
	}
	if again := parseStampGrid(text); len(again.cells) != 3 || again.cells[2][0] != "a|b" {
		t.Fatalf("round trip: %+v", again)
	}
	box := g.boxed()
	if box[0] != "╭──────┬─────╮" || box[2] != "╞══════╪═════╡" || box[5] != "╰──────┴─────╯" || len(box) != 6 {
		t.Fatalf("%q", box)
	}
	if cellShow("see ![cat](pics/cat.png) now") != "see ▨ cat now" {
		t.Fatal(cellShow("see ![cat](pics/cat.png) now"))
	}
}

// The table editor: a new table, writing in cells, rows and columns, symbols, pictures, undo.
func TestStampTableEditor(t *testing.T) {
	m, path := stampTest(t, "")
	press(m, "alt+3")
	if !m.stampTableOn() {
		t.Fatal("Alt+3 on a blank line should make a table and open the editor")
	}
	typeStr(m, "Name")
	press(m, "tab")
	typeStr(m, "Mark")
	press(m, "down")
	press(m, "left")
	typeStr(m, "Ann")
	press(m, "alt+right") // a new column right of Ann's
	typeStr(m, "x")
	press(m, "alt+down") // a new row under
	press(m, "alt+s")
	press(m, "enter") // ★, the first symbol
	press(m, "esc")
	press(m, "esc") // stop writing
	g := m.tblGrid()
	if g.cells[0][0] != "Name" || g.cells[0][2] != "Mark" || g.cells[1][0] != "Ann" || g.cells[1][1] != "x" || g.cells[2][1] != "★" || g.cols() != 4 || len(g.cells) != 4 {
		t.Fatalf("%q", g.cells)
	}
	press(m, "alt+shift+up") // move the ★ row up
	if g := m.tblGrid(); g.cells[1][1] != "★" || g.cells[2][1] != "x" {
		t.Fatalf("move row: %q", g.cells)
	}
	press(m, "alt+shift+d") // delete the column
	if g := m.tblGrid(); g.cols() != 3 {
		t.Fatalf("delete column: %q", g.cells)
	}
	press(m, "ctrl+z")
	if g := m.tblGrid(); g.cols() != 4 {
		t.Fatalf("undo: %q", g.cells)
	}
	// a picture
	pic := filepath.Join(t.TempDir(), "dot.png")
	f, _ := os.Create(pic)
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	png.Encode(f, img)
	f.Close()
	press(m, "alt+i")
	if m.prompt != pStampImage {
		t.Fatalf("Alt+I: prompt %v", m.prompt)
	}
	m.input.SetValue(pic)
	press(m, "enter")
	if g := m.tblGrid(); !strings.Contains(g.cells[1][1], "](book.images/dot.png)") {
		t.Fatalf("picture: %q (%s)", g.cells, m.msg)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "book.images", "dot.png")); err != nil {
		t.Fatal("the picture should be copied next to the file:", err)
	}
	if s := screenOf(m); !strings.Contains(s, "▨ dot") || !strings.Contains(s, "Name") {
		t.Fatalf("the grid:\n%s", s)
	}
	press(m, "esc")
	if m.stampTableOn() {
		t.Fatal("Esc should go back to the text")
	}
	if !strings.HasPrefix(m.buf.Text(), "╬ table\n| Name ") {
		t.Fatalf("%q", m.buf.Text())
	}
}

// Alt+Shift+C makes the codex, and again updates the same one.
func TestStampToCodex(t *testing.T) {
	m, path := stampTest(t, "◆ title\nThe Sea\n\n¶ text\nWaves come\nand go.\n\n╬ table\n| Fish | Count |\n|---|---|\n| Cod | 3 |\n\n▁ footer\nthe end\n\n◆ title\nTwo\n\n▁ footer\n")
	press(m, "alt+shift+c")
	if m.picker == nil || !strings.Contains(ansi.Strip(m.picker.items[0].label), "a new codex") {
		t.Fatal("Alt+Shift+C should ask which codex, a new one first")
	}
	press(m, "enter")
	id := loadSettings()[stampCodexKey(path)]
	cf, err := loadCodex(id)
	if err != nil {
		t.Fatalf("no codex (%s): %v", m.msg, err)
	}
	if cf.Title != "The Sea" || len(cf.Pages) != 2 {
		t.Fatalf("%q %d", cf.Title, len(cf.Pages))
	}
	p := cf.Pages[0]
	if p.Layout != stampLayout || len(p.Els) != 4 {
		t.Fatalf("%+v", p.Els)
	}
	if p.Els[0].Head != 1 || p.Els[0].Slot != 0 || p.Els[1].Text != "Waves come\nand go." || p.Els[1].Slot != 1 ||
		!strings.Contains(p.Els[2].Text, keepSpaces("│ Cod  │ 3     │")) || p.Els[3].Text != "the end" || p.Els[3].Slot != 1 || p.Els[3].VAlign != 2 {
		for _, e := range p.Els {
			t.Logf("%+v", *e)
		}
		t.Fatal("page one is wrong")
	}
	if len(cf.Pages[1].Els) != 1 {
		t.Fatalf("an empty footer adds nothing: %+v", cf.Pages[1].Els)
	}
	m.buf.Cursor = Pos{1, 0}
	m.buf.Insert("Big ", "")
	press(m, "alt+shift+c")
	if !strings.Contains(ansi.Strip(m.picker.items[0].label), "used last time") {
		t.Fatalf("the codex used last should be first: %q", ansi.Strip(m.picker.items[0].label))
	}
	press(m, "enter")
	if id2 := loadSettings()[stampCodexKey(path)]; id2 != id {
		t.Fatalf("again should update the same codex: %s %s", id, id2)
	}
	cf, _ = loadCodex(id)
	if cf.Title != "Big The Sea" || len(codexList()) != 1 {
		t.Fatalf("%q %d", cf.Title, len(codexList()))
	}
}

// The stamps show: a band for each stamp line (its symbol on both sides of
// its name), the page it starts.
func TestStampDrawn(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n\n▁ footer\n\n◆ title\nTwo\n")
	s := screenOf(m)
	if !strings.Contains(s, "◆\u00a0title\u00a0◆") || !strings.Contains(s, "page 1") || !strings.Contains(s, "page 2") || !strings.Contains(s, "end of page 1") {
		t.Fatalf("\n%s", s)
	}
}

// Every area has its frame, tables are drawn with table lines, the zone keeps
// its width, and the cursor still lands on the letter it is at.
func TestStampFrames(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n\n¶ text\nWaves\n\n╬ table\n| Fish | Count |\n|------|-------|\n| Cod  | 3     |\n\n▁ footer\nthe end\n\n")
	s := screenOf(m)
	for _, want := range []string{"╔══ ◆\u00a0title\u00a0◆ ═", "═╗", "║", "╚═", "═╝", "╭── ¶\u00a0text\u00a0¶ ─", "╰─", "╭──────┬───────╮", "│ Fish │ Count │", "╞══════╪═══════╡", "╰──────┴───────╯", "╶┈┈ ▁\u00a0footer\u00a0▁ ┈"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	rows := strings.Split(s, "\n")
	w := len([]rune(rows[textTop]))
	for i := textTop; i < textTop+12; i++ {
		if n := len([]rune(rows[i])); n != w {
			t.Fatalf("row %d is %d wide, row %d is %d:\n%s", i, n, textTop, w, s)
		}
	}
	m.buf.Cursor = Pos{4, 0}
	c := m.cursor()
	row := []rune(rows[textTop+4])
	if c == nil || c.Y != textTop+4 || c.X >= len(row) || row[c.X] != 'W' {
		t.Fatalf("cursor %+v on %q", c, string(row))
	}
	for _, at := range []struct {
		r    int
		want rune
	}{{0, '◆'}, {3, '¶'}, {6, '╬'}} { // on a stamp's line: on the stamp's symbol
		m.buf.Cursor = Pos{at.r, 0}
		c = m.cursor()
		row = []rune(rows[textTop+at.r])
		if c == nil || c.X >= len(row) || row[c.X] != at.want {
			t.Fatalf("line %d: cursor %+v on %q", at.r+1, c, string(row))
		}
	}
}

// Stamper's toolbar shows every Stamper key, and lights the area the cursor is in.
func TestStampBar(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n")
	m.width = 220
	bar := ansi.Strip(m.stampBar())
	for _, want := range []string{"Alt+1", "◆ title", "Alt+2", "¶ text", "Alt+3", "╬ table", "Alt+4", "◇ diagram", "Alt+5", "▁ footer", "Alt+0 unstamp", "Ctrl+T menu", "Alt+Shift+A stamp the rest", "Alt+Shift+C codex"} {
		if !strings.Contains(bar, want) {
			t.Fatalf("missing %q in %q", want, bar)
		}
	}
	m.width = 70
	if bar := ansi.Strip(m.stampBar()); !strings.Contains(bar, "1") || !strings.Contains(bar, "5") || lipgloss.Width(bar) > 70 {
		t.Fatalf("narrow: %q", bar)
	}
	if !strings.Contains(screenOf(m), "Alt+") && !strings.Contains(screenOf(m), "Ctrl+T") {
		t.Fatal("the toolbar should be on screen in Stamper")
	}
}

// The table editor shows the table in the middle of the screen, across and
// down, and a click still lands on the cell under it.
func TestStampTableCentred(t *testing.T) {
	m, _ := stampTest(t, "")
	press(m, "alt+3")
	rows := m.stampTableRows(30)
	top, at := -1, 0
	for i, r := range rows {
		if s := ansi.Strip(r); strings.Contains(s, "╭") {
			top, at = i, strings.Index(s, "╭")
			right := len([]rune(s)) - len([]rune(strings.TrimRight(s, " ")))
			left := runewidth.StringWidth(s[:at])
			if d := left - right; d < -3 || d > 3 {
				t.Fatalf("not centred across: %d left, %d right: %q", left, right, s)
			}
		}
	}
	if top < 8 {
		t.Fatalf("a short table should sit down in the middle, its top is row %d", top)
	}
	var hit stampHit
	for _, h := range m.stamp.tbl.hits {
		if h.r == 1 && h.c == 2 {
			hit = h
		}
	}
	m.stampTablePress(tea.Mouse{X: hit.x0 + 1, Y: hit.y, Button: tea.MouseLeft})
	if tb := m.stamp.tbl; tb.r != 1 || tb.c != 2 {
		t.Fatalf("a click on row 1, column 2 chose %d, %d", tb.r, tb.c)
	}
}

// Pages go in a codex of choice: its own pages stay, and doing it again
// replaces only this file's pages, where they were.
func TestStampIntoChosenCodex(t *testing.T) {
	m, path := stampTest(t, "◆ title\nOne\n\n▁ footer\n")
	id, cf, err := createCodex("My Book")
	if err != nil {
		t.Fatal(err)
	}
	cf.Pages = []*codexPage{{Layout: 1}, {Layout: 1}}
	saveCodex(id, cf)
	pick := func() {
		press(m, "alt+shift+c")
		if m.picker == nil {
			t.Fatalf("no list: %s", m.msg)
		}
		for i, it := range m.picker.items {
			if strings.Contains(ansi.Strip(it.label), "My Book") {
				m.picker.sel = i
			}
		}
		press(m, "enter")
	}
	pick()
	cf, _ = loadCodex(id)
	if cf.Title != "My Book" || len(cf.Pages) != 3 || cf.Pages[2].From == "" || len(codexList()) != 1 {
		t.Fatalf("%q %d pages, %d codexes: %s", cf.Title, len(cf.Pages), len(codexList()), m.msg)
	}
	if !strings.Contains(m.msg, "page 3 of 3") {
		t.Fatalf("message %q", m.msg)
	}
	cf.Pages = append(cf.Pages, &codexPage{Layout: 1, Turn: 7}) // a page added after
	saveCodex(id, cf)
	m.buf.Change(Pos{0, 0}, m.endOfFile(), "◆ title\nBig One\n\n▁ footer\n\n◆ title\nTwo\n\n▁ footer\n", "")
	pick()
	cf, _ = loadCodex(id)
	if len(cf.Pages) != 5 || cf.Pages[4].Turn != 7 || cf.Pages[2].From == "" || cf.Pages[3].From == "" || cf.Title != "My Book" {
		t.Fatalf("%d pages: %+v %s", len(cf.Pages), cf.Pages, m.msg)
	}
	if loadSettings()[stampCodexKey(path)] != id {
		t.Fatal("the choice should be remembered")
	}
}

// Lines stay as written, and a page too long for one codex page carries on
// over the next ones: nothing is cut off (a long list used to stop after two
// lines), a table split keeps its header row on top.
func TestStampCodexNothingCut(t *testing.T) {
	var list, table []string
	for i := 1; i <= 60; i++ {
		list = append(list, fmt.Sprintf("item %d game engine", i))
		table = append(table, fmt.Sprintf("| row %d | %d |", i, i*i))
	}
	m, path := stampTest(t, "◆ title\nDesigns\n\n¶ text\n"+strings.Join(list, "\n")+"\n\n╬ table\n| Name | Square |\n|---|---|\n"+strings.Join(table, "\n")+"\n\n▁ footer\nlast words\n")
	m.stampPutInCodex("")
	cf, err := loadCodex(loadSettings()[stampCodexKey(path)])
	if err != nil {
		t.Fatal(err)
	}
	room := m.stampRoom(cf)
	var all string
	heads := 0
	for i, p := range cf.Pages {
		if (i == 0) != (p.Layout == stampLayout) {
			t.Fatalf("page %d layout %d", i+1, p.Layout)
		}
		used, max := 0, room.whole
		if i == 0 {
			max = room.first
		}
		for _, e := range p.Els {
			if e.Head > 0 {
				continue
			}
			used += stampItem{el: e}.rows(room.w)
			all += e.Text + "\n"
			heads += strings.Count(e.Text, "Name")
		}
		if used > max {
			t.Fatalf("page %d takes %d rows, it has %d", i+1, used, max)
		}
	}
	for _, want := range append(list, "row 60", "last words") {
		if !strings.Contains(all, want+"\n") && !strings.Contains(all, keepSpaces(want)) {
			t.Fatalf("%q is missing", want)
		}
	}
	if len(cf.Pages) < 4 || heads < 2 {
		t.Fatalf("%d pages, %d table headers", len(cf.Pages), heads)
	}
}

// Every title starts a new page, also without a footer before it, in the
// codex and in Stamper's page numbers.
func TestStampTitleStartsPage(t *testing.T) {
	m, path := stampTest(t, "◆ title\nOne\n\n¶ text\nwords\n\n◆ title\nTwo\n\n▁ footer\nend\n")
	pages, problem, _ := stampPages(m.buf.Lines)
	if problem != "" || len(pages) != 2 {
		t.Fatalf("%d pages, %q", len(pages), problem)
	}
	if s := screenOf(m); !strings.Contains(s, "page 2") || !strings.Contains(s, "end of page 2") {
		t.Fatalf("Stamper should number the second title's page 2:\n%s", s)
	}
	m.stampPutInCodex("")
	cf, _ := loadCodex(loadSettings()[stampCodexKey(path)])
	if len(cf.Pages) != 2 || cf.Pages[1].Els[0].Text != "Two" {
		t.Fatalf("%d codex pages", len(cf.Pages))
	}
}
