package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if !m.sessionOpen || !strings.Contains(screen, "Session mode · session from") || !strings.Contains(screen, "Files open  1") ||
		!strings.Contains(screen, "Esc / S leave") {
		t.Fatalf("AltGr+S should show the session:\n%s", screen)
	}
	press(m, "n")
	if !m.sessionOpen || runDir == first || !sessionIsOpen(first) || !m.blankDraft() {
		t.Fatalf("N: session %s, box %v, first open %v", runDir, m.sessionOpen, sessionIsOpen(first))
	}
	second := runDir
	press(m, "esc")
	typeStr(m, "second")
	runSave(m)

	// the box lists the first; Down, Enter goes to it, with its file
	altGrS(m)
	press(m, "down")
	press(m, "enter")
	if runDir != first || m.buf.Path != file || !sessionIsOpen(second) || !m.sessionOpen {
		t.Fatalf("going back: session %s, on %s, box %v", runDir, m.buf.Path, m.sessionOpen)
	}
	// Q closes it (its folder has nothing of its own: it goes); the other comes up
	press(m, "q")
	if runDir != second || sessionIsOpen(first) || fileExists(first) || string(m.buf.Lines[0]) != "second" {
		t.Fatalf("Q: session %s, first open %v, text %q, msg %q", runDir, sessionIsOpen(first), string(m.buf.Lines[0]), m.msg)
	}
	if !fileExists(file) {
		t.Fatal("closing a session must never touch its files")
	}
	// AltGr+S again closes the box; S and Esc do too
	if !m.sessionOpen {
		t.Fatal("session mode should stay on after Q")
	}
	altGrS(m)
	if m.sessionOpen {
		t.Fatal("AltGr+S again should close the box")
	}
	altGrS(m)
	press(m, "s")
	if m.sessionOpen || string(m.buf.Lines[0]) != "second" {
		t.Fatal("S should close the box and not be typed")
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
	dir := folderDir(t)
	m := start(t, dir, false)
	first := runDir
	if m.folder == nil || m.folder.dir != dir || !m.showTree {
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
	press(m, "esc")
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
	// AltGr+P turns panel mode on; it stays on through many keys
	altGrP(m)
	press(m, "left")
	if m.buf.Path != a || m.panes.mode != "panel" {
		t.Fatalf("panel mode, Left: on %s, mode %q", m.buf.Path, m.panes.mode)
	}
	press(m, "right")
	press(m, "x") // not typed in panel mode
	if m.buf.Path != b || m.panes.mode != "panel" || string(m.buf.Lines[0]) != "bravo" {
		t.Fatalf("Right, x in panel mode: on %s, mode %q, text %q", m.buf.Path, m.panes.mode, string(m.buf.Lines[0]))
	}
	press(m, "left")
	// R, Right, Right, R: the edge moves right, and panel mode is still on
	press(m, "r")
	press(m, "right")
	press(m, "right")
	press(m, "r")
	if r := m.panes.root.ratio; r < 0.59 || r > 0.61 || m.panes.mode != "panel" {
		t.Fatalf("resize: ratio %.2f (want 0.60), mode %q", r, m.panes.mode)
	}
	// Shift+Right: the panel (a) moves right, swapping with b
	press(m, "shift+right")
	if m.panes.root.b.tab.buf.Path != a || m.panes.root.a.tab.buf.Path != b || m.panes.focus != m.panes.root.b || m.buf.Path != a {
		t.Fatalf("Shift+Right: left %s right %s", m.panes.root.a.tab.buf.Path, m.panes.root.b.tab.buf.Path)
	}
	press(m, "shift+left")
	press(m, "g") // G grabs, arrows move it, G leaves it
	press(m, "right")
	press(m, "g")
	if m.panes.root.b.tab.buf.Path != a || m.panes.mode != "panel" {
		t.Fatalf("G, Right, G: right %s, mode %q", m.panes.root.b.tab.buf.Path, m.panes.mode)
	}
	// Esc leaves panel mode: arrows move the cursor again
	press(m, "esc")
	if m.panes.mode != "" {
		t.Fatalf("Esc should leave panel mode: %q", m.panes.mode)
	}
	press(m, "left")
	if m.buf.Path != a {
		t.Fatal("after panel mode, Left should move the cursor, not the panel")
	}
	// AltGr+Shift+P from outside grabs; P leaves it and panel mode stays off
	altGrShiftP(m)
	press(m, "left")
	press(m, "right")
	press(m, "p")
	if m.panes.mode != "" || m.panes.root.b.tab.buf.Path != a || string(m.buf.Lines[0]) != "alpha" {
		t.Fatalf("grab from outside: mode %q, right %s", m.panes.mode, m.panes.root.b.tab.buf.Path)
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
	// AltGr+P, Q closes this panel; its file stays open as a tab; N, N make two more
	altGrP(m)
	press(m, "q")
	if m.paneCount() != 1 || m.panesOn() || m.findTab(a) < 0 || m.findTab(b) < 0 || m.panes.mode != "panel" {
		t.Fatalf("AltGr+P, Q: %d panels, tabs %q", m.paneCount(), tabPaths(m))
	}
	press(m, "n")
	press(m, "n")
	if m.paneCount() != 3 {
		t.Fatalf("N, N in panel mode: %d panels", m.paneCount())
	}
	altGrP(m) // AltGr+P again leaves panel mode
	if m.panes.mode != "" {
		t.Fatalf("AltGr+P again: mode %q", m.panes.mode)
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
	press(m, "q") // still in panel mode
	press(m, "esc")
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
	press(m, "up") // still in panel mode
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
	press(m, "esc")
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

// Panel mode: Alt+arrows go to a panel; Shift+arrows move this one, to any
// side of the window when no panel is there.
func TestPanelAltGoShiftMove(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m := start(t, "", true)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40}) // tall: new panels go below
	altGrP(m)
	press(m, "n")
	if m.paneCount() != 2 || m.panes.root.side || m.panes.focus != m.panes.root.b {
		t.Fatal("N on a tall window: the new panel should be below and have the keys")
	}
	moved := m.panes.focus.tab
	press(m, "alt+up")
	if m.panes.focus != m.panes.root.a || m.panes.mode != "panel" {
		t.Fatalf("Alt+Up should go to the top panel (mode %q)", m.panes.mode)
	}
	press(m, "alt+down")
	// Shift+Left: no panel to the left, so it goes to the window's left side
	press(m, "shift+left")
	r := m.panes.root
	if !r.side || r.a.tab != moved || m.panes.focus != r.a || m.paneCount() != 2 {
		t.Fatalf("Shift+Left: side %v, left is the moved one %v", r.side, r.a.tab == moved)
	}
	// Shift+Right: the panel to the right is there, so they swap
	press(m, "shift+right")
	r = m.panes.root
	if !r.side || r.b.tab != moved || m.panes.focus != r.b {
		t.Fatal("Shift+Right should swap it to the right")
	}
	press(m, "shift+right")
	if r.b.tab != moved || !strings.Contains(m.msg, "already") {
		t.Fatalf("Shift+Right at the right side: %q", m.msg)
	}
	// Shift+Up: on top of the other, across the window
	press(m, "shift+up")
	r = m.panes.root
	if r.side || r.a.tab != moved || m.panes.focus != r.a {
		t.Fatal("Shift+Up should put it on top")
	}
	// with three panels, Shift+Down puts it along the bottom
	press(m, "n")
	if m.paneCount() != 3 {
		t.Fatalf("N: %d panels", m.paneCount())
	}
	third := m.panes.focus.tab
	press(m, "shift+down")
	press(m, "shift+down")
	r = m.panes.root
	if r.side || r.b.tab != third || m.panes.focus.tab != third || m.paneCount() != 3 {
		t.Fatalf("Shift+Down twice: the third panel should be along the bottom (%d panels)", m.paneCount())
	}
	// G grab uses the same moves
	press(m, "g")
	press(m, "up")
	press(m, "g")
	if m.panes.mode != "panel" || m.paneCount() != 3 {
		t.Fatalf("G, Up, G: mode %q, %d panels", m.panes.mode, m.paneCount())
	}
}
