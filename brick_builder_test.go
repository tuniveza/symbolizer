package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// brTestBook: a few of brick's book entries, as brick serve's "book" answer gives them.
func brTestBook() map[string]any {
	e := func(name, say string, holds bool, needs ...string) any {
		n := []any{}
		for _, x := range needs {
			n = append(n, x)
		}
		return map[string]any{"name": name, "say": say, "holds": holds, "needs": n}
	}
	return map[string]any{
		"bricks": []any{
			e("write", "write {what to write}[ in {colour}]", false, "console"),
			e("beep", "beep", false, "console"),
			e("repeat", "repeat {how many} times:", true, "console"),
			e("remove", "remove the first from {list}", false, "list"),
			e("spawn", "make a {kind}[ with {numbers, like x 5}]", false, "pool"),
		},
		"families": map[string]any{"list": "stored value", "pool": "stored value"},
	}
}

func newBuilderTest(t *testing.T, text string) *Model {
	t.Helper()
	m := newTest(t, text)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.mode = brickMode
	m.hl.brick = true
	s := m.br()
	s.bd.asked = true // the book comes from the test, not from brick
	m.builderBook(brTestBook())
	s.watch = map[string]any{"things": []any{}, "yours": []any{}}
	press(m, "alt+b")
	if !s.bd.on {
		t.Fatal("Alt+B didn't open the builder")
	}
	return m
}

func TestBuilderShowsBlocksInsideOthers(t *testing.T) {
	m := newBuilderTest(t, "set score to 0\nrepeat 3 times:\n  add 1 to score\nwrite score\n")
	screen := screenText(m)
	for _, want := range []string{"Program", "set score to 0", "▐ repeat 3 times:", "│  ▐ add 1 to score", "└──", "▐ write score", "Enter add a block"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the builder doesn't show %q:\n%s", want, screen)
		}
	}
}

func TestBuilderAddsInsideALoop(t *testing.T) {
	m := newBuilderTest(t, "set score to 0\nrepeat 3 times:\n  add 1 to score\nwrite score\n")
	press(m, "down") // the repeat
	press(m, "enter")
	if !strings.Contains(screenText(m), "Fits inside") {
		t.Fatalf("the tray should add inside the loop:\n%s", screenText(m))
	}
	typeStr(m, "wri")
	press(m, "enter") // write
	typeStr(m, "hello")
	if !strings.Contains(screenText(m), "write hello") {
		t.Fatalf("the form should show what it writes:\n%s", screenText(m))
	}
	press(m, "enter") // next field: colour (left out when empty)
	press(m, "enter")
	want := "set score to 0\nrepeat 3 times:\n  add 1 to score\n  write hello\nwrite score\n"
	if got := m.buf.Text(); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	press(m, "ctrl+z")
	if got := m.buf.Text(); got != "set score to 0\nrepeat 3 times:\n  add 1 to score\nwrite score\n" {
		t.Fatalf("Ctrl+Z should take the block back: %q", got)
	}
}

func TestBuilderAddsAfterWithAColour(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	press(m, "enter")
	typeStr(m, "write")
	press(m, "enter")
	typeStr(m, "b")
	press(m, "tab")
	typeStr(m, "red")
	press(m, "enter")
	if got := m.buf.Text(); got != "write a\nwrite b in red\n" {
		t.Fatalf("text = %q", got)
	}
}

func TestBuilderFirstBlockAndNoHoles(t *testing.T) {
	m := newBuilderTest(t, "")
	if !strings.Contains(screenText(m), "No blocks yet") {
		t.Fatalf("an empty program should say so:\n%s", screenText(m))
	}
	typeStr(m, "be") // a letter opens the tray
	press(m, "enter")
	if got := m.buf.Text(); got != "beep" {
		t.Fatalf("text = %q", got)
	}
}

func TestBuilderOffersOnlyWhatFits(t *testing.T) {
	m := newBuilderTest(t, "write a\nmake a list called pets\nwrite b\n")
	s := m.br()
	s.watch["things"] = []any{
		map[string]any{"kind": "console", "line": 0.0},
		map[string]any{"kind": "list", "called": "pets", "line": 2.0},
		map[string]any{"kind": "pool", "called": "star", "line": 3.0},
	}
	press(m, "enter") // after "write a": no list yet
	if strings.Contains(screenText(m), "remove") {
		t.Fatalf("'remove' needs a list, and none is made before line 2:\n%s", screenText(m))
	}
	press(m, "esc")
	press(m, "end") // after "write b": the list is there, and a star
	press(m, "enter")
	screen := screenText(m)
	if !strings.Contains(screen, "remove") || !strings.Contains(screen, "make a star") {
		t.Fatalf("after line 2 a list fits, and the star kind gives 'make a star':\n%s", screen)
	}
}

func TestBuilderTrayYoursFirstAndWholeWords(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	s := m.br()
	s.watch["yours"] = []any{"greet {someone}"}
	s.watch["things"] = []any{map[string]any{"kind": "pool", "called": "star", "line": 1.0}}
	s.bd.book = append(s.bd.book, map[string]any{"name": "start", "say": "start a timer as {timer name}", "needs": []any{"console"}})
	press(m, "end")
	press(m, "enter")
	screen := screenText(m)
	if !strings.Contains(screen, "── yours ──") || strings.Index(screen, "greet someone") > strings.Index(screen, "── bricks ──") {
		t.Fatalf("your own blocks should come first:\n%s", screen)
	}
	typeStr(m, "star")
	items := m.brFits(1)
	if len(items) < 2 || items[0].label != "make a star" || items[1].brick != "start" {
		t.Fatalf("'star' should pick make a star before start: %+v", items)
	}
}

func TestBuilderOneEntryPerButton(t *testing.T) {
	m := newBuilderTest(t, "open a window\nmake a button called start\nmake a button called stop\n")
	s := m.br()
	s.bd.book = append(s.bd.book, map[string]any{"name": "when clicked", "say": "when {button} is clicked:", "holds": true, "needs": []any{"gui element"}})
	s.bd.families["button"] = "gui element"
	s.watch["things"] = []any{
		map[string]any{"kind": "window", "line": 1.0},
		map[string]any{"kind": "button", "called": "start", "line": 2.0},
		map[string]any{"kind": "button", "called": "stop", "line": 3.0},
	}
	var labels []string
	for _, it := range m.brFits(3) {
		labels = append(labels, it.label)
	}
	all := strings.Join(labels, " | ")
	if !strings.Contains(all, "when start is clicked:") || !strings.Contains(all, "when stop is clicked:") || !strings.Contains(all, "write …") {
		t.Fatalf("tray: %s", all)
	}
	press(m, "end")
	press(m, "enter")
	typeStr(m, "stop is")
	press(m, "enter") // no holes left: written at once, with a line inside to come
	if got := m.buf.Text(); got != "open a window\nmake a button called start\nmake a button called stop\nwhen stop is clicked:\n" {
		t.Fatalf("text = %q", got)
	}
}

func TestBuilderTrayReadsTypedWords(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	s := m.br()
	press(m, "enter")
	typeStr(m, "say hi twice")
	s.bd.suggest = map[string]any{"words": "say hi twice", "line": "write hi twice", "bricks": []any{"repeat", "write"},
		"ranked": []any{map[string]any{"brick": "repeat", "share": 0.8}, map[string]any{"brick": "write", "share": 0.1}}}
	items := m.brFits(1)
	if len(items) < 3 || items[0].label != "↵ write hi twice" || items[1].brick != "repeat" || items[2].brick != "write" {
		t.Fatalf("the brain's block first, then the bricks the words point at: %+v", items)
	}
	if !strings.Contains(screenText(m), "brick reads your words") {
		t.Fatalf("the tray should say where these came from:\n%s", screenText(m))
	}
	press(m, "enter")
	if got := m.buf.Text(); got != "write a\nwrite hi twice\n" {
		t.Fatalf("Enter drops the block as brick read it: %q", got)
	}
}

func TestBuilderEditsAndRemoves(t *testing.T) {
	m := newBuilderTest(t, "write a\nrepeat 2 times:\n  write b\nwrite c\n")
	press(m, "e")
	press(m, "backspace")
	typeStr(m, "z")
	press(m, "enter")
	if got := m.buf.Text(); got != "write z\nrepeat 2 times:\n  write b\nwrite c\n" {
		t.Fatalf("after E: %q", got)
	}
	press(m, "down")
	press(m, "delete") // the loop and what's inside it
	if got := m.buf.Text(); got != "write z\nwrite c\n" {
		t.Fatalf("after Del: %q", got)
	}
	press(m, "end")
	press(m, "delete") // the last line
	if got := m.buf.Text(); got != "write z\n" {
		t.Fatalf("after removing the last: %q", got)
	}
}

func TestBuilderBundles(t *testing.T) {
	m := newBuilderTest(t, "# notes\nwrite a\nwrite b\nwrite c\n")
	press(m, "home")
	press(m, "shift+down")
	press(m, "g")
	typeStr(m, "two letters")
	press(m, "enter")
	want := "# notes\nto two letters means:\n  write a\n  write b\n\ntwo letters\nwrite c\n"
	if got := m.buf.Text(); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	press(m, "ctrl+z")
	if got := m.buf.Text(); got != "# notes\nwrite a\nwrite b\nwrite c\n" {
		t.Fatalf("one Ctrl+Z should undo the whole bundle: %q", got)
	}
}

func TestBuilderWontBundleALoop(t *testing.T) {
	m := newBuilderTest(t, "repeat 2 times:\n  write b\nwrite c\n")
	press(m, "shift+down")
	press(m, "g")
	if m.br().bd.form != nil || !strings.Contains(m.msg, "can't hold a loop") {
		t.Fatalf("bundling a loop should be refused, got form=%v msg=%q", m.br().bd.form, m.msg)
	}
}

func TestBuilderHasNoTextCursor(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	if m.cursor() != nil {
		t.Fatal("the text cursor shouldn't show over the blocks")
	}
}

func TestBuilderAsksForTheLiveWindowOfAnUntouchedFile(t *testing.T) {
	m := newTest(t, "open a window called Live, 360 by 240\nmake a button called start saying Go at 30 40\n")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.mode = brickMode
	m.hl.brick = true
	s := m.br()
	s.bd.asked = true
	m.buf.version = 0 // opened, not edited
	s.checkedV = 0
	s.watch = map[string]any{"ok": true, "window": true, "things": []any{}}
	press(m, "alt+b")
	if s.bd.shownV != 1 {
		t.Fatalf("the builder should ask for the live window of version 0 (shownV=%d)", s.bd.shownV)
	}
}

func TestBuilderGivesTheTextBack(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	press(m, "alt+b")
	if m.br().bd.on || !strings.Contains(screenText(m), "write a") {
		t.Fatal("Alt+B should give the text back")
	}
	typeStr(m, "x") // the editor has the keys again
	if !strings.Contains(m.buf.Text(), "x") {
		t.Fatalf("typing should go into the text: %q", m.buf.Text())
	}
}

// ---- the mouse ----

func mouseAt(m *Model, kind string, x, y int) {
	ms := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
	switch kind {
	case "press":
		m.Update(tea.MouseClickMsg(ms))
	case "move":
		m.Update(tea.MouseMotionMsg(ms))
	case "release":
		m.Update(tea.MouseReleaseMsg(ms))
	}
}

func hitFor(t *testing.T, m *Model, kind string, ok func(brHit) bool) brHit {
	t.Helper()
	screenText(m) // draw: the hits are noted while drawing
	for _, h := range m.br().bd.hits {
		if h.kind == kind && ok(h) {
			return h
		}
	}
	t.Fatalf("nothing of kind %s on screen", kind)
	return brHit{}
}

func dragMouse(m *Model, x0, y0, x1, y1 int) {
	mouseAt(m, "press", x0, y0)
	mouseAt(m, "move", (x0+x1)/2, (y0+y1)/2)
	mouseAt(m, "move", x1, y1)
	screenText(m)
	mouseAt(m, "release", x1, y1)
}

func TestBuilderMouseClickAndDoubleClick(t *testing.T) {
	m := newBuilderTest(t, "write a\nwrite hello in red\n")
	h := hitFor(t, m, "block", func(h brHit) bool { return h.row == 1 })
	mouseAt(m, "press", h.x0+3, h.y)
	mouseAt(m, "release", h.x0+3, h.y)
	if m.br().bd.row != 1 {
		t.Fatalf("a click chooses the block (row %d)", m.br().bd.row)
	}
	mouseAt(m, "press", h.x0+3, h.y)
	mouseAt(m, "release", h.x0+3, h.y)
	if m.br().bd.form == nil {
		t.Fatal("a double click changes its words")
	}
}

func TestBuilderMouseDragsABlock(t *testing.T) {
	m := newBuilderTest(t, "write a\nwrite b\nwrite c\n")
	a := hitFor(t, m, "block", func(h brHit) bool { return h.row == 0 })
	end := hitFor(t, m, "slot", func(h brHit) bool { return h.slot.label == "at the end" })
	dragMouse(m, a.x0+3, a.y, a.x0+3, end.y)
	if got := m.buf.Text(); got != "write b\nwrite c\nwrite a\n" {
		t.Fatalf("the first block dragged to the end: %q", got)
	}
	press(m, "ctrl+z")
	if got := m.buf.Text(); got != "write a\nwrite b\nwrite c\n" {
		t.Fatalf("one Ctrl+Z puts it back: %q", got)
	}
}

func TestBuilderMouseDragsABrickIntoALoop(t *testing.T) {
	m := newBuilderTest(t, "repeat 2 times:\n  write a\nwrite b\n")
	press(m, "enter") // open the tray
	item := hitFor(t, m, "item", func(h brHit) bool {
		row, _, _ := m.brInsertAt()
		return m.brFits(row)[h.item].brick == "beep"
	})
	closing := hitFor(t, m, "slot", func(h brHit) bool { return strings.HasPrefix(h.slot.label, "inside") })
	dragMouse(m, item.x0+2, item.y, 5, closing.y)
	if got := m.buf.Text(); got != "repeat 2 times:\n  write a\n  beep\nwrite b\n" {
		t.Fatalf("beep dropped on the loop's end, inside it: %q", got)
	}
}

func TestBuilderToolbar(t *testing.T) {
	m := newBuilderTest(t, "write a\n")
	add := hitFor(t, m, "tool", func(h brHit) bool { return h.tool == "add" })
	mouseAt(m, "press", add.x0+1, add.y)
	mouseAt(m, "release", add.x0+1, add.y)
	if !m.br().bd.tray {
		t.Fatal("+ Add opens the tray")
	}
	press(m, "esc")
	lay := hitFor(t, m, "tool", func(h brHit) bool { return h.tool == "layout" })
	mouseAt(m, "press", lay.x0+1, lay.y)
	if !m.br().bd.layout || !strings.Contains(screenText(m), "No window yet") {
		t.Fatal("⊞ Layout shows the window (none yet)")
	}
}

func TestBuilderLayoutDragsAButton(t *testing.T) {
	m := newBuilderTest(t, "open a window called Live, 400 by 300\nmake a button called start saying Go at 40 40\n")
	m.br().bd.layout = true
	screen := screenText(m)
	if !strings.Contains(screen, "[ Live ]") || !strings.Contains(screen, "Go") {
		t.Fatalf("the layout draws the window and its button:\n%s", screen)
	}
	e := hitFor(t, m, "elem", func(h brHit) bool { return h.elem.Name == "start" })
	dragMouse(m, e.x0, e.y, e.x0+5, e.y+2)
	line := string(m.buf.Lines[1])
	if !strings.Contains(line, "at ") || strings.Contains(line, "at 40 40") {
		t.Fatalf("the button's line gets its new place: %q", line)
	}
	e = hitFor(t, m, "elem", func(h brHit) bool { return h.elem.Name == "start" })
	mouseAt(m, "press", e.x0, e.y)
	mouseAt(m, "release", e.x0, e.y)
	if m.br().bd.forElem != "start" || !m.br().bd.tray {
		t.Fatal("a click on a thing opens the tray with its actions")
	}
}

func TestBuilderFormsComeFilledIn(t *testing.T) {
	m := newBuilderTest(t, "")
	s := m.br()
	s.bd.book = append(s.bd.book, map[string]any{"name": "window window open plan", "say": "open a window called {title}[, {size, like 400 by 300}]", "needs": []any{"console"}})
	typeStr(m, "open")
	press(m, "enter")
	press(m, "enter") // title: My Window
	press(m, "enter") // size: 400 by 300
	if got := m.buf.Text(); got != "open a window called My Window, 400 by 300" {
		t.Fatalf("no typing at all: %q", got)
	}
}
