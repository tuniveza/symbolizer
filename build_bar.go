package main

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The build name's own bar (the owner asked, 12 Dec 2026): the bottom row of
// sy, with the build's name (build.go) glowing in the exact centre:
// ·◈·Name·◈·. Everything else is drawn in the rows above it (m.height leaves
// this row out). A very short window has no bar; the name then goes back in
// the middle of the status bar (view.go).

const buildBarMinHeight = 12 // rows the window needs before it gets the bar

func buildBarFits(height int) bool { return buildName != "" && height >= buildBarMinHeight }

// buildBarRow is the bar, m.width wide.
func (m *Model) buildBarRow() string {
	name := iconGap + "◈" + iconGap + buildName + iconGap + "◈" + iconGap
	nw := lipgloss.Width(name)
	if nw > m.width {
		return stStatus.Render(strings.Repeat(" ", m.width))
	}
	at := (m.width - nw) / 2
	st := lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(buildGlowColour(time.Now())))
	return stStatus.Render(strings.Repeat(" ", at)) + st.Render(name) + stStatus.Render(strings.Repeat(" ", m.width-at-nw))
}
