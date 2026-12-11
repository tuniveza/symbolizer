package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The AltGr+S box (workspace.go): this session and what is in it, the other
// open sessions to go to, and the two session keys.
//
// It is session mode: it stays open after each key, until Esc, S or
// AltGr+S again (or Enter on this session).
//
//	N           a new session (this one stays open)
//	Q           close this session
//	Up / Down   choose another open session · Enter goes to it

// isAltGrS: AltGr+S (it types ß on a UK keyboard).
func (m *Model) isAltGrS(k tea.Key) bool {
	return k.Text == "ß" && !k.Mod.Contains(tea.ModCtrl) || m.altGr.down && k.Code == 's' && k.Mod == 0
}

// sessionKey opens the box on AltGr+S, and takes the keys while it is open.
func (m *Model) sessionKey(k tea.Key) (tea.Cmd, bool) {
	if !m.sessionOpen {
		if !m.isAltGrS(k) || m.help || m.prompt != pNone || m.picker != nil || m.modesOpen || m.themeOpen || m.learn != nil || m.tabMode {
			return nil, false
		}
		m.saveLastOpen() // the box shows this session as it is now
		m.sessionOpen, m.sessionSel = true, 0
		return nil, true
	}
	others := m.otherSessions()
	letter := k.Code
	if r := []rune(k.Text); len(r) == 1 {
		switch r[0] { // AltGr still held: the letters it types on a UK keyboard
		case '”':
			letter = 'n'
		case '@':
			letter = 'q'
		}
	}
	plain := k.Mod&(tea.ModCtrl|tea.ModAlt) == 0
	switch {
	case m.isAltGrS(k) || k.Code == tea.KeyEscape || plain && (letter == 's' || letter == 'S'):
		m.sessionOpen = false
	case plain && letter == 'n':
		m.newSession()
		m.sessionSel = 0
		m.saveLastOpen()
	case plain && letter == 'q':
		m.quitSession()
		m.sessionSel = 0
		m.saveLastOpen()
	case k.Code == tea.KeyUp:
		m.sessionSel = max(0, m.sessionSel-1)
	case k.Code == tea.KeyDown:
		m.sessionSel = min(len(others), m.sessionSel+1)
	case k.Code == tea.KeyEnter:
		if m.sessionSel > 0 && m.sessionSel <= len(others) {
			m.switchSession(others[m.sessionSel-1]) // session mode stays on
			m.sessionSel = 0
			m.saveLastOpen()
		} else {
			m.sessionOpen = false // Enter on this session: done
		}
	}
	return nil, true
}

// otherSessions is every other open session, most recently used first.
func (m *Model) otherSessions() []string {
	var out []string
	for _, d := range openSessionDirs() {
		if d != runDir {
			out = append(out, d)
		}
	}
	return out
}

// sessionBox draws the box.
func (m *Model) sessionBox() string {
	key := stHelpKey.Render
	text := stHelpText.Render
	dim := stHelpNew.Render
	files := 0
	for i := range m.tabs {
		if b := m.tabBuf(i); b.Path != "" || b.Modified() {
			files++
		}
	}
	folder := "none"
	if m.folder != nil {
		folder = shortPath(m.folder.dir)
	}
	started := "now"
	base := strings.TrimPrefix(filepath.Base(runDir), "session-")
	if t, err := time.ParseInLocation("2006-01-02-150405", base[:min(len(base), 17)], time.Local); err == nil {
		started = when(t)
	}
	lines := []string{
		glowText("◆ Session mode · "+sessionName(runDir), cBG),
		"",
		text(fmt.Sprintf("  Started     %s", started)),
		text(fmt.Sprintf("  Folder      %s", folder)),
		text(fmt.Sprintf("  Files open  %d", files)),
		text(fmt.Sprintf("  Panels      %d", m.paneCount())),
		text(fmt.Sprintf("  On screen   %s", m.tabName(m.cur))),
		text(fmt.Sprintf("  Kept in     %s", shortPath(runDir))),
		"",
	}
	others := m.otherSessions()
	mark := func(i int) string {
		if i == m.sessionSel {
			return key("▶ ")
		}
		return "  "
	}
	lines = append(lines, mark(0)+key("this session")+dim("  (stays open until you close it)"))
	if len(others) == 0 {
		lines = append(lines, dim("  No other sessions are open."))
	}
	room := max(m.height-22, 3)
	for i, d := range others {
		if i >= room {
			lines = append(lines, dim(fmt.Sprintf("  … and %d more", len(others)-room)))
			break
		}
		f, p := sessionFacts(d)
		facts := fmt.Sprintf("  ·  %d files", f)
		if p > 1 {
			facts += fmt.Sprintf(", %d panels", p)
		}
		if sessionInUse(d) {
			facts += "  ·  open in another sy window"
		}
		lines = append(lines, mark(i+1)+text(sessionName(d))+dim(facts))
	}
	lines = append(lines, "",
		key("N")+dim(" new  ")+key("Q")+dim(" close this one  ")+
			key("↑↓ Enter")+dim(" go to another  ")+key("Esc / S")+dim(" leave"))
	return stHelpBox.Width(min(m.width-2, 92)).Render(strings.Join(lines, "\n"))
}
