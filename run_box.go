package main

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// run_box.go — the window a program runs in, drawn over the code
// (run_window.go): a title bar with its buttons, the program (or what the
// build and the program wrote), and a corner ◢ to resize it.

// withRunBox draws the box over the text rows (row 0 is screen row textTop).
func (m *Model) withRunBox(rows []string) []string {
	if !m.runShown() {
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
	r.hits = r.hits[:0]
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
		body = m.runText(inW, r.h-2)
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
	btns := []readBtn{{"⟳ Run again", "F5", "again"}, {other, "F6", "switch"}, {"✕", "", "close"}}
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

// runText is what the box shows when it shows no picture: how it is, and the output.
func (m *Model) runText(w, h int) []string {
	r := m.run
	var head []string
	headFG := cStatusText
	switch r.state {
	case "building":
		head = []string{"Building " + r.name + "…"}
	case "failed":
		head, headFG = []string{r.why}, cError
	case "ended":
		head = []string{r.why, "F5 builds and runs it again · Shift+F5 closes this window"}
	case "running":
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
	if len(out) > 0 {
		out = append(out, "")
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

// runMouseHere: is screen cell x, y on the box?
func (m *Model) runMouseHere(x, y int) bool {
	r := m.run
	return m.runShown() && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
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
		case "title":
			r.drag, r.dragDX, r.dragDY = "move", ms.X-r.x, ms.Y-r.y
			return nil
		case "size":
			r.drag, r.dragDX, r.dragDY = "size", r.x+r.w-ms.X, r.y+r.h-ms.Y
			return nil
		}
	}
	if ms.Y > r.y && ms.Y < r.y+r.h-1 && r.inside && r.state == "running" {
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
	default:
		return m.runShown() && m.runViewMotion(ms)
	}
	m.runFit()
	if !r.inside && time.Since(r.hypr.moved) > 40*time.Millisecond {
		r.hypr.moved = time.Now()
		m.runHyprPlace(false)
	}
	return true
}

// runRelease: the end of a drag, or a button let go over the program.
func (m *Model) runReleaseMouse(ms tea.Mouse) bool {
	r := m.run
	if r == nil {
		return false
	}
	if r.drag != "" {
		r.drag = ""
		m.runFit()
		m.runSaveBox()
		m.runHyprPlace(false)
		return true
	}
	return m.runViewRelease(ms)
}

var _ = fmt.Sprint
