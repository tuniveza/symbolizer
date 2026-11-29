package main

// The builder with the mouse: a toolbar to click, blocks to click (twice: change their words), drag
// (move them, and what's inside them), bricks to drag from the tray to exactly where they go, and the
// Layout view: the program's window drawn in text, its buttons, canvases, texts and sprites drawn as
// what they are, to drag about (their line gets "at X Y") or click to give an action.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// brHit: something clickable on the screen, from the last drawing.
type brHit struct {
	y, x0, x1 int
	kind      string // "tool", "block", "slot", "item", "elem", "window"
	row       int
	slot      brSlot
	item      int
	tool      string
	elem      *brElem
}

// brSlot: a place a new or moved line can go: before row, with this indent.
type brSlot struct {
	row           int
	indent, label string
}

type brDrag struct {
	kind         string // "block", "item", "elem"
	row, end     int
	item         brTrayItem
	elem         *brElem
	x0, y0, x, y int
	moved        bool
	text         string
}

func (m *Model) builderMouseHere(y int) bool {
	return m.inBrick() && m.brick != nil && m.brick.bd.on && !m.help && m.prompt == pNone &&
		y >= textTop && y < textTop+m.textHeight()
}

func (m *Model) brHitAt(x, y int) *brHit {
	s := m.br()
	for i := range s.bd.hits {
		h := &s.bd.hits[i]
		if h.y == y && x >= h.x0 && x < h.x1 {
			return h
		}
	}
	return nil
}

// brSlotAt: where something let go at (x, y) lands: the slot of the row there, else the program's end.
func (m *Model) brSlotAt(x, y int) *brSlot {
	s := m.br()
	var last *brSlot
	for i := range s.bd.hits {
		h := &s.bd.hits[i]
		if h.kind == "block" || h.kind == "slot" {
			if h.y == y {
				sl := h.slot
				return &sl
			}
			if h.y < y {
				sl := h.slot
				last = &sl
			}
		}
	}
	if last != nil && last.label == "at the end" {
		return last
	}
	if y > 0 && s.bd.endSlot != nil {
		return s.bd.endSlot
	}
	return last
}

func (m *Model) builderPress(ms tea.Mouse) tea.Cmd {
	s := m.br()
	if ms.Button != tea.MouseLeft {
		return nil
	}
	h := m.brHitAt(ms.X, ms.Y)
	if h == nil {
		return nil
	}
	switch h.kind {
	case "tool":
		return m.brTool(h.tool)
	case "block":
		blocks := m.brBlocks()
		for _, b := range blocks {
			if b.row == h.row {
				s.bd.drag = &brDrag{kind: "block", row: b.row, end: b.end, x0: ms.X, y0: ms.Y, x: ms.X, y: ms.Y, text: b.text}
			}
		}
	case "item":
		row, _, _ := m.brInsertAt()
		items := m.brFits(row)
		if h.item < len(items) {
			s.bd.pick = h.item
			s.bd.drag = &brDrag{kind: "item", item: items[h.item], x0: ms.X, y0: ms.Y, x: ms.X, y: ms.Y, text: items[h.item].label}
		}
	case "elem":
		s.bd.drag = &brDrag{kind: "elem", elem: h.elem, row: h.elem.Row, x0: ms.X, y0: ms.Y, x: ms.X, y: ms.Y, text: h.elem.Name}
	case "window":
		s.bd.row, s.bd.selElem = h.row, ""
	}
	return nil
}

func (m *Model) builderMotion(ms tea.Mouse) tea.Cmd {
	s := m.br()
	d := s.bd.drag
	if d == nil {
		return nil
	}
	d.x, d.y = ms.X, ms.Y
	if d.y != d.y0 || d.x-d.x0 > 1 || d.x0-d.x > 1 {
		d.moved = true
	}
	s.bd.drop = nil
	if d.moved && d.kind != "elem" && !s.bd.layout {
		s.bd.drop = m.brSlotAt(ms.X, ms.Y)
	}
	return nil
}

func (m *Model) builderRelease(ms tea.Mouse) tea.Cmd {
	s := m.br()
	d, drop := s.bd.drag, s.bd.drop
	s.bd.drag, s.bd.drop = nil, nil
	if d == nil {
		return nil
	}
	if !d.moved { // a click
		switch d.kind {
		case "block":
			twice := d.row == s.bd.lastRow && time.Since(s.bd.lastClick) < 450*time.Millisecond
			s.bd.row, s.bd.end, s.bd.selElem = d.row, -1, ""
			s.bd.lastRow, s.bd.lastClick = d.row, time.Now()
			if twice {
				m.brChangeChosen()
			}
		case "item":
			return m.brTrayKey("enter", "")
		case "elem":
			s.bd.row, s.bd.selElem, s.bd.forElem = d.elem.Row, d.elem.Name, d.elem.Name
			m.brOpenTray("")
			s.bd.where = 0
			m.say("Give " + d.elem.Name + " an action: pick one in the tray (Esc: none).")
		}
		return nil
	}
	switch d.kind {
	case "block":
		if drop == nil {
			return nil
		}
		if drop.row > d.row && drop.row <= d.end {
			m.sayErr("A block can't go inside itself.")
			return nil
		}
		m.brMove(d.row, d.end, drop.row, drop.indent)
		m.say("Moved: " + d.text)
		return m.brickColour()
	case "item":
		if drop == nil {
			return nil
		}
		return m.brAdd(d.item, drop)
	case "elem":
		g := s.bd.geom
		if g.scale == 0 {
			return nil
		}
		e := d.elem
		x := e.X + int(float64(d.x-d.x0)*8/g.scale)
		y := e.Y + int(float64(d.y-d.y0)*16/g.scale)
		x, y = max(0, min(x, g.st.W-e.W)), max(0, min(y, g.st.H-e.H))
		line := string(m.buf.Lines[e.Row])
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		m.buf.Change(Pos{e.Row, 0}, Pos{e.Row, len([]rune(line))}, indent+brPlaceLine(strings.TrimSpace(line), x, y), "")
		s.bd.row, s.bd.selElem = e.Row, e.Name
		m.say(fmt.Sprintf("%s is at %d %d now.", e.Name, x, y))
		return m.brickColour()
	}
	return nil
}

func (m *Model) builderWheel(up bool, ms tea.Mouse) tea.Cmd {
	s := m.br()
	step := map[bool]string{true: "up", false: "down"}[up]
	if s.bd.tray && ms.X >= s.bd.trayX {
		return m.brTrayKey(step, "")
	}
	if !s.bd.tray && s.bd.form == nil {
		cmd, _ := m.builderKey(step, "")
		return cmd
	}
	return nil
}

// brAdd: a tray brick lands at a slot: written at once when it has no holes left, else the form asks.
func (m *Model) brAdd(it brTrayItem, slot *brSlot) tea.Cmd {
	s := m.br()
	f := &brForm{title: "Add " + it.label, say: brPreset(it.say, it.preset), row: slot.row, indent: slot.indent, edit: -1}
	for _, h := range brHole.FindAllStringSubmatch(f.say, -1) {
		f.holes = append(f.holes, h[1])
	}
	f.values = make([]string, len(f.holes))
	f.fresh = make([]bool, len(f.holes))
	for i, h := range f.holes {
		f.values[i] = m.brHoleDefault(h, it.brick)
		f.fresh[i] = f.values[i] != ""
	}
	s.bd.tray = false
	if len(f.holes) == 0 || it.brick == "typed" {
		return m.brFinish(f, nil)
	}
	s.bd.form = f
	return nil
}

// brMove takes lines first..last to before row `to`, the first line given indent (the rest keep theirs
// relative to it), as one undo step.
func (m *Model) brMove(first, last, to int, indent string) {
	lines := make([]string, len(m.buf.Lines))
	for i, l := range m.buf.Lines {
		lines[i] = string(l)
	}
	old := lines[first][:len(lines[first])-len(strings.TrimLeft(lines[first], " \t"))]
	var moved []string
	for _, l := range lines[first : last+1] {
		if strings.TrimSpace(l) == "" {
			moved = append(moved, l)
		} else {
			moved = append(moved, indent+strings.TrimPrefix(l, old))
		}
	}
	rest := append(append([]string(nil), lines[:first]...), lines[last+1:]...)
	if to > last {
		to -= last - first + 1
	}
	to = max(0, min(to, len(rest)))
	out := append(append(append([]string(nil), rest[:to]...), moved...), rest[to:]...)
	end := len(m.buf.Lines) - 1
	m.buf.Change(Pos{0, 0}, Pos{end, len(m.buf.Lines[end])}, strings.Join(out, "\n"), "")
	m.br().bd.row = to
}

func (m *Model) brChangeChosen() {
	cmd, _ := m.builderKey("e", "e")
	_ = cmd
}

// ---- the toolbar ----

var brTools = []struct{ key, text string }{
	{"run", "▶ Run"}, {"check", "✓ Check"}, {"add", "+ Add"}, {"change", "✎ Change"}, {"remove", "✗ Remove"},
	{"bundle", "▣ Bundle"}, {"layout", "⊞ Layout"}, {"text", "≡ Text"}, {"gpu", "◆ Graphical"},
}

func (m *Model) brToolbar(w int) string {
	s := m.br()
	idle := st(cText, cBarBG)
	hot := st(cBG, cEmber).Bold(true)
	dim := st(cDim, cBG)
	var sb strings.Builder
	x := 1
	sb.WriteString(" ")
	for _, t := range brTools {
		text := t.text
		if t.key == "layout" && s.bd.layout {
			text = "☰ Blocks"
		}
		label := " " + text + " "
		style := idle
		if t.key == "run" || (t.key == "layout" && s.bd.layout) {
			style = hot
		}
		wd := lipgloss.Width(label)
		if x+wd+1 > w {
			break
		}
		s.bd.hits = append(s.bd.hits, brHit{y: textTop, x0: x, x1: x + wd, kind: "tool", tool: t.key})
		sb.WriteString(style.Render(label) + dim.Render(" "))
		x += wd + 1
	}
	return sb.String()
}

func (m *Model) brTool(key string) tea.Cmd {
	s := m.br()
	switch key {
	case "run":
		cmd, _ := m.brickKey("alt+r", "")
		return cmd
	case "check":
		s.watched, s.manual, s.brainAsked = -1, true, -1
		m.say("Checking every line again ...")
		return tea.Batch(m.brickColour(), m.brickBrain())
	case "add":
		m.brOpenTray("")
	case "change":
		m.brChangeChosen()
	case "remove":
		return m.brDelete()
	case "bundle":
		m.brBundleAsk()
	case "layout":
		s.bd.layout = !s.bd.layout
		if s.bd.layout {
			m.say("The window as it'll look: drag a thing to move it, click it to give it an action.")
		}
	case "text":
		cmd, _ := m.builderKey("alt+b", "")
		return cmd
	case "gpu":
		return m.brOpenGPU()
	}
	return nil
}

// brOpenGPU: the same program, graphical (brick open --gui: brick remembers it was opened that way).
func (m *Model) brOpenGPU() tea.Cmd {
	if m.buf.Path == "" {
		m.sayErr("Save the program first: the graphical builder opens a file.")
		return nil
	}
	m.saveNow()
	cmd := exec.Command("python3", filepath.Join(brickHome(), "brick.py"), "open", m.buf.Path, "--gui")
	cmd.SysProcAttr = brNewGroup()
	if err := cmd.Start(); err != nil {
		m.sayErr("brick couldn't open it graphical: " + err.Error())
		return nil
	}
	go cmd.Wait()
	m.say("Opened graphical. Both edit the same file.")
	return nil
}

// ---- the layout: the program's window, drawn in text ----

type brElem struct {
	Kind, Name, Words  string
	X, Y, W, H         int
	Placed             bool
	Colour             string // hex, "" when none
	Row                int
	Shape              string
}

type brStageT struct {
	Title    string
	W, H     int
	BG       string
	Row      int
	Game     bool
	Elements []*brElem
	Kinds    []*brElem
}

type brGeom struct {
	st    *brStageT
	scale float64 // px of the program per px of a cell (a cell: 8 x 16 px)
}

var (
	brReWindow = regexp.MustCompile(`(?i)^open (?:a |the )?window(?: called ([^,]+?))?(?:,?\s*(\d+) by (\d+))?(?:,?\s*in ([a-z ]+?))?\.?$`)
	brReGame   = regexp.MustCompile(`(?i)^(?:make|start|create|open) a game(?: called ([^,]+?))?(?:,?\s*(\d+) by (\d+))?(?: in ([a-z ]+?))?\.?$`)
	brReMake   = regexp.MustCompile(`(?i)^(?:make|add|put|create) (?:a |an )?(button|canvas|text|label|box|panel|input box|text box|menu|tabs|3d view)s? called ([a-z]\w*)(.*)$`)
	brReSprite = regexp.MustCompile(`(?i)^(?:the |a |an )?([a-z]\w*) is (?:a |an )?(?:([a-z ]+?) )?(square|box|rectangle|block|circle|ball|oval|disc|dot|spot)(?: (\d+) by (\d+))?(?: at (-?\d+) (-?\d+))?\.?$`)
	brReLook   = regexp.MustCompile(`(?i)^([a-z]+) are (?:([a-z ]+?) )?(square|box|rectangle|block|circle|ball|oval|disc|dot|spot)e?s(?: (\d+) by (\d+))?\.?$`)
	brReAt     = regexp.MustCompile(`(?i)\bat (-?\d+)(?:,?\s*|\s+and\s+)(-?\d+)`)
	brReSize   = regexp.MustCompile(`(?i)\b(\d+) by (\d+)`)
	brReSaying = regexp.MustCompile(`(?i)\bsaying "?([^",]+?)"?(?:\s+at\b|\s+in\b|,|$)`)
	brReIn     = regexp.MustCompile(`(?i)\bin ([a-z]+(?: [a-z]+)?)\s*(?:,|$|with)`)
)

var brColours = map[string]string{"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#00c000",
	"blue": "#0000ff", "yellow": "#ffff00", "orange": "#ff8c00", "purple": "#800080", "pink": "#ff69b4", "grey": "#808080",
	"gray": "#808080", "brown": "#8b4513", "gold": "#ffd700", "silver": "#c0c0c0", "navy": "#000080", "crimson": "#dc143c",
	"lime": "#32cd32", "teal": "#008080", "cyan": "#00ffff", "magenta": "#ff00ff", "maroon": "#800000"}

var brKindSize = map[string][2]int{"button": {120, 36}, "canvas": {300, 200}, "text": {160, 24}, "box": {200, 120},
	"input box": {200, 32}, "menu": {80, 26}, "tabs": {300, 32}, "3d view": {300, 200}}

func brAtoi(s string) int { n, _ := strconv.Atoi(s); return n }

func (m *Model) brStage() *brStageT {
	st := &brStageT{W: 640, H: 480, BG: "#1c1f26", Row: -1, Title: "window 1"}
	for row, raw := range m.buf.Lines {
		line := strings.TrimSpace(string(raw))
		set := func(g []string) {
			if t := strings.Trim(strings.TrimSpace(g[1]), `"`); t != "" {
				st.Title = t
			}
			if g[2] != "" {
				st.W, st.H = brAtoi(g[2]), brAtoi(g[3])
			}
			if c, ok := brColours[strings.ToLower(strings.TrimSpace(g[4]))]; ok {
				st.BG = c
			}
		}
		if g := brReWindow.FindStringSubmatch(line); g != nil && st.Row < 0 {
			st.Row = row
			set(g)
			continue
		}
		if g := brReGame.FindStringSubmatch(line); g != nil && st.Row < 0 {
			st.Row, st.Game, st.W, st.H, st.BG, st.Title = row, true, 480, 360, "#000000", "Game"
			set(g)
			continue
		}
		if g := brReMake.FindStringSubmatch(line); g != nil {
			kind := strings.ToLower(g[1])
			switch kind {
			case "label":
				kind = "text"
			case "panel":
				kind = "box"
			case "text box":
				kind = "input box"
			}
			e := &brElem{Kind: kind, Name: g[2], Row: row, W: brKindSize[kind][0], H: brKindSize[kind][1]}
			if s := brReSize.FindStringSubmatch(g[3]); s != nil {
				e.W, e.H = brAtoi(s[1]), brAtoi(s[2])
			}
			if a := brReAt.FindStringSubmatch(g[3]); a != nil {
				e.X, e.Y, e.Placed = brAtoi(a[1]), brAtoi(a[2]), true
			}
			if s := brReSaying.FindStringSubmatch(g[3]); s != nil {
				e.Words = strings.TrimSpace(s[1])
			}
			if c := brReIn.FindStringSubmatch(g[3]); c != nil {
				e.Colour = brColours[strings.ToLower(c[1])]
			}
			st.Elements = append(st.Elements, e)
			continue
		}
		if g := brReSprite.FindStringSubmatch(line); g != nil && st.Game {
			e := &brElem{Kind: "sprite", Name: g[1], Row: row, Shape: strings.ToLower(g[3]), W: 24, H: 24, Colour: brColours[strings.ToLower(g[2])]}
			if g[4] != "" {
				e.W, e.H = brAtoi(g[4]), brAtoi(g[5])
			}
			if g[6] != "" {
				e.X, e.Y, e.Placed = brAtoi(g[6]), brAtoi(g[7]), true
			} else {
				e.X, e.Y = (st.W-e.W)/2, (st.H-e.H)/2
			}
			st.Elements = append(st.Elements, e)
			continue
		}
		if g := brReLook.FindStringSubmatch(line); g != nil && st.Game {
			st.Kinds = append(st.Kinds, &brElem{Kind: "kind", Name: g[1], Row: row, Shape: strings.ToLower(g[3]), Colour: brColours[strings.ToLower(g[2])]})
		}
	}
	y := 16
	for _, e := range st.Elements {
		if !e.Placed && e.Kind != "sprite" {
			e.X, e.Y = 16, y
			y += e.H + 10
		}
	}
	return st
}

// brPlaceLine writes a new place into a thing's line: its "at X Y" changed, or added before "in ..."/"with ...".
func brPlaceLine(line string, x, y int) string {
	at := fmt.Sprintf("at %d %d", x, y)
	if brReAt.MatchString(line) {
		return brReAt.ReplaceAllString(line, at)
	}
	trimmed := strings.TrimRight(line, " .")
	for _, marker := range []string{" in ", " with "} {
		if i := strings.LastIndex(strings.ToLower(trimmed), marker); i > 0 && !strings.Contains(strings.ToLower(trimmed[i:]), " saying ") {
			return trimmed[:i] + " " + at + trimmed[i:]
		}
	}
	return trimmed + " " + at
}

// brCell: one character of the layout picture.
type brCell struct {
	r      rune
	fg, bg string
	bold   bool
}

// brLayoutBox draws the window and its things in text, w x h (the box's own border included).
func (m *Model) brLayoutBox(w, h, yTop, xLeft int) []string {
	s := m.br()
	dim := st(cDim, cBG)
	hot := st(cEmber, cBG).Bold(true)
	st0 := m.brStage()
	iw, ih := w-2, h-2
	grid := make([][]brCell, ih)
	for y := range grid {
		grid[y] = make([]brCell, iw)
		for x := range grid[y] {
			grid[y][x] = brCell{r: ' ', fg: cText, bg: cBG}
		}
	}
	put := func(x, y int, r rune, fg, bg string, bold bool) {
		if y >= 0 && y < ih && x >= 0 && x < iw {
			if bg == "" {
				bg = grid[y][x].bg
			}
			grid[y][x] = brCell{r: r, fg: fg, bg: bg, bold: bold}
		}
	}
	write := func(x, y int, s string, fg, bg string, bold bool) {
		for i, r := range []rune(s) {
			put(x+i, y, r, fg, bg, bold)
		}
	}
	out := []string{brBoxTop("Layout · "+st0.Title, w, dim, hot)}
	if st0.Row < 0 && len(st0.Elements) == 0 {
		write(2, 1, "No window yet. Add “open a window called …” (or “make a game called …”) from the tray.", cDim, "", false)
	} else {
		// fit the window (cells are 8 x 16 px), with its frame
		scale := min(1.0, float64(iw-4)*8/float64(st0.W), float64(ih-5)*16/float64(st0.H))
		s.bd.geom = brGeom{st: st0, scale: scale}
		cw, chh := max(4, int(float64(st0.W)*scale/8)), max(3, int(float64(st0.H)*scale/16))
		ox, oy := (iw-cw-2)/2, 1
		// the frame: a heavy double line in copper, the title in the top edge
		for x := 0; x < cw+2; x++ {
			put(ox+x, oy, '═', cEmber, "", false)
			put(ox+x, oy+chh+1, '═', cEmber, "", false)
		}
		for y := 0; y < chh+2; y++ {
			put(ox, oy+y, '║', cEmber, "", false)
			put(ox+cw+1, oy+y, '║', cEmber, "", false)
		}
		put(ox, oy, '╔', cEmber, "", false)
		put(ox+cw+1, oy, '╗', cEmber, "", false)
		put(ox, oy+chh+1, '╚', cEmber, "", false)
		put(ox+cw+1, oy+chh+1, '╝', cEmber, "", false)
		write(ox+2, oy, "[ "+st0.Title+" ]", cEmber, "", true)
		s.bd.hits = append(s.bd.hits, brHit{y: yTop + 1 + oy, x0: xLeft + 1 + ox, x1: xLeft + 1 + ox + cw + 2, kind: "window", row: st0.Row})
		for y := 1; y <= chh; y++ {
			for x := 1; x <= cw; x++ {
				put(ox+x, oy+y, ' ', cText, st0.BG, false)
			}
		}
		for _, e := range st0.Elements {
			ex, ey := e.X, e.Y
			if d := s.bd.drag; d != nil && d.kind == "elem" && d.moved && d.elem.Row == e.Row {
				ex = max(0, min(e.X+int(float64(d.x-d.x0)*8/scale), st0.W-e.W))
				ey = max(0, min(e.Y+int(float64(d.y-d.y0)*16/scale), st0.H-e.H))
			}
			cx, cy := ox+1+int(float64(ex)*scale/8), oy+1+int(float64(ey)*scale/16)
			ew, eh := max(1, int(float64(e.W)*scale/8)), max(1, int(float64(e.H)*scale/16))
			ew, eh = min(ew, cw-(cx-ox-1)), min(eh, chh-(cy-oy-1))
			chosen := s.bd.row == e.Row || s.bd.selElem == e.Name
			m.brDrawElem(put, write, e, cx, cy, ew, eh, st0.BG, chosen)
			for y := cy; y < cy+max(1, eh); y++ {
				s.bd.hits = append(s.bd.hits, brHit{y: yTop + 1 + y, x0: xLeft + 1 + cx, x1: xLeft + 1 + cx + max(1, ew), kind: "elem", elem: e, row: e.Row})
			}
		}
		// things that come and go, under the window
		x := ox
		for _, k := range st0.Kinds {
			c := k.Colour
			if c == "" {
				c = cText
			}
			put(x, oy+chh+3, '●', c, "", false)
			write(x+2, oy+chh+3, k.Name+": come and go", cDim, "", false)
			x += len(k.Name) + 18
		}
		write(2, ih-1, "drag a thing to move it · click it to give it an action", cDim, "", false)
	}
	for _, row := range grid {
		var sb strings.Builder
		for _, c := range row {
			stl := st(c.fg, c.bg)
			if c.bold {
				stl = stl.Bold(true)
			}
			sb.WriteString(stl.Render(string(c.r)))
		}
		out = append(out, dim.Render("│")+sb.String()+dim.Render("│"))
	}
	return append(out, dim.Render("└"+strings.Repeat("─", w-2)+"┘"))
}

// brDrawElem draws a thing as what it is: a button raised, a canvas a dark sheet, a sprite its shape.
func (m *Model) brDrawElem(put func(int, int, rune, string, string, bool), write func(int, int, string, string, string, bool),
	e *brElem, x, y, w, h int, bg string, chosen bool) {
	edge := cDim
	if chosen {
		edge = cEmber
	}
	box := func(fill string, edgeC string, rounded bool) {
		tl, tr, bl, br, hz, vt := '┌', '┐', '└', '┘', '─', '│'
		if rounded {
			tl, tr, bl, br = '╭', '╮', '╰', '╯'
		}
		for yy := y; yy < y+h; yy++ {
			for xx := x; xx < x+w; xx++ {
				put(xx, yy, ' ', cText, fill, false)
			}
		}
		if w < 2 || h < 2 {
			return
		}
		for xx := x + 1; xx < x+w-1; xx++ {
			put(xx, y, hz, edgeC, fill, false)
			put(xx, y+h-1, hz, edgeC, fill, false)
		}
		for yy := y + 1; yy < y+h-1; yy++ {
			put(x, yy, vt, edgeC, fill, false)
			put(x+w-1, yy, vt, edgeC, fill, false)
		}
		put(x, y, tl, edgeC, fill, false)
		put(x+w-1, y, tr, edgeC, fill, false)
		put(x, y+h-1, bl, edgeC, fill, false)
		put(x+w-1, y+h-1, br, edgeC, fill, false)
	}
	switch e.Kind {
	case "button":
		fill := "#4b5466"
		if e.Colour != "" {
			fill = e.Colour
		}
		words := e.Words
		if words == "" {
			words = e.Name
		}
		if h >= 3 {
			box(fill, map[bool]string{true: cEmber, false: "#272c36"}[chosen], true)
			write(x+max(1, (w-len([]rune(words)))/2), y+h/2, brCut(words, max(1, w-2)), "#f3f4f6", fill, true)
		} else {
			label := "[ " + words + " ]"
			if chosen {
				label = "▶ " + words + " ◀"
			}
			for xx := x; xx < x+max(w, len([]rune(label))); xx++ {
				put(xx, y, ' ', cText, fill, false)
			}
			write(x, y, label, "#f3f4f6", fill, true)
		}
	case "canvas", "3d view":
		box("#101217", edge, false)
		write(x+1, y, " "+e.Kind+" "+e.Name+" ", cDim, "#101217", false)
	case "box":
		fill := "#262a33"
		if e.Colour != "" {
			fill = e.Colour
		}
		box(fill, edge, true)
	case "text":
		fg := "#e5e7eb"
		if e.Colour != "" {
			fg = e.Colour
		}
		words := e.Words
		if words == "" {
			words = e.Name
		}
		if chosen {
			words = "▸" + words
		}
		write(x, y, words, fg, "", false)
	case "input box":
		box("#14161b", edge, false)
		write(x+1, y+max(0, h/2), brCut(e.Name+"…", max(1, w-2)), cDim, "#14161b", false)
	case "menu":
		write(x, y, e.Name+" ▾", map[bool]string{true: cEmber, false: "#e5e7eb"}[chosen], "", true)
	case "tabs":
		write(x, y, brCut(strings.ReplaceAll(e.Words, ",", " │"), max(1, w)), "#aeb4be", "#23272f", false)
	case "sprite":
		c := e.Colour
		if c == "" {
			c = "#e9dfcf"
		}
		r := '█'
		if strings.Contains("circle ball oval disc dot spot", e.Shape) {
			r = '●'
		}
		for yy := y; yy < y+max(1, h); yy++ {
			for xx := x; xx < x+max(1, w); xx++ {
				put(xx, yy, r, c, "", false)
			}
		}
		if chosen {
			put(x-1, y, '▶', cEmber, "", true)
		}
	}
}

// brHoleDefault: a sensible value for a hole, so a brick works with no typing: its example ("400 by 300"),
// a fresh name ("button2"), the next free place on the window, or a plain word for what it asks.
func (m *Model) brHoleDefault(hole, brick string) string {
	s := m.br()
	h := strings.ToLower(hole)
	taken := map[string]bool{}
	var pools, buttons []string
	for _, t := range list(s.watch, "things") {
		o := obj(t)
		c := str(o, "called")
		taken[strings.ToLower(c)] = true
		if c != "" && !strings.HasPrefix(c, "zz") {
			switch str(o, "kind") {
			case "pool":
				pools = append(pools, c)
			case "button":
				buttons = append(buttons, c)
			}
		}
	}
	fresh := func(base string) string {
		if !taken[base] {
			return base
		}
		for n := 2; ; n++ {
			if name := fmt.Sprint(base, n); !taken[name] {
				return name
			}
		}
	}
	nth := func(xs []string, i int) string {
		if len(xs) > i {
			return xs[i]
		}
		return ""
	}
	switch {
	case strings.HasPrefix(h, "check"):
		return ""
	case h == "title":
		if brick == "game" {
			return "My Game"
		}
		return "My Window"
	case strings.HasPrefix(h, "x y"):
		st := m.brStage()
		y := 20
		for _, e := range st.Elements {
			y = max(y, e.Y+e.H+12)
		}
		return fmt.Sprintf("20 %d", min(y, max(20, st.H-40)))
	case h == "name, like player":
		return fresh("player")
	case h == "plural name, like bullets":
		return fresh("bullets")
	case h == "name" && strings.HasPrefix(brick, "window"):
		return fresh("button")
	case h == "name":
		return fresh("score")
	case h == "button":
		return nth(buttons, 0)
	case h == "thing, like bullet":
		if v := nth(pools, 0); v != "" {
			return v
		}
	case h == "other thing, like enemy":
		if v := nth(pools, 1); v != "" {
			return v
		}
	case h == "list name":
		return fresh("things")
	}
	if i := strings.Index(hole, ", like "); i > 0 {
		return hole[i+len(", like "):]
	}
	return map[string]string{"what to write": "hello", "the question": "What is your name?", "name for the answer": "answer",
		"how many": "3", "how much": "1", "number": "10", "timer name": "timer", "value": "0", "what to add": "1",
		"file": "notes.txt", "word": "apple", "other word": "fruit", "some words": "red apples are sweet",
		"name for each one": "item"}[h]
}
