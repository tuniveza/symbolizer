package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The build name's own bar: the bottom row, the name in the exact centre,
// and not in the status bar as well.
func TestBuildBar(t *testing.T) {
	old := buildName
	defer func() { buildName = old }()
	buildName = "Amber Fox"
	m := newTest(t, "hello")
	for _, w := range []int{160, 161, 80} {
		m.update(tea.WindowSizeMsg{Width: w, Height: 40})
		if !m.buildBar || m.height != 39 {
			t.Fatalf("width %d: bar %v, height %d (want the bar, 39 rows above it)", w, m.buildBar, m.height)
		}
		rows := strings.Split(m.View().Content, "\n")
		if len(rows) != 40 {
			t.Fatalf("width %d: %d rows, want 40", w, len(rows))
		}
		last := ansi.Strip(rows[39])
		name := " ◈ Amber Fox ◈ "
		i := strings.Index(last, name)
		if i < 0 {
			t.Fatalf("width %d: no name in the bottom row %q", w, last)
		}
		before := len([]rune(last[:i]))
		after := len([]rune(last)) - before - len([]rune(name))
		if d := before - after; d < -1 || d > 1 { // an odd leftover cell goes to one side
			t.Fatalf("width %d: name not centred (%d cells before, %d after)", w, before, after)
		}
		if strings.Contains(ansi.Strip(m.statusBar()), "Amber") {
			t.Fatalf("width %d: the name is in the status bar as well", w)
		}
	}
	m.update(tea.WindowSizeMsg{Width: 160, Height: 8}) // too short: no bar
	if m.buildBar || m.height != 8 {
		t.Fatalf("a short window should have no bar (bar %v, height %d)", m.buildBar, m.height)
	}
}
