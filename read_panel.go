package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// read_panel.go — Read mode beside the code (owner asked, 9 Dec 2026: "so
// can see the pdf while coding"). In Text mode AltGr+R (¶ on a UK
// keyboard) opens the reader as a panel on the right; the text's central
// zone shrinks to fit beside it.
//
//	AltGr+R        closed: open it, with the keys
//	               open, keys in the code: give it the keys
//	               open, keys in the panel: close it
//	Esc            the keys go back to the code (the panel stays)
//	Alt+PgDn/PgUp  turn its pages while typing
//	C · F · I      the page in the middle of sy · over all of sy · go to a page
//
// It shows the same PDF as Read mode, on the same page.

// readPanelW is the panel's width, when it is open in Text mode (else 0).
func (m *Model) readPanelW() int {
	if m.mode != 0 || m.read == nil || !m.read.panel {
		return 0
	}
	return readPanelWidth(m.width)
}

// readPanelWidth: 45% of the screen, at least 32, leaving the code 40.
func readPanelWidth(width int) int {
	w := max(32, width*45/100)
	if width-w < 40 {
		w = width - 40
	}
	if w < 24 {
		return 0
	}
	return w
}

// readPanelKey is AltGr+R in Text mode.
func (m *Model) readPanelKey() tea.Cmd {
	m.readEnsure()
	r := m.read
	switch {
	case !r.panel:
		if readPanelWidth(m.width) == 0 {
			m.sayErr("The window is too narrow for the reader beside the code. Alt+M → Read shows it on the whole screen.")
			return nil
		}
		r.panel, r.focus = true, true
		m.ensureVisible()
		m.say("Reader open beside the code. Esc: keys back to the code · AltGr+R again: keys to the reader, then closes it.")
		return m.readScanCmd()
	case !r.focus:
		r.focus = true
		m.say("The keys go to the reader. Esc gives them back to the code.")
	default:
		m.readPanelClose()
	}
	return nil
}

// readPanelClose closes the panel (AltGr+R, or its ✕ Close button).
func (m *Model) readPanelClose() {
	if m.read == nil || !m.read.panel {
		return
	}
	m.read.panel, m.read.focus = false, false
	m.ensureVisible()
	m.say("Reader closed. AltGr+R opens it again on the same page.")
}

// readPanelFocusKey is a key while the panel has the keys.
func (m *Model) readPanelFocusKey(k tea.Key) tea.Cmd {
	r := m.read
	name := keyName(k)
	if name == "esc" && (r.doc == nil && r.query == "" || r.doc != nil && r.doc.jump == "" && !r.doc.asking && r.big == "") {
		r.focus = false
		m.say("The keys are back in the code. AltGr+R gives them to the reader again.")
		return nil
	}
	if r.doc != nil {
		return m.readDocKey(name, k.Text)
	}
	return m.readLibKey(name, k)
}

// readPanelTurn is Alt+PgDn / Alt+PgUp in the code: the panel's next or last page.
func (m *Model) readPanelTurn(name string) tea.Cmd {
	if m.read.doc == nil {
		m.say("Choose a PDF first: AltGr+R gives the reader the keys.")
		return nil
	}
	return m.readDocKey(strings.TrimPrefix(name, "alt+"), "")
}

// readPanelRows is the panel, h rows each pw wide: a line on its left, then the reader.
func (m *Model) readPanelRows(pw, h int) []string {
	r := m.read
	r.ox, r.oy = m.width-pw+1, textTop // the body starts after the line on its left
	var body []string
	if r.doc != nil {
		body = m.readViewer(r.doc, pw-1, h, r.focus)
	} else {
		body = m.readLibrary(pw-1, h, r.focus)
	}
	edge := cGutterLine
	if r.focus {
		edge = cEmber
	}
	line := sgr(edge, cBG, false, false, false) + "▏" + ansiReset
	out := make([]string, h)
	blank := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", pw-1) + ansiReset
	for i := range out {
		b := blank
		if i < len(body) {
			b = body[i]
		}
		out[i] = line + b
	}
	return out
}

// withReadPanel puts the panel to the right of the text rows.
func (m *Model) withReadPanel(rows []string) []string {
	pw := m.readPanelW()
	if pw == 0 {
		return rows
	}
	panel := m.readPanelRows(pw, len(rows))
	for i, row := range rows {
		if ansi.StringWidth(row) > m.width-pw {
			row = ansi.Truncate(row, m.width-pw, "")
		}
		rows[i] = row + panel[i]
	}
	return rows
}
