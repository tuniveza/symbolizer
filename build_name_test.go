package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Each build number gets a two-word name, always the same one.
func TestBuildName(t *testing.T) {
	a, b := nameFor("build 47939cb+ 12 Dec 16:10"), nameFor("build 47939cb+ 12 Dec 16:11")
	if len(strings.Fields(a)) != 2 || a != nameFor("build 47939cb+ 12 Dec 16:10") {
		t.Fatalf("name %q", a)
	}
	if a == b {
		t.Fatalf("two builds should get two names, both %q", a)
	}
	if nameFor("") != "" {
		t.Fatal("no build number: no name")
	}
}

// The name sits in the middle of the status bar, and goes when there is no room.
func TestBuildNameCentred(t *testing.T) {
	old := buildName
	defer func() { buildName = old }()
	buildName = "Amber Fox"
	m := newTest(t, "hello")
	m.buildBar = false // a short window: the name in the status bar (build_bar.go)
	m.width = 200
	bar := ansi.Strip(m.statusBar())
	i := strings.Index(bar, "◈\u00a0Amber Fox\u00a0◈")
	if i < 0 {
		t.Fatalf("no name in %q", bar)
	}
	mid := len([]rune(bar[:i])) + len([]rune("◈\u00a0Amber Fox\u00a0◈"))/2
	if mid < 200/2-2 || mid > 200/2+2 {
		t.Fatalf("name should be in the middle (column %d of 200): %q", mid, bar)
	}
	m.width = 120 // the middle is covered: the middle of the room between the sides
	if bar := ansi.Strip(m.statusBar()); strings.Contains(bar, "Amber") {
		l := strings.Index(bar, "Ctrl+S names it") + len("Ctrl+S names it")
		i := strings.Index(bar, "◈")
		if i < l {
			t.Fatalf("name over the left side: %q", bar)
		}
	}
	m.width = 160 // crowded, like sy above sy term: the saving words give way to the name
	bar = ansi.Strip(m.statusBar())
	if !strings.Contains(bar, "◈\u00a0Amber Fox\u00a0◈") || !strings.Contains(bar, "Ln 1, Col 1") {
		t.Fatalf("a crowded bar should still show the name and the cursor: %q", bar)
	}
	m.width = 40
	if strings.Contains(ansi.Strip(m.statusBar()), "Amber") {
		t.Fatal("a narrow bar has no room for the name")
	}
}

// The glow: dim at the start of each cycle, bright halfway.
func TestBuildGlow(t *testing.T) {
	start := time.UnixMilli(0)
	if a, b := buildGlowColour(start), buildGlowColour(start.Add(buildGlowPeriod/2)); a == b {
		t.Fatalf("the colour should change: %s and %s", a, b)
	}
	if a, b := buildGlowColour(start), buildGlowColour(start.Add(buildGlowPeriod)); a != b {
		t.Fatalf("one whole cycle comes back to the same colour: %s and %s", a, b)
	}
}
