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

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// stampBar is the toolbar line, m.width wide.
func (m *Model) stampBar() string {
	bg := cBarBG
	here := -1
	if s := m.stampLook(); s != nil && m.buf.Cursor.Row < len(s.kinds) {
		here = int(s.kinds[m.buf.Cursor.Row])
	}
	keyStyle := st(cDim, bg)
	textStyle := st(cStatusText, bg)
	dot := st(cGutterLine, bg).Render("  ·  ")
	bar := st(cGutterLine, bg).Render("  │  ")
	head := st(cEmber, bg).Bold(true).Render(" " + iconCell(modes[stampMode].Icon()) + " ")

	// level 0: everything; 1: no words after the symbols; 2: no "Alt+" either
	render := func(level int) string {
		var parts []string
		for i, k := range stampKinds {
			key := "Alt+" + string(rune('1'+i))
			if level == 2 {
				key = string(rune('1' + i))
			}
			chip := st(k.color, bg).Bold(true)
			word := textStyle
			kst := keyStyle
			if i == here { // the area the cursor is in
				lit := mixHex(bg, k.color, 0.25)
				chip, word, kst = st(k.color, lit).Bold(true), st(cStatusText, lit), st(cStatusText, lit)
			}
			pad := chip.Render(" ")
			p := pad + kst.Render(key) + chip.Render(iconGap+k.sym)
			if level == 0 {
				p += word.Render(iconGap + k.word)
			}
			parts = append(parts, p+pad)
		}
		unstamp := "Alt+0 unstamp"
		menu := []string{"Ctrl+T menu", "Alt+Shift+A stamp the rest", "Alt+Shift+C codex", "Alt+Shift+W web page"}
		switch level {
		case 1:
			unstamp, menu = "Alt+0 off", []string{"Ctrl+T menu", "Alt+Shift+A rest", "Alt+Shift+C codex", "Alt+Shift+W web"}
		case 2:
			unstamp, menu = "0 off", []string{"Ctrl+T", "Alt+Shift+A", "Alt+Shift+C", "Alt+Shift+W"}
		}
		parts = append(parts, keyed(unstamp, keyStyle, textStyle))
		var tail []string
		for _, s := range menu {
			tail = append(tail, keyed(s, keyStyle, textStyle))
		}
		return head + strings.Join(parts, st(cGutterLine, bg).Render(" ")) + bar + strings.Join(tail, dot)
	}
	for level := 0; level <= 2; level++ {
		if s := render(level); lipgloss.Width(s) <= m.width {
			return fit(s, m.width, st(cDim, bg))
		}
	}
	return fit(render(2), m.width, st(cDim, bg))
}

// keyed draws "Key words": the key dim, the words plain.
func keyed(s string, keyStyle, textStyle lipgloss.Style) string {
	key, words, ok := strings.Cut(s, " ")
	if !ok {
		return keyStyle.Render(s)
	}
	return keyStyle.Render(key) + textStyle.Render(" "+words)
}
