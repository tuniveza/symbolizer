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

func folderDir(t *testing.T) string {
	dir := t.TempDir()
	for _, rel := range []string{"one/a.go", "one/b.txt", "two/c.go", "two/d.md", "loose.txt"} {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x\n"), 0o644)
	}
	return dir
}

func tabPaths(m *Model) string {
	var names []string
	for i := range m.tabs {
		names = append(names, filepath.Base(m.tabBuf(i).Path))
	}
	return strings.Join(names, " ")
}

func TestSessFolderRightTwiceLeftUndo(t *testing.T) {
	dir := folderDir(t)
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	m, _ := NewModel(dir, 0)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.openPath(filepath.Join(dir, "loose.txt")) // open before: not part of the folder
	press(m, "alt+o")
	m.tree.reveal(filepath.Join(dir, "one"))
	sel := m.tree.sel

	// Right once: the folder opens in the file manager, but no tabs.
	press(m, "right")
	if row := m.tree.rows[m.tree.sel]; !row.open || row.name != "one" || len(m.tree.rows) != 6 {
		t.Fatalf("Right once should open the folder in the file manager (on %s, open %v, %d rows)", row.name, row.open, len(m.tree.rows))
	}
	if len(m.tabs) != 1 || !m.showTree || !strings.Contains(m.msg, "Right again opens one") {
		t.Fatalf("Right once: %d tabs, tree %v, message %q", len(m.tabs), m.showTree, m.msg)
	}
	// Right twice: the folder opens in the session.
	press(m, "right")
	if got := tabPaths(m); got != "loose.txt a.go b.txt" || m.showTree || m.folder == nil || m.tree.root != filepath.Join(dir, "one") {
		t.Fatalf("Right twice: tabs %q, tree %v, root %s", got, m.showTree, m.tree.root)
	}
	// Left straight after: all gone, back in the file manager where it was.
	press(m, "left")
	if got := tabPaths(m); got != "loose.txt" || !m.showTree || !m.treeFocus || m.folder != nil ||
		m.tree.root != dir || m.tree.sel != sel || m.buf.Cursor.Col != 0 {
		t.Fatalf("quick Left: tabs %q, tree %v, root %s, sel %d (want %d)", got, m.showTree, m.tree.root, m.tree.sel, sel)
	}

	// A Left that is not quick moves the cursor and keeps the folder.
	press(m, "right")
	press(m, "right")
	m.folderUndo.at = m.folderUndo.at.Add(-3 * time.Second)
	press(m, "left")
	if m.folder == nil || len(m.tabs) != 3 {
		t.Fatal("a slow Left should keep the folder")
	}
	// Any other key first also keeps it.
	if m.folderUndo != nil {
		t.Fatal("the undo should be gone after one key")
	}

	// Left on the session folder's top row says how the session closes; nothing closes.
	press(m, "alt+o")
	press(m, "home")
	press(m, "left")
	if m.folder == nil || !strings.Contains(m.msg, "AltGr+S, then Q closes the session") {
		t.Fatalf("Left on the session folder: message %q", m.msg)
	}
	if screen := ansi.Strip(m.View().Content); !strings.Contains(screen, "session folder one") {
		t.Fatalf("the top row should say it is the session folder:\n%s", screen)
	}
	press(m, "esc")

	// Another folder, with this session's folder open: it gets a new session.
	first := runDir
	press(m, "alt+o")
	m.setRoot(dir)
	m.tree.reveal(filepath.Join(dir, "two"))
	press(m, "right")
	if row := m.tree.rows[m.tree.sel]; !row.open || !strings.Contains(m.msg, "in a new session") {
		t.Fatalf("Right once with a folder open: folder open %v, message %q", row.open, m.msg)
	}
	press(m, "right")
	if got := tabPaths(m); got != "c.go d.md" || runDir == first || m.folder == nil || m.folder.dir != filepath.Join(dir, "two") {
		t.Fatalf("a second folder: tabs %q, session %s, message %q", got, runDir, m.msg)
	}
	if !sessionIsOpen(first) {
		t.Fatal("the first session should stay open")
	}
	// Left straight after: the new session goes, and the first comes back.
	press(m, "left")
	if got := tabPaths(m); got != "loose.txt a.go b.txt" || runDir != first || m.folder == nil || m.folder.dir != filepath.Join(dir, "one") {
		t.Fatalf("undoing the second folder: tabs %q, message %q", got, m.msg)
	}

	// The session is remembered for next time, folder and all.
	m.saveLastOpen()
	data, _ := os.ReadFile(lastOpenPath())
	if !strings.Contains(string(data), "opened "+filepath.Join(dir, "one")+"\n") {
		t.Fatalf("the session does not keep its folder:\n%s", data)
	}
	releaseSession()
	m2, _ := NewModel("", 0)
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m2.startSession("", 0, false)
	if runDir != first || m2.folder == nil || m2.folder.dir != filepath.Join(dir, "one") || tabPaths(m2) != "loose.txt a.go b.txt" {
		t.Fatalf("the session did not come back: %s, tabs %q", runDir, tabPaths(m2))
	}
}

// Tapping AltGr twice opens the file manager on the session's folder, even
// after the file manager went somewhere else.
func TestAltGrDoubleOpensSessionFolder(t *testing.T) {
	dir := folderDir(t)
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	m, _ := NewModel(dir, 0)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m, "alt+o")
	m.tree.reveal(filepath.Join(dir, "one"))
	press(m, "right")
	press(m, "right") // "one" is now this session's folder
	if m.folder == nil || m.folder.dir != filepath.Join(dir, "one") {
		t.Fatalf("no session folder")
	}
	m.setRoot(dir) // the file manager wandered off
	tap := func() {
		k := tea.Key{Code: tea.KeyIsoLevel3Shift}
		m.Update(tea.KeyPressMsg(k))
		m.Update(tea.KeyReleaseMsg(k))
	}
	tap()
	tap()
	if !m.showTree || m.tree.root != filepath.Join(dir, "one") {
		t.Fatalf("AltGr twice: tree %v, root %s (want %s)", m.showTree, m.tree.root, filepath.Join(dir, "one"))
	}
	tap()
	tap()
	if m.showTree {
		t.Fatalf("AltGr twice again should close the file manager")
	}
}
