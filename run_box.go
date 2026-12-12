package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// run_box.go — what F5 shows (run_window.go):
//
//   - the build panel, at the bottom, the whole width, under the code (not
//     over it): how the build and the program are doing, and what they wrote
//     (owner asked, 11 Dec 2026: "put the build panel at the bottom not
//     overlapping the code and in full size");
//   - while the program runs, its window, over the code: a title bar with its
//     buttons, the program, and a corner ◢ to resize it.

// runFloatShown: the program's window is drawn in sy (inside sy, while it
// runs; in its own window it is Hyprland's, in the middle of the screen).
func (m *Model) runFloatShown() bool {
	return m.runShown() && m.run.state == "running" && m.run.inside
}

// runPanelH is the build panel's height: as dragged, else a third of the
// text area; 0 when it is not shown.
func (m *Model) runPanelH() int {
	if !m.runShown() {
		return 0
	}
	all := m.height - 5
	h := max(6, all/3)
	if m.run.panelH > 0 {
		h = m.run.panelH
	}
	return max(0, min(max(3, h), all-5)) // its bar and 2 lines at least; the code keeps 5 rows
}

// runPanelTop is the screen row of the build panel's title bar.
func (m *Model) runPanelTop() int { return textTop + m.baseTextHeight() }

// withRunBox draws the program's window over the text rows (row 0 is screen row textTop).
func (m *Model) withRunBox(rows []string) []string {
	if m.run != nil {
		m.run.hits = m.run.hits[:0] // the window's and the panel's buttons, drawn anew
	}
	if !m.runFloatShown() {
		return rows
	}
	m.runFit()
	r := m.run
	box := m.runBoxRows()
	for i, line := range box {
		y := r.y + i - textTop
		if y >= 0 && y < len(rows) {
			rows[y] = runSplice(rows[y], r.x, r.w, line)
		}
	}
	return rows
}

// runSplice puts mid, w cells wide, over row from cell x.
func runSplice(row string, x, w int, mid string) string {
	left := ansi.Truncate(row, x, "")
	if lw := ansi.StringWidth(left); lw < x {
		left += strings.Repeat(" ", x-lw)
	}
	right := ansi.TruncateLeft(row, x+w, "")
	return left + ansiReset + mid + ansiReset + right
}

// runBoxRows are the box's rows, each r.w wide.
func (m *Model) runBoxRows() []string {
	r := m.run
	edge := cGutterLine
	if r.focus || r.drag != "" {
		edge = cEmber
	}
	inW := r.w - 2
	out := []string{m.runTitle()}

	var body []string
	v := r.view
	if r.inside && r.state == "running" && v != nil && v.cols > 0 && v.imgID != 0 {
		x0, y0 := m.runPicAt()
		padL := x0 - r.x - 1
		blank := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", inW) + ansiReset
		for i := 0; i < r.h-2; i++ {
			row := i - (y0 - r.y - 1)
			if row < 0 || row >= v.rows {
				body = append(body, blank)
				continue
			}
			body = append(body, sgr(cText, cBG, false, false, false)+strings.Repeat(" ", padL)+ansiReset+
				readPlaceRow(v.imgID, row, v.cols)+
				sgr(cText, cBG, false, false, false)+strings.Repeat(" ", max(0, inW-padL-v.cols))+ansiReset)
		}
	} else {
		body = m.runText(inW, r.h-2, false)
	}
	side := sgr(edge, cBG, false, false, false) + "│" + ansiReset
	for _, b := range body {
		out = append(out, side+mgPad(mgFit2(b, inW), inW, cBG)+side)
	}

	hint := "─ drag the title to move · ◢ to resize "
	switch {
	case r.inside && r.focus:
		hint = "─ " + r.name + " has the keys · Alt+Esc or a click outside gives them back "
	case r.inside && r.state == "running":
		hint = "─ click in it to give it the keys "
	}
	fill := max(0, inW-1-ansi.StringWidth(hint))
	if ansi.StringWidth(hint) > inW-1 {
		hint, fill = "", inW-1
	}
	bottom := mgRender(seg{text: "╰" + hint + strings.Repeat("─", fill), fg: edge, bg: cBG},
		seg{text: "◢", fg: cEmber, bg: cBG, bold: true}, seg{text: "╯", fg: edge, bg: cBG})
	out = append(out, bottom)
	r.hits = append(r.hits, readHit{x0: r.x + r.w - 3, x1: r.x + r.w, y: r.y + r.h - 1, act: "size"})
	return out
}

// runTitle is the title bar: what runs and how, then the buttons.
func (m *Model) runTitle() string {
	r := m.run
	bg := cBarBG
	if r.focus {
		bg = cSelection
	}
	state := map[string]string{"building": "◌", "running": "▶", "ended": "■", "failed": "✕"}[r.state]
	where := "inside sy"
	other := "⇄ Own window"
	if !r.inside {
		where, other = "own window", "⇄ Inside sy"
	}
	left := " " + state + " " + r.name + "  · " + where + " "
	btns := []readBtn{{"⟳ Run again", "F5", "again"}, {other, "F6", "switch"}, {"✕", "", "stop"}}
	full := func(b readBtn, keys bool) string {
		if keys && b.key != "" {
			return " " + b.label + " " + b.key + " "
		}
		return " " + b.label + " "
	}
	keys := true
	width := func() int {
		n := 0
		for _, b := range btns {
			n += ansi.StringWidth(full(b, keys)) + 1
		}
		return n
	}
	if ansi.StringWidth(left)+width() > r.w {
		keys = false // first the keys go, then the title is cut short, last the buttons
	}
	for width()+10 > r.w && len(btns) > 1 {
		btns = btns[1:] // the smallest box keeps ✕
	}
	bw := width()
	lw := max(0, r.w-bw)
	var sb strings.Builder
	sb.WriteString(mgRender(seg{text: left, fg: cGlow, bg: bg, bold: true, w: lw}))
	x := r.x + lw
	r.hits = append(r.hits, readHit{x0: r.x, x1: x, y: r.y, act: "title"})
	for _, b := range btns {
		t := full(b, keys)
		sb.WriteString(mgRender(seg{text: " ", fg: cText, bg: bg}))
		fg := cStatusText
		if b.act == "close" {
			fg = cEmber
		}
		label := " " + b.label + " "
		sb.WriteString(mgRender(seg{text: label, fg: fg, bg: cStatusBG, bold: true}))
		if k := strings.TrimPrefix(t, label); k != "" {
			sb.WriteString(mgRender(seg{text: k, fg: cDim, bg: cStatusBG}))
		}
		w := ansi.StringWidth(t) + 1
		r.hits = append(r.hits, readHit{x0: x + 1, x1: x + w, y: r.y, act: b.act})
		x += w
	}
	return mgPad(sb.String(), r.w, bg)
}

// runPanelRows are the build panel's rows, the whole width: a title bar with
// its buttons, then how it is and what the build and the program wrote.
func (m *Model) runPanelRows() []string {
	r, h, top := m.run, m.runPanelH(), m.runPanelTop()
	if h == 0 {
		return nil
	}
	state := map[string]string{"building": "◌", "running": "▶", "ended": "■", "failed": "✕"}[r.state]
	left := " " + state + " Build · " + r.name + "   ⇕ drag this bar to resize "
	btns := []readBtn{{"⟳ Run again", "F5", "again"}, {"✕ Close", "Esc", "close"}}
	if r.state == "running" || r.state == "building" {
		btns[1] = readBtn{"■ Stop", "Esc", "stop"}
	}
	bw := 0
	for _, b := range btns {
		bw += ansi.StringWidth(" "+b.label+"  "+b.key+" ") + 1
	}
	var sb strings.Builder
	if ansi.StringWidth(left) > m.width-bw {
		left = " " + state + " Build · " + r.name + " " // narrow: the hint goes first
	}
	sb.WriteString(mgRender(seg{text: left, fg: cGlow, bg: cBarBG, bold: true, w: max(0, m.width-bw)}))
	x := max(0, m.width-bw)
	r.hits = append(r.hits, readHit{x0: 0, x1: x, y: top, act: "panel"})
	for _, b := range btns {
		label := " " + b.label + " "
		sb.WriteString(mgRender(seg{text: " ", fg: cText, bg: cBarBG}))
		fg := cStatusText
		if b.act != "again" {
			fg = cEmber
		}
		sb.WriteString(mgRender(seg{text: label, fg: fg, bg: cStatusBG, bold: true}))
		sb.WriteString(mgRender(seg{text: " " + b.key + " ", fg: cDim, bg: cStatusBG}))
		w := ansi.StringWidth(label+" "+b.key+" ") + 1
		r.hits = append(r.hits, readHit{x0: x + 1, x1: x + w, y: top, act: b.act})
		x += w
	}
	out := []string{mgPad(sb.String(), m.width, cBarBG)}
	for _, l := range m.runText(m.width, h-1, true) {
		out = append(out, mgPad(mgFit2(l, m.width), m.width, cBG))
	}
	return out
}

// runText is what shows when no picture does: how it is (in the panel, and
// the program's window while it runs), and in the panel what was written.
func (m *Model) runText(w, h int, panel bool) []string {
	r := m.run
	var head []string
	headFG := cStatusText
	switch r.state {
	case "building":
		head = []string{"Building " + r.name + "…"}
	case "failed":
		head, headFG = []string{r.why}, cError
	case "ended":
		head = []string{r.why, "F5 builds and runs it again · Esc closes this panel"}
	case "running":
		if panel && !r.inside {
			head = []string{r.name + " is running in its own window, in the middle of the screen, with the keys.",
				"Super + drag moves it · drag its edge (or Super + right drag) resizes it · Esc here stops it"}
			break
		}
		if panel {
			break // the program's window says how it is
		}
		if !r.inside {
			head = []string{r.name + " is in its own window, over this box.", "Its window not here? It may have no window sy can find. F6 tries inside sy."}
		} else if time.Since(r.started) > 4*time.Second {
			head = []string{"No picture yet. Inside sy shows SDL programs.", "F6 opens it in its own window instead."}
		} else {
			head = []string{"Starting " + r.name + "…"}
		}
	}
	var out []string
	for _, l := range head {
		out = append(out, mgRender(seg{text: " " + l, fg: headFG, bg: cBG, bold: true, w: w}))
	}
	if len(out) > 0 && panel {
		out = append(out, "")
	}
	if !panel {
		h = min(h, len(out)) // the program's window: no output (it is in the panel)
	}
	for _, l := range r.log.tail(max(0, h-len(out))) {
		fg := cDim
		low := strings.ToLower(l)
		if strings.Contains(low, "error") {
			fg = cError
		} else if strings.Contains(low, "warning") {
			fg = cAccent
		}
		out = append(out, mgRender(seg{text: " " + l, fg: fg, bg: cBG, w: w}))
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out[:h]
}

// ---- the mouse -----------------------------------------------------------------------

// runMouseHere: is screen cell x, y on the program's window or the build panel?
func (m *Model) runMouseHere(x, y int) bool {
	if top := m.runPanelTop(); m.runShown() && y >= top && y < top+m.runPanelH() {
		return true
	}
	return m.runInFloat(x, y)
}

// runInFloat: is screen cell x, y on the program's window?
func (m *Model) runInFloat(x, y int) bool {
	r := m.run
	return m.runFloatShown() && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func (r *runWin) hitAt(x, y int) string {
	for _, h := range r.hits {
		if h.y == y && x >= h.x0 && x < h.x1 {
			return h.act
		}
	}
	return ""
}

// runPress is a mouse button pressed on the box.
func (m *Model) runPress(ms tea.Mouse) tea.Cmd {
	r := m.run
	act := r.hitAt(ms.X, ms.Y)
	if ms.Button == tea.MouseLeft {
		switch act {
		case "again":
			return m.runStart()
		case "switch":
			return m.runSwitch()
		case "close":
			m.runClose()
			return nil
		case "stop":
			return m.runEscStop()
		case "title":
			r.drag, r.dragDX, r.dragDY = "move", ms.X-r.x, ms.Y-r.y
			return nil
		case "size":
			r.drag, r.dragDX, r.dragDY = "size", r.x+r.w-ms.X, r.y+r.h-ms.Y
			return nil
		case "panel":
			r.drag = "panel" // the panel's bar: up makes it taller, down shorter
			return nil
		}
	}
	if m.runInFloat(ms.X, ms.Y) && ms.Y > r.y && ms.Y < r.y+r.h-1 && r.inside && r.state == "running" {
		if !r.focus {
			r.focus = true
			m.say(r.name + " has the keys and the mouse. Alt+Esc, or a click outside its window, gives them back.")
		}
		m.runViewPress(ms) // run_view.go
	}
	return nil
}

// runMotion: the box dragged, or the mouse over the program.
func (m *Model) runMotion(ms tea.Mouse) bool {
	r := m.run
	if r == nil {
		return false
	}
	switch r.drag {
	case "move":
		r.x, r.y = ms.X-r.dragDX, ms.Y-r.dragDY
	case "size":
		r.w, r.h = ms.X+r.dragDX-r.x, ms.Y+r.dragDY-r.y
	case "panel":
		r.panelH = max(3, min(textTop+m.height-5-ms.Y, m.height-10)) // its bottom stays put
	default:
		return m.runShown() && m.runViewMotion(ms)
	}
	m.runFit()
	return true
}

// runRelease: the end of a drag, or a button let go over the program.
func (m *Model) runReleaseMouse(ms tea.Mouse) bool {
	r := m.run
	if r == nil {
		return false
	}
	if r.drag != "" {
		if r.drag == "panel" {
			saveSetting("run-panel", strconv.Itoa(r.panelH))
		}
		r.drag = ""
		m.runFit()
		m.runSaveBox()
		return true
	}
	return m.runViewRelease(ms)
}

var _ = fmt.Sprint
