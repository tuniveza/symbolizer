package main

import (
	"fmt"
	"strings"
	"testing"
)

const jagged = "| Fish | Count | Where it lives |\n|------|:-----:|---|\n| Cod  | 3     | North Atlantic |\n| Eel | 12 | ★ rivers |\n\nsome words here\n"

// A table's rows share one left edge on centred lines, in the middle.
func TestTextTableOneEdge(t *testing.T) {
	for _, wrap := range []bool{true, false} {
		m := newTest(t, jagged)
		m.hl.Name = "Markdown"
		m.wrap = wrap
		o := m.rowOffset(0, 0)
		for r := 1; r < 4; r++ {
			if got := m.rowOffset(r, 0); got != o {
				t.Fatalf("wrap %v: row %d at %d, row 0 at %d", wrap, r, got, o)
			}
		}
		w := len([]rune(string(m.buf.Lines[0])))
		if left, right := o, m.textWidth()-1-w-o; left-right < -1 || left-right > 1 {
			t.Fatalf("wrap %v: not in the middle: %d left, %d right", wrap, left, right)
		}
		if m.rowOffset(5, 0) == o {
			t.Fatalf("wrap %v: the words under the table are centred by themselves", wrap)
		}
	}
}

// Leaving a table lines it up; :--: is kept; Ctrl+Z puts it back.
func TestTextTableLinedUp(t *testing.T) {
	m := newTest(t, jagged)
	m.hl.Name = "Markdown"
	for i := 0; i < 5; i++ {
		press(m, "down")
	}
	want := "| Fish | Count | Where it lives |\n|------|:-----:|----------------|\n| Cod  |   3   | North Atlantic |\n| Eel  |  12   | ★ rivers       |"
	got := firstLines(m, 0, 4)
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if m.buf.Cursor.Row != 5 {
		t.Fatalf("the cursor moved: %+v", m.buf.Cursor)
	}
	press(m, "ctrl+z")
	if got := firstLines(m, 0, 4); got+"\n\nsome words here\n" != jagged {
		t.Fatalf("Ctrl+Z: %s", got)
	}
}

// Code files and lone | lines are left alone.
func TestTextTableOnlyTables(t *testing.T) {
	m := newTest(t, "| a | b |\n|-|-|\n| c | d |\n\nx\n")
	m.hl.Name = "Go"
	for i := 0; i < 4; i++ {
		press(m, "down")
	}
	if string(m.buf.Lines[0]) != "| a | b |" {
		t.Fatalf("a Go file's text changed: %q", string(m.buf.Lines[0]))
	}
	m = newTest(t, "| one\n| two\n\nx\n")
	m.hl.Name = "Markdown"
	press(m, "down")
	press(m, "down")
	press(m, "down")
	if string(m.buf.Lines[0]) != "| one" {
		t.Fatalf("not a table, but changed: %q", string(m.buf.Lines[0]))
	}
}

// In Stamper a ╬ table is lined up without a line of dashes, and drawn whole.
func TestStampTableLinedUp(t *testing.T) {
	m, _ := stampTest(t, "╬ table\n| Fish | Count |\n| Cod | 3 |\n| Eel | 12 |\n\nend\n")
	m.buf.Cursor = Pos{1, 0}
	press(m, "down")
	press(m, "down")
	press(m, "down")
	if got := firstLines(m, 1, 4); got != "| Fish | Count |\n| Cod  | 3     |\n| Eel  | 12    |" {
		t.Fatalf("got\n%s", got)
	}
	s := screenOf(m)
	for _, w := range []string{"╭──────┬───────╮", "│ Cod  │ 3     │", "╰──────┴───────╯"} {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q:\n%s", w, s)
		}
	}
}

// Tab / Shift+Tab go from element to element in Stamper, round at the ends.
func TestStampTabSteps(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nThe Sea\n\nloose words\n\n╬ table\n| a | b |\n\n▁ footer\n")
	var rows []int
	for i := 0; i < 5; i++ {
		press(m, "tab")
		rows = append(rows, m.buf.Cursor.Row)
	}
	if got := fmt.Sprint(rows); got != "[3 6 8 1 3]" {
		t.Fatalf("Tab went to rows %v", rows)
	}
	press(m, "shift+tab")
	press(m, "shift+tab")
	if m.buf.Cursor.Row != 8 {
		t.Fatalf("Shift+Tab twice from row 3: row %d, want 8 (round from the top)", m.buf.Cursor.Row)
	}
	if !strings.Contains(m.msg, "footer") {
		t.Fatalf("message %q", m.msg)
	}
}

func firstLines(m *Model, from, to int) string {
	var out []string
	for _, l := range m.buf.Lines[from:to] {
		out = append(out, string(l))
	}
	return strings.Join(out, "\n")
}

// Esc out of the table editor leaves the table lined up.
func TestStampTableEditorLinesUp(t *testing.T) {
	m, _ := stampTest(t, "| Fish | Count |\n| Cod | 3 |\n\nend\n")
	press(m, "alt+3") // stamps it and opens the editor
	press(m, "esc")
	if got := firstLines(m, 1, 3); got != "| Fish | Count |\n| Cod  | 3     |" {
		t.Fatalf("got\n%s", got)
	}
}

// The last area in the file still gets the bottom of its frame, on the row
// past the end (a table there used to stay open).
func TestStampLastAreaClosed(t *testing.T) {
	m, _ := stampTest(t, "╬ table\n| a | b |\n|---|---|\n| c | d |")
	if s := screenOf(m); !strings.Contains(s, "╰───┴───╯") {
		t.Fatalf("no bottom under the last table:\n%s", s)
	}
	m, _ = stampTest(t, "◆ title\nSea\n")
	if s := screenOf(m); !strings.Contains(s, "╚═") {
		t.Fatalf("no bottom under the last title:\n%s", s)
	}
}

// An empty area: the blank line under its stamp is inside the frame, where
// the words go, not its bottom edge.
func TestStampEmptyAreaInside(t *testing.T) {
	m, _ := stampTest(t, "◆ title\nSea\n\n¶ text\n\n")
	m.buf.Cursor = Pos{4, 0}
	rows := strings.Split(screenOf(m), "\n")
	if r := rows[textTop+4]; !strings.Contains(r, "│") || strings.Contains(r, "╰") {
		t.Fatalf("line 5 should be inside the frame: %q", r)
	}
	if r := rows[textTop+5]; !strings.Contains(r, "╰") {
		t.Fatalf("the frame should close under line 5: %q", r)
	}
}
