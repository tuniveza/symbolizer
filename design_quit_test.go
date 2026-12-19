package main

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func drawnDrawer(d *designState, o *dOct) string {
	return ansi.Strip(lipgloss.NewCompositor(d.drawerLayers(o)...).Render())
}

// The drawer Tab reaches has lit, heavy edges; the others keep thin ones.
func TestDrawerTabLit(t *testing.T) {
	m, c := sectionsScene(t)
	d := m.ds()
	o := c[kDrawer]
	o.H = 30 // tall enough for both drawers and their trays
	if strings.Contains(drawnDrawer(d, o), "┃") {
		t.Fatalf("no drawer should be lit before Tab")
	}
	d.sel = o.ID
	press(m, "tab") // its name
	if strings.Contains(drawnDrawer(d, o), "┃") {
		t.Fatalf("on the name no drawer is lit")
	}
	press(m, "tab") // drawer 1
	got := drawnDrawer(d, o)
	if !strings.Contains(got, "┃") || !strings.ContainsAny(got, "┣┏") {
		t.Fatalf("drawer 1 should have lit edges:\n%s", got)
	}
	press(m, "tab") // Saw, in drawer 1: still lit
	press(m, "tab") // drawer 2
	if !strings.Contains(drawnDrawer(d, o), "┃") {
		t.Fatalf("drawer 2 should be lit")
	}
}

// Q closes the chosen container, step by step, and never leaves Design mode.
func TestDesignQClosesContainer(t *testing.T) {
	m, c := sectionsScene(t)
	d := m.ds()
	o := c[kDrawer]
	d.sel = o.ID
	press(m, "tab")
	press(m, "tab") // drawer 1 pulled out by Tab
	press(m, "esc") // stop writing
	press(m, "q")
	if m.mode != designMode {
		t.Fatalf("Q must not leave Design mode")
	}
	if d.sect.on || d.sel != -1 || o.DrawerOpen || slotOpen(o, 0) {
		t.Fatalf("Q should end the stepping, push the drawers in and let go (sect %v sel %d open %v)", d.sect.on, d.sel, o.DrawerOpen)
	}
	cab := c[kCabinet]
	cab.DrawerOpen = true
	d.sel = cab.ID
	press(m, "q")
	if cab.DrawerOpen || d.sel != -1 || m.mode != designMode {
		t.Fatalf("Q should shut the cabinet's doors and stay in Design mode")
	}
	press(m, "q") // nothing chosen: still Design mode
	if m.mode != designMode {
		t.Fatalf("Q with nothing chosen must stay in Design mode")
	}
	// while writing, Q is a letter
	d.sel = o.ID
	press(m, "e")
	typeStr(m, "q")
	if d.editing == partNone {
		t.Fatalf("typing q while writing should write it")
	}
}

// Alt, Alt, B goes back to Design mode from another mode, to the structure
// chosen there last; in Design it is not taken.
func TestAltAltBBackToDesign(t *testing.T) {
	m, c := sectionsScene(t)
	d := m.ds()
	o := c[kDrawer]
	d.sel = o.ID
	m.designBackSel = o.ID
	m.setMode(0) // as when a note opens in Text mode
	d.sel = -1
	m.altAltAt = time.Now()
	press(m, "b")
	if !m.inDesign() {
		t.Fatalf("Alt, Alt, B should go back to Design mode, mode %d", m.mode)
	}
	if m.ds().sel != o.ID {
		t.Fatalf("the drawer unit should be chosen again, sel %d", m.ds().sel)
	}
	if m.inBrick() {
		t.Fatalf("Alt, Alt, B no longer opens brick mode")
	}
	m.altAltAt = time.Now()
	press(m, "b") // in Design: B as always, no mode change
	if !m.inDesign() {
		t.Fatalf("in Design, Alt, Alt, B must stay in Design")
	}
}

