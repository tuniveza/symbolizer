package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A session's folder (what was a project before 10 Dec 2026: projects are
// sessions now, workspace.go). A folder opened from the file manager joins
// the session, its files as tabs:
//
//	Right, Right       on a folder: open it in this session (Shift+Right, Shift+Right:
//	                   only text with something in it; Shift+Enter: text files).
//	                   If this session has another folder already, the folder
//	                   gets a new session of its own; the old one stays open.
//	Left straight after  undo it: its tabs close (or its new session goes) and
//	                   the file manager is back where it was
//
// The folder stays with the session until the session is closed (AltGr+S,
// then Q). While it is open, the file manager's top row is its folder.

// undoWindow is how soon after opening a folder Left undoes it.
const undoWindow = 2 * time.Second

type sessFolder struct {
	dir  string
	kept map[string]bool // files open before the folder: closing it leaves them
	back *fileTree       // the file manager as it was before, to go back to
}

// sessFolderUndo is everything as it was just before a folder opened.
type sessFolderUndo struct {
	at       time.Time
	tabs     []tab
	cur      int
	tree     *fileTree
	showTree bool
	session  string // the folder made a new session: the one to go back to
}

// inFolder says whether path is dir or inside it.
func inFolder(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// openSessFolder opens dir in this session: its files (the ones pick
// chooses) as tabs, and the file manager on that folder. When the session
// has another folder already, dir gets a new session. It says whether it
// opened.
func (m *Model) openSessFolder(dir string, pick filePick) bool {
	prevSession := ""
	if p := m.folder; p != nil {
		if p.dir == dir {
			m.say(filepath.Base(dir) + " is this session's folder already.")
			return false
		}
		prevSession = runDir
		root := m.tree
		m.newSession() // the folder gets a session of its own; this one stays open
		m.tree = root
	}
	m.storeTab()
	u := &sessFolderUndo{cur: m.cur, tree: m.tree, showTree: m.showTree, session: prevSession}
	kept := map[string]bool{}
	for i, t := range m.tabs {
		u.tabs = append(u.tabs, *t)
		kept[m.tabBuf(i).Path] = true
	}
	if !m.openFolder(dir, pick) {
		if prevSession != "" { // nothing opened: no new session after all
			msg := m.msg
			m.dropSessionBackTo(prevSession, u.tree)
			m.say(msg)
		}
		return false
	}
	m.folder = &sessFolder{dir: dir, kept: kept, back: m.tree}
	if m.tree == nil || m.tree.root != dir {
		m.setRoot(dir)
	} else {
		m.folder.back = nil // it was the file manager's folder already
	}
	u.at = time.Now()
	m.folderUndo = u
	if prevSession != "" {
		m.say("New session for " + filepath.Base(dir) + ": " + m.msg + " " + sessionName(prevSession) +
			" stays open (AltGr+S). Left now undoes it.")
	} else {
		m.say(filepath.Base(dir) + " is this session's folder: " + m.msg + " Left now undoes it.")
	}
	m.saveLastOpen()
	return true
}

// undoFolderKey is the first key after a folder opened: a quick Left
// undoes it. Any other key keeps it. It says whether it undid.
func (m *Model) undoFolderKey(name string) bool {
	u := m.folderUndo
	if u == nil {
		return false
	}
	m.folderUndo = nil
	if name != "left" || time.Since(u.at) > undoWindow || m.prompt != pNone || m.help || m.tabMode || m.showTree {
		return false
	}
	dir := m.folder.dir
	if u.session != "" && sessionInUse(u.session) {
		return false // its old session went to another sy window meanwhile
	}
	if u.session != "" {
		m.dropSessionBackTo(u.session, u.tree)
		m.say("Undone: " + filepath.Base(dir) + " closed. Back in " + sessionName(u.session) + ".")
		return true
	}
	m.tabs = nil
	for i := range u.tabs {
		t := u.tabs[i]
		m.tabs = append(m.tabs, &t)
	}
	m.showTab(u.cur)
	m.resetHighlighter()
	m.tabs[m.cur].hl = m.hl
	m.tree, m.folder = u.tree, nil
	m.showTree, m.treeFocus = true, true
	m.treeArm = ""
	m.saveLastOpen()
	m.say("Undone: " + filepath.Base(dir) + " closed. Back where you were.")
	return true
}

// dropSessionBackTo throws away the session just made for a folder and goes
// back to session prev, with the file manager as it was.
func (m *Model) dropSessionBackTo(prev string, tree *fileTree) {
	m.storeTab()
	for _, t := range m.tabs {
		dropEmptySession(t.buf)
	}
	gone := runDir
	releaseSession()
	os.Remove(sessionStatePath(gone))
	tidySession(gone)
	m.enterSession(prev)
	m.tree = tree
	m.showTree, m.treeFocus, m.treeArm = true, true, ""
}

// newSessFolder is a session folder with nothing to go back to (opened again).
func newSessFolder(dir string) *sessFolder {
	return &sessFolder{dir: dir, kept: map[string]bool{}}
}
