package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func altGrS(m *Model)      { m.Update(tea.KeyPressMsg(tea.Key{Code: 'ß', Text: "ß"})) }
func altGrP(m *Model)      { m.Update(tea.KeyPressMsg(tea.Key{Code: 'þ', Text: "þ"})) }
func altGrShiftP(m *Model) { m.Update(tea.KeyPressMsg(tea.Key{Code: 'Þ', Text: "Þ"})) }

// start is sy starting: a model and its session, as main does it.
func start(t *testing.T, path string, fresh bool) *Model {
	t.Helper()
	releaseSession() // the sy before has closed
	m, err := NewModel(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.startSession(path, 0, fresh)
	return m
}

// A session stays open when sy closes, and comes back whatever sy is started with.
func TestSessionStaysOpen(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	m := start(t, "", false)
	first := runDir
	typeStr(m, "an idea")
	runSave(m)
	press(m, "alt+q")
	m.saveLastOpen()

	// plain sy: the same session, the text back
	m = start(t, "", false)
	if runDir != first || string(m.buf.Lines[0]) != "an idea" {
		t.Fatalf("plain sy: session %s (want %s), text %q", runDir, first, string(m.buf.Lines[0]))
	}
	// sy FILE: the same session, the file added to it
	file := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(file, []byte("hello\n"), 0o644)
	m.saveLastOpen()
	m = start(t, file, false)
	if runDir != first || len(m.tabs) != 2 || m.buf.Path != file {
		t.Fatalf("sy FILE: session %s, %d tabs, on %s", runDir, len(m.tabs), m.buf.Path)
	}
	// sy --new: a new session; the first stays open
	m.saveLastOpen()
	m = start(t, "", true)
	if runDir == first || !sessionIsOpen(first) || len(m.tabs) != 1 || !m.blankDraft() {
		t.Fatalf("sy --new: session %s, first open %v, tabs %q", runDir, sessionIsOpen(first), tabPaths(m))
	}
}

// AltGr+S shows the session; N makes a new one; the list goes back; Q closes.
func TestSessionKeys(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(file, []byte("aaa\n"), 0o644)
	m := start(t, file, false)
	first := runDir

	altGrS(m)
	screen := ansi.Strip(m.View().Content)
	if !m.sessionOpen || !strings.Contains(screen, "Session: session from") || !strings.Contains(screen, "Files open  1") ||
		!strings.Contains(screen, "N new session") {
		t.Fatalf("AltGr+S should show the session:\n%s", screen)
	}
	press(m, "n")
	if m.sessionOpen || runDir == first || !sessionIsOpen(first) || !m.blankDraft() {
		t.Fatalf("N: session %s, box %v, first open %v", runDir, m.sessionOpen, sessionIsOpen(first))
	}
	second := runDir
	typeStr(m, "second")
	runSave(m)

	// the box lists the first; Down, Enter goes to it, with its file
	altGrS(m)
	press(m, "down")
	press(m, "enter")
	if runDir != first || m.buf.Path != file || !sessionIsOpen(second) {
		t.Fatalf("going back: session %s, on %s", runDir, m.buf.Path)
	}
	// Q closes it (its folder has nothing of its own: it goes); the other comes up
	altGrS(m)
	press(m, "q")
	if runDir != second || sessionIsOpen(first) || fileExists(first) || string(m.buf.Lines[0]) != "second" {
		t.Fatalf("Q: session %s, first open %v, text %q, msg %q", runDir, sessionIsOpen(first), string(m.buf.Lines[0]), m.msg)
	}
	if !fileExists(file) {
		t.Fatal("closing a session must never touch its files")
	}
	// AltGr+S again closes the box; Esc does too
	altGrS(m)
	altGrS(m)
	if m.sessionOpen {
		t.Fatal("AltGr+S twice should close the box")
	}
}

// Two sy windows never share a session.
func TestSessionInUse(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m := start(t, "", false)
	first := runDir
	m.saveLastOpen()
	os.WriteFile(filepath.Join(first, sessionLockName), []byte("1\n"), 0o600) // held by a running process
	start(t, "", false)
	if runDir == first {
		t.Fatal("a session another sy holds should not be opened again")
	}
	os.Remove(filepath.Join(first, sessionLockName))
}

// sy FOLDER goes on with the folder's session, or makes one for it.
func TestSessionForFolder(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := projectDir(t)
	m := start(t, dir, false)
	first := runDir
	if m.project == nil || m.project.dir != dir || !m.showTree {
		t.Fatal("sy FOLDER should give the new session that folder")
	}
	m.openPath(filepath.Join(dir, "loose.txt"))
	m.saveLastOpen()
	start(t, "", true) // another session in between
	m = start(t, dir, false)
	if runDir != first || m.findTab(filepath.Join(dir, "loose.txt")) < 0 {
		t.Fatalf("sy FOLDER again: session %s (want %s), tabs %q", runDir, first, tabPaths(m))
	}
}

// Panels: new, go, resize, grab, close, and kept with the session.
func TestPanels(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	os.WriteFile(a, []byte("alpha\n"), 0o644)
	os.WriteFile(b, []byte("bravo\n"), 0o644)
	m := start(t, a, false)

	altGrP(m)
	press(m, "n")
	if m.paneCount() != 2 || !m.panes.root.side || m.blankDraft() == false {
		t.Fatalf("AltGr+P, N: %d panels, side %v", m.paneCount(), m.panes != nil && m.panes.root.side)
	}
	m.openPath(b) // the new panel's blank tab gives way to b
	view := m.View().Content
	screen := ansi.Strip(view)
	if !strings.Contains(screen, "a.txt") || !strings.Contains(screen, "● b.txt") || !strings.Contains(screen, "alpha") || !strings.Contains(screen, "bravo") {
		t.Fatalf("both panels should show:\n%s", screen)
	}
	for i, row := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(row); w != 100 {
			t.Fatalf("row %d is %d wide, want 100: %q", i, w, ansi.Strip(row))
		}
	}
	// AltGr+P, Left: the left panel has the keys; more arrows keep going
	altGrP(m)
	press(m, "left")
	if m.buf.Path != a || m.panes.mode != "move" {
		t.Fatalf("AltGr+P, Left: on %s, mode %q", m.buf.Path, m.panes.mode)
	}
	press(m, "right")
	if m.buf.Path != b {
		t.Fatalf("Right in move mode: on %s", m.buf.Path)
	}
	// left alone for a while, moving ends and arrows move the cursor again
	m.panes.at = time.Now().Add(-3 * time.Second)
	m.Update(paneTick{})
	if m.panes.mode != "" {
		t.Fatal("moving should end when the arrows are left alone")
	}
	press(m, "left")
	if m.buf.Path != b {
		t.Fatal("after moving ended, Left should move the cursor, not the panel")
	}
	// P ends moving at once
	altGrP(m)
	press(m, "left")
	press(m, "p")
	if m.panes.mode != "" || m.buf.Path != a || string(m.buf.Lines[0]) != "alpha" {
		t.Fatalf("P should end moving (mode %q) and not be typed (%q)", m.panes.mode, string(m.buf.Lines[0]))
	}
	// AltGr+P, R, Right: the edge moves right
	altGrP(m)
	press(m, "r")
	press(m, "right")
	press(m, "right")
	press(m, "p")
	if r := m.panes.root.ratio; r < 0.59 || r > 0.61 {
		t.Fatalf("resize: ratio %.2f, want 0.60", r)
	}
	// AltGr+Shift+P, Right: the panel (a) moves right, swapping with b; P leaves it
	altGrShiftP(m)
	press(m, "right")
	press(m, "p")
	if m.panes.root.b.tab.buf.Path != a || m.panes.root.a.tab.buf.Path != b || m.panes.focus != m.panes.root.b || m.buf.Path != a {
		t.Fatalf("grab: left %s right %s", m.panes.root.a.tab.buf.Path, m.panes.root.b.tab.buf.Path)
	}
	// kept with the session
	m.saveLastOpen()
	state, _ := os.ReadFile(sessionStatePath(runDir))
	if !strings.Contains(string(state), "panes v60(t1,t0) 1\n") {
		t.Fatalf("the panels should be kept:\n%s", state)
	}
	m = start(t, "", false)
	if m.paneCount() != 2 || m.buf.Path != a || m.panes.root.a.tab.buf.Path != b {
		t.Fatalf("panels after a restart: %d, on %s", m.paneCount(), m.buf.Path)
	}
	// AltGr+P, Q closes this panel; its file stays open as a tab
	altGrP(m)
	press(m, "q")
	if m.paneCount() != 1 || m.panesOn() || m.findTab(a) < 0 || m.findTab(b) < 0 {
		t.Fatalf("AltGr+P, Q: %d panels, tabs %q", m.paneCount(), tabPaths(m))
	}
}

// A new panel nothing was written in goes with its panel.
func TestPanelBlankTabGoes(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m := start(t, "", true)
	typeStr(m, "keep")
	altGrP(m)
	press(m, "n")
	if len(m.tabs) != 2 {
		t.Fatalf("a new panel brings a new tab: %d", len(m.tabs))
	}
	altGrP(m)
	press(m, "q")
	if len(m.tabs) != 1 || string(m.buf.Lines[0]) != "keep" {
		t.Fatalf("closing the blank panel: %d tabs, text %q", len(m.tabs), string(m.buf.Lines[0]))
	}
	// on a narrow, tall window the new panel goes below
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	altGrP(m)
	press(m, "n")
	if m.panes.root.side {
		t.Fatal("on a tall window the new panel should go below")
	}
	altGrP(m)
	press(m, "up")
	if m.buf.Path == "" && string(m.buf.Lines[0]) != "keep" {
		t.Fatal("Up should go to the panel above")
	}
}

// kitty, asked for every key, sends AltGr itself and then a plain letter.
func TestAltGrHeldKeys(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m := start(t, "", true)
	hold := func(code rune, mod tea.KeyMod) {
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyIsoLevel3Shift}))
		m.Update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
		m.Update(tea.KeyReleaseMsg(tea.Key{Code: tea.KeyIsoLevel3Shift}))
	}
	hold('s', 0)
	if !m.sessionOpen {
		t.Fatal("AltGr held + s should open the session box")
	}
	press(m, "esc")
	hold('p', 0)
	press(m, "n")
	if m.paneCount() != 2 {
		t.Fatalf("AltGr held + p, then n: %d panels", m.paneCount())
	}
	hold('p', tea.ModShift)
	if m.panes.mode != "grab" {
		t.Fatalf("AltGr + Shift + p should grab: mode %q", m.panes.mode)
	}
	press(m, "left")
	hold('p', 0) // AltGr+P also leaves it
	if m.panes.mode != "" || m.panes.focus != m.panes.root.a {
		t.Fatalf("grab then AltGr+P: mode %q", m.panes.mode)
	}
}
