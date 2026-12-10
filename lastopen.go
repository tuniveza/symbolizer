package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// What a session has open, so it opens again just as it was (workspace.go):
// the session's folder (with the file manager, if it was showing), every
// file tab at its place, the file that was on screen and the panels. It
// lives in the session's folder, as session.state:
//
//	root /home/me/web                     (where the file manager is; older files say "project")
//	opened /home/me/web/site              (the session's folder, session_folder.go)
//	tree                                  (the file manager was showing)
//	file 12 4 0 /home/me/web/index.html   (row, column, top row, path)
//	current /home/me/web/index.html
//	panes v50(t0,h40(t1,t2)) 1            (the panels, and which has the keys: panes.go)

func lastOpenPath() string {
	if runDir == "" {
		if _, err := makeSession(); err != nil {
			return filepath.Join(filepath.Dir(sessionDir()), "last-open")
		}
	}
	return sessionStatePath(runDir)
}

// lastOpenText is what is open now, as the file says it; files is the
// same without the places, to tell a new file from a cursor that moved.
func (m *Model) lastOpenText() (text, files string) {
	m.storeTab()
	var sb, fb strings.Builder
	if m.tree != nil {
		sb.WriteString("root " + m.tree.root + "\n")
		fb.WriteString(m.tree.root + "\n")
		if m.folder != nil {
			sb.WriteString("opened " + m.folder.dir + "\n")
			fb.WriteString("opened " + m.folder.dir + "\n")
		}
		if m.showTree {
			sb.WriteString("tree\n")
			fb.WriteString("tree\n")
		}
	}
	for _, t := range m.tabs {
		if b := t.buf; b.Path != "" && fileExists(b.Path) {
			fmt.Fprintf(&sb, "file %d %d %d %s\n", b.Cursor.Row, b.Cursor.Col, t.top, b.Path)
			fb.WriteString(b.Path + "\n")
		}
	}
	if m.buf.Path != "" {
		sb.WriteString("current " + m.buf.Path + "\n")
		fb.WriteString(m.buf.Path + "\n")
	}
	if p := m.panesText(); p != "" {
		sb.WriteString("panes " + p + "\n")
		fb.WriteString("panes " + p + "\n")
	}
	return sb.String(), fb.String()
}

// noteLastOpen keeps the file up to date while sy runs, so it is right
// even when the window is closed without Alt+Q. Opening, closing or
// switching files is written at once; a cursor that only moved, at most
// every two seconds.
func (m *Model) noteLastOpen() {
	if len(m.tabs) == 0 || runDir == "" {
		return
	}
	text, files := m.lastOpenText()
	if text == m.lastOpen.text || files == m.lastOpen.files && time.Since(m.lastOpen.at) < 2*time.Second {
		return
	}
	m.writeLastOpen(text, files)
}

// saveLastOpen writes down what is open now (sy calls it as it closes).
func (m *Model) saveLastOpen() {
	m.writeLastOpen(m.lastOpenText())
}

func (m *Model) writeLastOpen(text, files string) {
	os.MkdirAll(filepath.Dir(lastOpenPath()), 0o755)
	os.WriteFile(lastOpenPath(), []byte(text), 0o644)
	m.lastOpen.text, m.lastOpen.files, m.lastOpen.at = text, files, time.Now()
}

// reopenLast opens this session again as it was left. Files that are gone
// are left out. Its folder opens again even with no files. It says whether
// anything opened; if nothing did, the session starts empty.
func (m *Model) reopenLast() bool {
	data, err := os.ReadFile(lastOpenPath())
	if err != nil {
		return false
	}
	type entry struct {
		pos  Pos
		top  int
		path string
	}
	var files []entry
	root, opened, current, panes, tree := "", "", "", "", false
	for _, line := range strings.Split(string(data), "\n") {
		key, rest, _ := strings.Cut(line, " ")
		switch key {
		case "root", "project": // "project": written before sessions
			root = rest
		case "opened":
			opened = rest
		case "current":
			current = rest
		case "tree":
			tree = true
		case "panes":
			panes = rest
		case "file":
			f := strings.SplitN(rest, " ", 4)
			if len(f) < 4 || !fileExists(f[3]) {
				continue
			}
			row, _ := strconv.Atoi(f[0])
			col, _ := strconv.Atoi(f[1])
			top, _ := strconv.Atoi(f[2])
			files = append(files, entry{Pos{row, col}, top, f[3]})
		}
	}
	info, err := os.Stat(root)
	hasRoot := root != "" && err == nil && info.IsDir()
	if len(files) == 0 && !hasRoot {
		return false
	}
	if hasRoot {
		m.setRoot(root)
		if info, err := os.Stat(opened); opened != "" && err == nil && info.IsDir() {
			m.folder = newSessFolder(opened) // its tabs come back as files below
		}
	}
	if len(files) == 0 {
		// Only the folder was open: show it the way `sy FOLDER` does.
		m.showTree, m.treeFocus = true, true
		m.say("Session " + sessionName(runDir) + ", as you left it: folder " + filepath.Base(root) +
			". Choose a file on the left, or type to find one.")
		return true
	}
	first := m.buf // today's session, or a blank one: it goes unless it was open last time
	keepFirst := false
	for _, f := range files {
		m.openPath(f.path)
		m.buf.Cursor = m.buf.Clamp(f.pos)
		m.top, m.topSub = max(0, min(f.top, len(m.buf.Lines)-1)), 0
		m.storeTab()
		keepFirst = keepFirst || f.path == first.Path
	}
	if !keepFirst {
		for i := range m.tabs {
			if m.tabBuf(i) == first {
				m.storeTab()
				m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
				m.showTab(min(m.cur, len(m.tabs)-1))
				break
			}
		}
	}
	if i := m.findTab(current); i >= 0 {
		m.storeTab()
		m.showTab(i)
	}
	if hasRoot && tree {
		m.showTree = true
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}
	m.panesFromText(panes, paths)
	msg := fmt.Sprintf("Session %s, as you left it: %d files.", sessionName(runDir), len(m.tabs))
	if len(m.tabs) == 1 {
		msg = "Session " + sessionName(runDir) + ", as you left it: " + m.tabName(m.cur) + "."
	}
	m.say(msg + " AltGr+S shows the session.")
	return true
}
