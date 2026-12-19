package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// stampRowY is the screen row line r is drawn on (its first row).
func stampRowY(t *testing.T, m *Model, r int) int {
	t.Helper()
	for i, v := range m.screenRows() {
		if v.r == r && v.k == 0 {
			return m.textY() + i
		}
	}
	t.Fatalf("line %d is not on screen", r+1)
	return 0
}

func stampBarX(t *testing.T, m *Model, act string) int {
	t.Helper()
	screenText(m) // draws the toolbar, so its buttons are known
	for _, h := range m.sp().barHits {
		if h.act == act {
			return h.x0 + 1
		}
	}
	t.Fatalf("no %q button on the toolbar", act)
	return 0
}

// A click on a toolbar stamp stamps the paragraph the cursor is in; on
// highlighted lines, exactly those.
func TestStampBarClick(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n\nThe keeper climbed.\nEvery night.\n")
	m.buf.Cursor = Pos{4, 2}
	click(m, stampBarX(t, m, "2"), m.height-3, tea.MouseLeft)
	if got := m.buf.Text(); got != "◆ title\nThe Sea\n\n¶ text\nThe keeper climbed.\nEvery night." {
		t.Fatalf("got %q", got)
	}
	press(m, "ctrl+z")
	// highlight one line of the paragraph: only it becomes a title
	a := Pos{3, 0}
	m.buf.Anchor, m.buf.Cursor = &a, Pos{3, 5}
	click(m, stampBarX(t, m, "1"), m.height-3, tea.MouseLeft)
	if got := m.buf.Text(); got != "◆ title\nThe Sea\n\n◆ title\nThe keeper climbed.\n\nEvery night." {
		t.Fatalf("highlight got%q", got)
	}
	press(m, "ctrl+z")
	if got := m.buf.Text(); got != "◆ title\nThe Sea\n\nThe keeper climbed.\nEvery night." {
		t.Fatalf("one undo step should take it all back:%q", got)
	}
	click(m, stampBarX(t, m, "menu"), m.height-3, tea.MouseLeft)
	if !m.sp().menu {
		t.Fatal("Ctrl+T on the toolbar opens the panel")
	}
}

func TestStampLinesText(t *testing.T) {
	for _, c := range []struct {
		in       string
		kind     int
		from, to int
		want     string
	}{
		// the middle of a text block: what follows keeps its stamp
		{"¶ text\none\ntwo\nthree", skDiagram, 2, 3, "¶ text\none\n◇ diagram\ntwo\n¶ text\nthree"},
		// a whole area: its stamp is taken over
		{"¶ text\none\ntwo\n\n▁ footer", skTitle, 1, 3, "◆ title\none\ntwo\n\n▁ footer"},
		// over two areas: the stamp between them goes
		{"¶ text\none\n\n¶ text\ntwo", skText, 1, 5, "¶ text\none\n\ntwo"},
		// a title ends its paragraph where the highlight ends
		{"one\ntwo", skTitle, 0, 1, "◆ title\none\n\ntwo"},
	} {
		out, _, ok := stampLinesText(strings.Split(c.in, "\n"), c.kind, c.from, c.to)
		if got := strings.Join(out, "\n"); !ok || got != c.want {
			t.Errorf("%q %d %d–%d:\ngot  %q\nwant %q", c.in, c.kind, c.from, c.to, got, c.want)
		}
	}
	if _, _, ok := stampLinesText([]string{"a", "", ""}, skText, 1, 3); ok {
		t.Error("blank lines alone are not stamped")
	}
}

// A frame's top (its stamp line) dragged up or down moves where the area
// starts; the whole drag is one undo step.
func TestStampDragTop(t *testing.T) {
	text := "◆ title\nThe Sea\n\nThe keeper climbed.\nEvery night.\n¶ text\nThe sea was loud.\n\n▁ footer"
	m, _ := stampTest(t, text)
	y := stampRowY(t, m, 5) // the text block's stamp
	m.Update(tea.MouseClickMsg(tea.Mouse{X: 30, Y: y, Button: tea.MouseLeft}))
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: 30, Y: y - 1, Button: tea.MouseLeft}))
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: 30, Y: y - 2, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: 30, Y: y - 2, Button: tea.MouseLeft}))
	want := "◆ title\nThe Sea\n\n¶ text\nThe keeper climbed.\nEvery night.\nThe sea was loud.\n\n▁ footer"
	if got := m.buf.Text(); got != want {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(m.msg, "holds lines 5–7") {
		t.Fatalf("it says what the area holds: %q", m.msg)
	}
	press(m, "ctrl+z")
	if got := m.buf.Text(); got != strings.TrimSuffix(text, "\n") {
		t.Fatalf("one undo step takes the drag back:%q", got)
	}
	// it cannot pass the title's stamp
	y = stampRowY(t, m, 5)
	dragTo(m, 30, y, 30, stampRowY(t, m, 0)-1, tea.MouseLeft)
	if got := m.buf.Text(); !strings.HasPrefix(got, "◆ title\n¶ text\nThe Sea") {
		t.Fatalf("held at the title:%q", got)
	}
}

// A title's bottom (the blank line under it) dragged down takes in the next
// paragraph; dragged up, it ends the title earlier.
func TestStampDragBottom(t *testing.T) {
	text := "◆ title\nThe Sea\nby the shore\n\nA subtitle\n\n▁ footer"
	m, _ := stampTest(t, text)
	if m.stampLook().roles[3] != frBottom {
		t.Fatal("line 4 should be the title's bottom")
	}
	dragTo(m, 30, stampRowY(t, m, 3), 30, stampRowY(t, m, 4), tea.MouseLeft)
	if got := m.buf.Text(); got != "◆ title\nThe Sea\nby the shore\nA subtitle\n\n▁ footer" {
		t.Fatalf("down got%q", got)
	}
	press(m, "ctrl+z")
	dragTo(m, 30, stampRowY(t, m, 3), 30, stampRowY(t, m, 2), tea.MouseLeft)
	if got := m.buf.Text(); got != "◆ title\nThe Sea\n\nby the shore\n\nA subtitle\n\n▁ footer" {
		t.Fatalf("up got%q", got)
	}
	// a plain click on an edge only moves the cursor
	press(m, "ctrl+z")
	click(m, 30, stampRowY(t, m, 0), tea.MouseLeft)
	if m.buf.Text() != strings.TrimSuffix(text, "\n") || m.sp().drag != nil {
		t.Fatalf("a click changed the text: %q", m.buf.Text())
	}
}

// Ctrl+T shows a panel with a drawing of every frame; a click on a row chooses it.
func TestStampMenuPanel(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n\nThe keeper climbed.\n")
	press(m, "ctrl+t")
	scr := screenText(m)
	for _, want := range []string{"S T A M P S", "╔═ ◆\u00a0title", "╭─ ¶\u00a0text", "╬\u00a0table", "┌╌ ◇\u00a0diagram", "╶┈ ▁\u00a0footer", "unstamp", "stamp the rest", "make the codex"} {
		if !strings.Contains(scr, want) {
			t.Fatalf("missing %q in\n%s", want, scr)
		}
	}
	press(m, "esc")
	if m.sp().menu || m.msg != "" || strings.Contains(screenText(m), "S T A M P S") {
		t.Fatalf("Esc closes it, saying nothing: %q", m.msg)
	}
	m.buf.Cursor = Pos{3, 0}
	press(m, "ctrl+t")
	screenText(m)
	y := -1
	for _, h := range m.sp().menuHits {
		if h.act == "2" {
			y = h.y0 + 1 // the drawing's middle row
		}
	}
	lines := strings.Split(screenText(m), "\n")
	if y < 0 || !strings.Contains(lines[y], "The keeper climbed…") {
		t.Fatalf("the text block's row is not where it says (%d)", y)
	}
	click(m, m.width/2, y, tea.MouseLeft)
	if got := m.buf.Text(); got != "◆ title\nThe Sea\n\n¶ text\nThe keeper climbed." || m.sp().menu {
		t.Fatalf("got %q", got)
	}
	// a click outside the panel closes it
	press(m, "ctrl+t")
	screenText(m)
	click(m, 0, m.height-4, tea.MouseLeft)
	if m.sp().menu {
		t.Fatal("a click outside closes the panel")
	}
}
