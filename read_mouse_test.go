package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// readFind is where the last drawing put act (and arg, for a PDF or a shelf).
func readFind(t *testing.T, m *Model, act string, arg int) (int, int) {
	t.Helper()
	_ = m.View()
	for _, h := range m.read.hits {
		if h.act == act && h.arg == arg {
			return h.x0, h.y
		}
	}
	t.Fatalf("no %q (%d) on screen; hits %+v", act, arg, m.read.hits)
	return 0, 0
}

// Read mode with the mouse: a click chooses, a double click reads, the
// buttons turn pages, change the view and go back to the shelves.
func TestReadModeMouse(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // the views clicked here are not the owner's
	root := readTestHome(t)
	readSave(readScan(root, nil))
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.setMode(readMode)
	r := m.read
	shelves, _ := r.shelvesFound()
	if len(shelves) < 2 {
		t.Fatalf("shelves %v", shelves)
	}
	x, y := readFind(t, m, "shelf", 1)
	click(m, x, y, tea.MouseLeft)
	if r.shelf != 1 {
		t.Fatalf("shelf click: shelf %d", r.shelf)
	}
	x, y = readFind(t, m, "pdf", 0)
	click(m, x+3, y, tea.MouseLeft)
	if r.doc != nil || r.sel != 0 {
		t.Fatal("one click opened the PDF")
	}
	click(m, x+3, y, tea.MouseLeft) // a double click
	if r.doc == nil {
		t.Fatal("double click did not open the PDF")
	}
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "Page ›") || !strings.Contains(v, "‹ Shelves") {
		t.Fatalf("no buttons:\n%s", v)
	}
	r.doc.page = 1
	x, y = readFind(t, m, "next", 0)
	click(m, x, y, tea.MouseLeft)
	if r.doc.pdf.Pages > 1 && r.doc.page != 2 {
		t.Fatalf("Page › : page %d", r.doc.page)
	}
	view := r.doc.view
	x, y = readFind(t, m, "view", 0)
	click(m, x, y, tea.MouseLeft)
	if r.doc.view == view {
		t.Fatal("View button did not change the view")
	}
	m.Update(tea.MouseWheelMsg(tea.Mouse{X: 10, Y: 10, Button: tea.MouseWheelDown})) // must not crash
	x, y = readFind(t, m, "shelves", 0)
	click(m, x, y, tea.MouseLeft)
	if r.doc != nil {
		t.Fatal("‹ Shelves did not close the PDF")
	}
	x, y = readFind(t, m, "open", 0)
	click(m, x, y, tea.MouseLeft)
	if r.doc == nil {
		t.Fatal("Open did not open the PDF")
	}
}

// The panel beside the code: a click gives it the keys, a click in the code
// takes them back, ✕ Close closes it.
func TestReadPanelMouse(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // the views clicked here are not the owner's
	root := readTestHome(t)
	readSave(readScan(root, nil))
	m := newTest(t, "int main() { return 0; }\n")
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.altGr.down = true
	press(m, "r")
	m.altGr.down = false
	r := m.read
	press(m, "esc")
	if r.focus {
		t.Fatal("Esc kept the keys in the panel")
	}
	x, y := readFind(t, m, "pdf", 0)
	click(m, x+2, y, tea.MouseLeft)
	if !r.focus || r.sel != 0 {
		t.Fatalf("click in the panel: focus %v sel %d", r.focus, r.sel)
	}
	click(m, 10, 3, tea.MouseLeft) // in the code
	if r.focus || !r.panel {
		t.Fatalf("click in the code: focus %v panel %v", r.focus, r.panel)
	}
	x, y = readFind(t, m, "close", 0)
	click(m, x+1, y, tea.MouseLeft)
	if r.panel {
		t.Fatal("✕ Close did not close the panel")
	}
}

// Up and Down in the modes box go round, and fall to the last tile of a short row.
func TestModesUpDown(t *testing.T) {
	m := newTest(t, "x")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	press(m, "alt+m")
	cols := m.modeColsShown()
	if cols != 3 {
		t.Fatalf("cols %d", cols)
	}
	press(m, "up") // from Text, round to the bottom row
	if m.modeSel != 9 {
		t.Fatalf("Up from 1 went to %d, want 10", m.modeSel+1)
	}
	press(m, "down") // round to the top
	if m.modeSel != 0 {
		t.Fatalf("Down from 10 went to %d, want 1", m.modeSel+1)
	}
	m.modeSel = 8
	press(m, "down") // into the short last row: its last tile
	if m.modeSel != len(modes)-1 {
		t.Fatalf("Down from 9 went to %d, want %d", m.modeSel+1, len(modes))
	}
	// a small window: one line per mode, so Up and Down go one at a time
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	if c := m.modeColsShown(); c != 1 {
		t.Fatalf("small window cols %d", c)
	}
	m.modeSel = 4
	press(m, "down")
	if m.modeSel != 5 {
		t.Fatalf("small window: Down from 5 went to %d", m.modeSel+1)
	}
	press(m, "up")
	press(m, "up")
	if m.modeSel != 3 {
		t.Fatalf("small window: Up went to %d", m.modeSel+1)
	}
}
