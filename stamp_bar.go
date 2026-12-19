package main

// ---- Stamper's toolbar: every Stamper key on one line --------------------------------------
//
// In Stamper mode the line above the status bar (the time and weather in
// Text mode) shows Stamper's keys, as Design, Draw and Codex show theirs
// (the owner asked, 12 Dec 2026: "where is the stamper toolbar with all the
// shortcuts related to the functionality of stamper mode"):
//
//	✠  Alt+1 ◆ title · Alt+2 ¶ text · Alt+3 ╬ table · Alt+4 ◇ diagram · Alt+5 ▁ footer · Alt+0 unstamp │ Ctrl+T menu · Alt+Shift+A stamp the rest · Alt+Shift+C codex
//
// The kind of area the cursor is in is lit up. On a narrow window the words
// go first, then the keys' "Alt+", so every key still shows.
//
// Every button can be clicked (the owner asked, 19 Dec 2026): a stamp stamps
// the paragraph the cursor is in, or exactly the highlighted lines.

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// stampBarHit is a button of the toolbar: where it is (cells from the left, x1
// not included) and what a click on it does.
type stampBarHit struct {
	x0, x1 int
	act    string // "1"…"5" a stamp, "0" unstamp, "menu", "rest", "codex"
}

// stampBar is the toolbar line, m.width wide. Every stamp is a button in its
// own colour, and so is every other key on it: a click does what the key
// does (the owner asked, 19 Dec 2026, for stamping by pointing, not by
// typing). Where the buttons are is kept for stampBarClick.
func (m *Model) stampBar() string {
	bg := cBarBG
	here := -1
	if s := m.stampLook(); s != nil && m.buf.Cursor.Row < len(s.kinds) {
		here = int(s.kinds[m.buf.Cursor.Row])
	}
	keyStyle := st(cDim, bg)
	textStyle := st(cStatusText, bg)
	head := st(cEmber, bg).Bold(true).Render(" " + iconCell(modes[stampMode].Icon()) + " ")

	// level 0: everything; 1: no "Alt+" on the stamps; 2: no words after the
	// symbols; 3: no "Alt+" there either
	render := func(level int) (string, []stampBarHit) {
		var sb strings.Builder
		var hits []stampBarHit
		x := 0
		add := func(s, act string) {
			w := lipgloss.Width(s)
			if act != "" {
				hits = append(hits, stampBarHit{x, x + w, act})
			}
			sb.WriteString(s)
			x += w
		}
		add(head, "")
		gap := st(cGutterLine, bg).Render(" ")
		for i, k := range stampKinds {
			key := "Alt+" + string(rune('1'+i))
			if level == 1 || level == 3 {
				key = string(rune('1' + i))
			}
			face := mixHex(bg, k.color, 0.16) // a button in the stamp's colour
			if i == here {                    // the area the cursor is in
				face = mixHex(bg, k.color, 0.38)
			}
			chip := st(k.color, face).Bold(true)
			word := st(cStatusText, face)
			kst := st(mixHex(face, cStatusText, 0.6), face)
			p := chip.Render(" ") + kst.Render(key) + chip.Render(iconGap+k.sym)
			if level <= 1 {
				p += word.Render(iconGap + k.word)
			}
			add(p+chip.Render(" "), string(rune('1'+i)))
			add(gap, "")
		}
		unstamp := "Alt+0 unstamp"
		menu := []string{"Ctrl+T menu", "Alt+Shift+A stamp the rest", "Alt+Shift+C codex", "Alt+Shift+W web page"}
		switch level { // narrower: Ctrl+T's panel has the rest (stamp_point.go)
		case 1:
			unstamp, menu = "0 unstamp", []string{"Ctrl+T more"}
		case 2:
			unstamp, menu = "Alt+0 off", []string{"Ctrl+T more"}
		case 3:
			unstamp, menu = "0 off", []string{"Ctrl+T"}
		}
		face := mixHex(bg, cDim, 0.18)
		pad := st(cDim, face).Render(" ")
		add(pad+keyed(unstamp, st(cDim, face), st(cStatusText, face))+pad, "0")
		add(st(cGutterLine, bg).Render("  │  "), "")
		for i, s := range menu {
			if i > 0 {
				add(st(cGutterLine, bg).Render("  ·  "), "")
			}
			add(keyed(s, keyStyle, textStyle), []string{"menu", "rest", "codex", "web"}[i])
		}
		return sb.String(), hits
	}
	for level := 0; level <= 3; level++ {
		if s, hits := render(level); lipgloss.Width(s) <= m.width || level == 3 {
			m.sp().barHits = hits
			return fit(s, m.width, st(cDim, bg))
		}
	}
	return ""
}

// stampBarClick: a click at x on the toolbar does what that button does.
func (m *Model) stampBarClick(x int) tea.Cmd {
	for _, h := range m.sp().barHits {
		if x >= h.x0 && x < h.x1 && x < m.width {
			return m.stampAct(h.act)
		}
	}
	return nil
}

// stampAct does one of Stamper's actions, from the toolbar or the menu panel.
func (m *Model) stampAct(act string) tea.Cmd {
	m.sp().menu = false
	switch act {
	case "1", "2", "3", "4", "5":
		return m.stampHere(int(act[0] - '1'))
	case "0":
		return m.unstampHere()
	case "menu":
		m.sp().menu = true
		m.msg = ""
		return nil
	case "rest":
		return m.stampRest()
	case "codex":
		return m.stampToCodex()
	case "web":
		return m.stampToWebsite() // site_out.go
	}
	return nil
}

// keyed draws "Key words": the key dim, the words plain.
func keyed(s string, keyStyle, textStyle lipgloss.Style) string {
	key, words, ok := strings.Cut(s, " ")
	if !ok {
		return keyStyle.Render(s)
	}
	return keyStyle.Render(key) + textStyle.Render(" "+words)
}
