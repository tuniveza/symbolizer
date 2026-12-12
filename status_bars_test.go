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
	for _, w := range []int{160, 200} {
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
		if d := 2*before + len([]rune(name)) + 2 - w; d < -1 || d > 1 { // +2: the bar's two ends
			t.Fatalf("width %d: name bar not centred (starts at %d): %q", w, before-1, plain)
		}
		// four bars: four left ends
		if n := strings.Count(plain, ""); nerdIcons && n < 4 {
			t.Fatalf("width %d: %d bar ends, want 4 bars: %q", w, n, plain)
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
