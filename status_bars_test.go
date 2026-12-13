package main

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The status line is four bars: file, name (exact centre), mode, place.
func TestFourBars(t *testing.T) {
	old := buildName
	defer func() { buildName = old }()
	buildName = "Amber Fox"
	m := newTest(t, "hello")
	for _, w := range []int{83, 100, 160, 200} { // the name always in the exact centre
		m.width = w
		bar := m.statusBar()
		if got := lipgloss.Width(bar); got != w {
			t.Fatalf("width %d: the line is %d wide", w, got)
		}
		plain := ansi.Strip(bar)
		name := " ◈ Amber Fox ◈ "
		i := strings.Index(plain, name)
		if i < 0 {
			t.Fatalf("width %d: no name in %q", w, plain)
		}
		before := len([]rune(plain[:i]))
		if d := 2*(before-1) + len([]rune(name)) + 2 - w; d < -1 || d > 1 { // the bar starts one cell before the name (its end); +2: its two ends
			t.Fatalf("width %d: name bar not centred (starts at %d): %q", w, before-1, plain)
		}
		if !strings.Contains(plain, "Ln 1, Col 1") {
			t.Fatalf("width %d: the cursor's place is missing: %q", w, plain)
		}
	}
	buildColourCheck := buildColour()
	if buildColourCheck != buildColourHex["Amber"] {
		t.Fatalf("Amber Fox's colour: %s", buildColourCheck)
	}
}

// Every colour word has a colour.
func TestBuildColoursAll(t *testing.T) {
	for _, c := range buildColours {
		if _, ok := buildColourHex[c]; !ok {
			t.Errorf("no colour for %s", c)
		}
	}
}
