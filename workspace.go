package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Sessions stay open (10 Dec 2026). A session is everything open together:
// its tabs and where you were in each, its folder (what used to be a
// project), the file manager and the panels. It stays open when sy closes,
// whatever sy is started with, until you close it yourself:
//
//	AltGr + S          the session: what is in it, and the other open ones
//	AltGr + S, then N  a new session (this one stays open)
//	AltGr + S, then Q  close this session
//
// Each session is a folder in ~/.local/share/symbolizer/sessions; its
// session.state says what is open (the format lastopen.go writes). A
// "closed" line marks one that was closed with AltGr+S, Q. Which session
// was used last is in ~/.local/share/symbolizer/current-session. A running
// sy holds its session with an in-use file (its process number), so two sy
// windows never share one: the second gets another open session, or a new one.

const (
	sessionStateName = "session.state"
	sessionLockName  = "in-use"
)

func sessionStatePath(dir string) string { return filepath.Join(dir, sessionStateName) }
func currentSessionFile() string         { return filepath.Join(filepath.Dir(sessionDir()), "current-session") }

// readSessionState is the session's state file as lines (nil when there is none).
func readSessionState(dir string) []string {
	data, err := os.ReadFile(sessionStatePath(dir))
	if err != nil {
		return nil
	}
	return strings.Split(string(data), "\n")
}

// sessionIsOpen: the folder has a state file and was not closed.
func sessionIsOpen(dir string) bool {
	lines := readSessionState(dir)
	if lines == nil {
		return false
	}
	for _, l := range lines {
		if l == "closed" {
			return false
		}
	}
	return true
}

// sessionFolderOf is the folder a session has open ("" if none).
func sessionFolderOf(dir string) string {
	for _, l := range readSessionState(dir) {
		if rest, ok := strings.CutPrefix(l, "opened "); ok {
			return rest
		}
	}
	return ""
}

// openSessionDirs is every open session, the most recently used first.
func openSessionDirs() []string {
	entries, _ := os.ReadDir(sessionDir())
	type item struct {
		dir string
		at  time.Time
	}
	var items []item
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "session-") {
			continue
		}
		d := filepath.Join(sessionDir(), e.Name())
		if !sessionIsOpen(d) {
			continue
		}
		info, err := os.Stat(sessionStatePath(d))
		if err != nil {
			continue
		}
		items = append(items, item{d, info.ModTime()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.dir
	}
	return out
}

// sessionHolder is the process number of the sy holding a session (0 = none).
func sessionHolder(dir string) int {
	data, err := os.ReadFile(filepath.Join(dir, sessionLockName))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	if pid <= 0 || pid == os.Getpid() {
		return 0
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return 0 // that sy is gone
	}
	return pid
}

// sessionInUse: another running sy has it.
func sessionInUse(dir string) bool { return sessionHolder(dir) != 0 }

// takeSession makes dir this sy's session.
func takeSession(dir string) {
	runDir = dir
	os.WriteFile(filepath.Join(dir, sessionLockName), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
	os.MkdirAll(filepath.Dir(currentSessionFile()), 0o755)
	os.WriteFile(currentSessionFile(), []byte(dir+"\n"), 0o644)
}

// releaseSession lets another sy use this session.
func releaseSession() {
	if runDir == "" {
		return
	}
	lock := filepath.Join(runDir, sessionLockName)
	if data, err := os.ReadFile(lock); err == nil && strings.TrimSpace(string(data)) == strconv.Itoa(os.Getpid()) {
		os.Remove(lock)
	}
}

// startSessionDir chooses the session sy starts in: with folder, an open
// session that has that folder; otherwise the one used last, or the most
// recent open one no other sy is using. "" means a new one is needed.
func startSessionDir(folder string) string {
	if d := os.Getenv("SY_RELOAD_SESSION"); d != "" { // sy started again as a new build: the same session (reload_self.go)
		os.Unsetenv("SY_RELOAD_SESSION")
		if sessionIsOpen(d) && !sessionInUse(d) {
			return d
		}
	}
	open := openSessionDirs()
	if folder != "" {
		for _, d := range open {
			if sessionFolderOf(d) == folder && !sessionInUse(d) {
				return d
			}
		}
		return ""
	}
	if data, err := os.ReadFile(currentSessionFile()); err == nil {
		d := strings.TrimSpace(string(data))
		if d != "" && sessionIsOpen(d) && !sessionInUse(d) {
			return d
		}
	}
	for _, d := range open {
		if !sessionInUse(d) {
			return d
		}
	}
	return ""
}

// makeSession makes a new, empty session folder with a state file, so it
// counts as open, and takes it.
func makeSession() (string, error) {
	runDir = ""
	d, err := ensureRunDir()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(sessionStatePath(d), nil, 0o644); err != nil {
		return "", err
	}
	takeSession(d)
	return d, nil
}

// migrateLastOpen gives a new session what was open the old way (one
// last-open file for all of sy, before 10 Dec 2026), once.
func migrateLastOpen(dir string) {
	old := filepath.Join(filepath.Dir(sessionDir()), "last-open")
	data, err := os.ReadFile(old)
	if err != nil {
		return
	}
	if os.WriteFile(sessionStatePath(dir), data, 0o644) == nil {
		os.Rename(old, old+".before-sessions")
	}
}

// sessionName is how a session is called on screen: its folder's name, or
// when it began.
func sessionName(dir string) string {
	if f := sessionFolderOf(dir); f != "" {
		return filepath.Base(f)
	}
	base := strings.TrimPrefix(filepath.Base(dir), "session-")
	if t, err := time.ParseInLocation("2006-01-02-150405", base[:min(len(base), 17)], time.Local); err == nil {
		return "session from " + when(t)
	}
	return "session " + base
}

// sessionFacts counts what a session has open, from its state file.
func sessionFacts(dir string) (files, panels int) {
	for _, l := range readSessionState(dir) {
		switch {
		case strings.HasPrefix(l, "file "):
			files++
		case strings.HasPrefix(l, "panes "):
			panels = strings.Count(l, "t")
		}
	}
	return files, panels
}

// startSession runs as sy starts: whatever sy was started with, it goes on
// in a session that stays open. path is what sy was given ("" for nothing):
// a folder goes on in the open session that has it, or a new session for
// it; a file opens in the session used last. fresh (sy --new) always
// starts a new session.
func (m *Model) startSession(path string, line int, fresh bool) {
	folder, file := "", (*Buffer)(nil)
	if path != "" {
		abs, _ := filepath.Abs(path)
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			folder = abs
		} else if m.buf.Path != "" {
			file = m.buf
		}
	}
	d := ""
	if !fresh {
		d = startSessionDir(folder)
	}
	if d == "" {
		first := len(openSessionDirs()) == 0
		var err error
		if d, err = makeSession(); err != nil {
			m.sayErr("Could not make a session folder: " + err.Error())
			return
		}
		if first && !fresh && folder == "" {
			migrateLastOpen(d) // what was open before sessions stayed open
		}
		if folder != "" {
			m.folder = newSessFolder(folder) // the folder is this new session's (session_folder.go)
			m.say("New session for " + filepath.Base(folder) + ". Choose a file on the left, or type to find one.")
		}
		if readSessionState(d) == nil || len(strings.TrimSpace(strings.Join(readSessionState(d), ""))) == 0 {
			m.saveLastOpen()
			return
		}
	} else {
		takeSession(d)
	}
	tree := m.tree
	if !m.reopenLast() && folder != "" {
		m.tree = tree
	}
	if folder != "" && m.folder == nil {
		m.folder = newSessFolder(folder)
	}
	if folder != "" {
		m.tree = tree
		m.showTree, m.treeFocus = true, true
	}
	if file != nil {
		if i := m.findTab(file.Path); i >= 0 {
			m.storeTab()
			m.showTab(i)
		} else {
			m.addTab(file)
		}
		if line > 0 {
			m.buf.Cursor = m.buf.Clamp(Pos{line - 1, 0})
			m.ensureVisible()
		}
		m.say("Opened " + m.tabName(m.cur) + " in " + sessionName(runDir) + ". " + m.sessionSummary())
	}
	m.saveLastOpen()
}

// ---- switching ------------------------------------------------------------------------

// leaveSession saves everything and writes the session down, so it opens
// again just as it is. The session stays open.
func (m *Model) leaveSession() {
	m.saveNow()
	m.storeTab()
	for _, t := range m.tabs {
		dropEmptySession(t.buf)
	}
	m.saveLastOpen()
	releaseSession()
}

// enterSession clears the screen and opens session dir as it was left.
func (m *Model) enterSession(dir string) {
	takeSession(dir)
	m.tabs, m.cur = nil, 0
	m.folder, m.folderUndo = nil, nil
	m.tree, m.showTree, m.treeFocus, m.treeArm = nil, false, false, ""
	m.panes = nil
	m.lastOpen.text, m.lastOpen.files = "", ""
	m.addTab(newDraft())
	m.reopenLast()
}

// switchSession goes to another open session; this one stays open.
func (m *Model) switchSession(dir string) {
	if dir == runDir {
		return
	}
	if sessionInUse(dir) {
		m.sayErr(sessionName(dir) + " is open in another sy window.")
		return
	}
	m.leaveSession()
	m.enterSession(dir)
	m.say("Session: " + sessionName(dir) + ". " + m.sessionSummary())
}

// newSession starts an empty session; this one stays open.
func (m *Model) newSession() {
	prev := runDir
	m.leaveSession()
	d, err := makeSession()
	if err != nil {
		m.sayErr("Could not make a new session: " + err.Error())
		if prev != "" {
			takeSession(prev)
		}
		return
	}
	m.enterSession(d)
	m.say("New session. " + sessionName(prev) + " stays open: AltGr+S lists it.")
}

// quitSession closes this session for good: its files are saved, its
// folder goes to the Trash if nothing in it is worth keeping, and sy goes
// on with the most recent other open session (or a new one).
func (m *Model) quitSession() {
	m.saveNow()
	m.storeTab()
	for _, t := range m.tabs {
		dropEmptySession(t.buf)
	}
	m.saveLastOpen()
	name, dir := sessionName(runDir), runDir
	if f, err := os.OpenFile(sessionStatePath(dir), os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		f.WriteString("closed\n")
		f.Close()
	}
	releaseSession()
	next := ""
	for _, d := range openSessionDirs() {
		if d != dir && !sessionInUse(d) {
			next = d
			break
		}
	}
	if next == "" {
		d, err := makeSession()
		if err != nil {
			m.sayErr("Closed " + name + ", but could not make a new session: " + err.Error())
			return
		}
		next = d
	}
	gone := tidySession(dir) // after the next one is made, so it never gets this folder's name
	m.enterSession(next)
	msg := "Closed " + name + "."
	switch gone {
	case "removed":
		msg += " It was empty, so its folder is gone."
	case "trashed":
		msg += " Nothing in it was worth keeping, so its folder went to the Trash."
	default:
		msg += " Its files are kept in " + shortPath(dir) + "."
	}
	m.say(msg + " Now: " + sessionName(next) + ".")
}

// sessionSummary is one line about what this session has open.
func (m *Model) sessionSummary() string {
	files := 0
	for i := range m.tabs {
		if b := m.tabBuf(i); b.Path != "" || b.Modified() {
			files++
		}
	}
	s := fmt.Sprintf("%d %s open", files, map[bool]string{true: "file", false: "files"}[files == 1])
	if m.folder != nil {
		s += ", folder " + shortPath(m.folder.dir)
	}
	if n := m.paneCount(); n > 1 {
		s += fmt.Sprintf(", %d panels", n)
	}
	return s + "."
}
