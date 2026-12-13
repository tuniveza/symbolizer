package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func readStr(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// twinTest is a model with its own folders and a fresh list of twins.
func twinTest(t *testing.T) *Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	twinMu.Lock()
	twinLoaded, twinPairs = false, nil
	twinMu.Unlock()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	return m
}

// In Stamper a .txt file is worked on as a copy ending in .stamped; the .txt
// never gets a stamp, keeps the same text, and comes back on leaving Stamper.
func TestStampTwinKeepsOriginalInSync(t *testing.T) {
	m := twinTest(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "notes.txt")
	twin := filepath.Join(dir, "notes.stamped")
	os.WriteFile(src, []byte("My notes\n\nFirst paragraph.\n"), 0o644)
	m.openPath(src)
	m.setMode(stampMode)

	if m.buf.Path != twin {
		t.Fatalf("Stamper should put notes.stamped in the tab, has %s", m.buf.Path)
	}
	if got := readStr(t, twin); got != "My notes\n\nFirst paragraph.\n" {
		t.Fatalf("the twin should start as a copy, has %q", got)
	}
	if len(m.tabs) != 1 {
		t.Fatalf("one tab, not %d", len(m.tabs))
	}

	press(m, "alt+1") // the first paragraph: a title
	typeStr(m, "Big ")
	m.saveNow()
	if got := readStr(t, twin); !strings.Contains(got, "◆ title\nBig My notes") {
		t.Fatalf("the twin should have the stamp: %q", got)
	}
	if got := readStr(t, src); got != "Big My notes\n\nFirst paragraph.\n" {
		t.Fatalf("notes.txt should have the same text and no stamps: %q", got)
	}

	// Another program changes notes.txt; going back to Stamper keeps the stamp.
	m.setMode(0)
	if m.buf.Path != src || strings.Contains(m.buf.Text(), "◆") {
		t.Fatalf("leaving Stamper should bring notes.txt back: %s %q", m.buf.Path, m.buf.Text())
	}
	os.WriteFile(src, []byte("Intro\nBig My notes\n\nFirst paragraph.\nMore.\n"), 0o644)
	m.reload()
	m.buf.ModTime = time.Time{}
	m.closeTab()
	m.openPath(src)
	m.setMode(stampMode)
	if got := readStr(t, twin); got != "Intro\n◆ title\nBig My notes\n\nFirst paragraph.\nMore.\n" {
		t.Fatalf("the twin should take the new text and keep its stamp: %q", got)
	}
	if got := readStr(t, src); got != "Intro\nBig My notes\n\nFirst paragraph.\nMore.\n" {
		t.Fatalf("notes.txt should be left as the other program wrote it: %q", got)
	}
}

// A .stamped file made by hand never writes over a text file that only shares its name.
func TestStampHandMadeLeavesNamesakeAlone(t *testing.T) {
	m := twinTest(t)
	dir := t.TempDir()
	other := filepath.Join(dir, "book.txt")
	os.WriteFile(other, []byte("not related\n"), 0o644)
	p := filepath.Join(dir, "book.stamped")
	os.WriteFile(p, []byte("◆ title\nA book\n"), 0o644)
	m.openPath(p)
	typeStr(m, "x")
	m.saveNow()
	if got := readStr(t, other); got != "not related\n" {
		t.Fatalf("book.txt should be untouched: %q", got)
	}
}

func TestRestamp(t *testing.T) {
	got := strings.Join(restamp(
		[]string{"a", "new", "b", "c"},
		[]string{"◆ title", "a", "¶ text", "gone", "b", "▁ footer"}), "|")
	if want := "◆ title|a|new|¶ text|b|c|▁ footer"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// A text file that gets on screen in Stamper some other way (a panel, a
// click, a session coming back) becomes its twin too, after the next key.
func TestStampTwinAnyWay(t *testing.T) {
	m := twinTest(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	os.WriteFile(a, []byte("one\n"), 0o644)
	os.WriteFile(b, []byte("two\n"), 0o644)
	m.openPath(a)
	m.openPath(b)
	m.setMode(stampMode) // b becomes b.stamped
	m.storeTab()
	m.showTab(0) // a.txt, not through switchTab
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	if m.buf.Path != filepath.Join(dir, "a.stamped") {
		t.Fatalf("a.txt on screen in Stamper should become a.stamped, is %s", m.buf.Path)
	}
}
