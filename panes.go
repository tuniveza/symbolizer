package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Panels (10 Dec 2026): the text area split into several panels, each
// showing a tab of its own, in Text mode. One panel has the keys.
//
//	AltGr + P, then N       a new panel (the one with the keys splits in two)
//	AltGr + P, then Q       close this panel (its file stays open as a tab)
//	AltGr + P, then arrows  go to the panel that way; keep pressing arrows to go
//	                        on. It ends when the arrows are left alone for a
//	                        moment, or P is pressed again
//	AltGr + P, then R       resize: the arrows move this panel's edge, until P
//	AltGr + Shift + P       grab this panel: the arrows move it (it swaps places
//	                        with the panel that way); P leaves it there
//
// The panels are a tree: each split is side by side or one above the other,
// with a share for its first part. The layout is kept with the session
// (session.state's panes line, workspace.go).

type paneNode struct {
	tab    *tab      // a panel: the tab it shows (nil for a split)
	side   bool      // a split: side by side (else one above the other)
	ratio  float64   // a split: the first part's share
	a, b   *paneNode // a split's two parts
	parent *paneNode
}

type paneSet struct {
	root, focus *paneNode
	mode        string    // "" · "wait" (after AltGr+P) · "move" · "resize" · "grab"
	at          time.Time // the last key in the mode
}

type rect struct{ x, y, w, h int }

const (
	paneMoveIdle = 2 * time.Second // arrows left alone this long: moving ends
	paneWaitIdle = 4 * time.Second // AltGr+P with nothing after it, or resizing left alone
	paneMinW     = 12
	paneMinH     = 4
)

type paneTick struct{}

func paneTickCmd() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return paneTick{} })
}

// panesOn: there is more than one panel, and Text mode shows them.
func (m *Model) panesOn() bool {
	return m.panes != nil && m.panes.root != nil && m.panes.root.tab == nil && m.mode == 0
}

func (m *Model) paneCount() int {
	if m.panes == nil || m.panes.root == nil {
		return 1
	}
	return len(m.panes.root.leaves())
}

func (n *paneNode) leaves() []*paneNode {
	if n.tab != nil {
		return []*paneNode{n}
	}
	return append(n.a.leaves(), n.b.leaves()...)
}

// paneArea is the screen the panels share: the text area, less the reader.
func (m *Model) paneArea() rect {
	return rect{0, textTop, m.width - m.readPanelW(), m.baseTextHeight()}
}

// paneRects is where each panel is, header row included.
func (m *Model) paneRects() map[*paneNode]rect {
	out := map[*paneNode]rect{}
	var place func(n *paneNode, r rect)
	place = func(n *paneNode, r rect) {
		if n.tab != nil {
			out[n] = r
			return
		}
		if n.side {
			wa := int(float64(r.w-1) * n.ratio)
			wa = max(min(wa, r.w-1-paneMinW), min(paneMinW, (r.w-1)/2))
			place(n.a, rect{r.x, r.y, wa, r.h})
			place(n.b, rect{r.x + wa + 1, r.y, r.w - wa - 1, r.h})
			return
		}
		ha := int(float64(r.h) * n.ratio)
		ha = max(min(ha, r.h-paneMinH), min(paneMinH, r.h/2))
		place(n.a, rect{r.x, r.y, r.w, ha})
		place(n.b, rect{r.x, r.y + ha, r.w, r.h - ha})
	}
	place(m.panes.root, m.paneArea())
	return out
}

// textRect is where the text goes for the panel being worked on: the one
// with the keys, or the one being drawn. ok is false with no panels.
func (m *Model) textRect() (rect, bool) {
	if m.paneDraw != nil {
		return *m.paneDraw, true
	}
	if !m.panesOn() {
		return rect{}, false
	}
	r := m.paneRects()[m.panes.focus]
	return rect{r.x, r.y + 1, r.w, max(r.h-1, 1)}, true
}

// textY is the screen row where the text starts.
func (m *Model) textY() int {
	if r, ok := m.textRect(); ok {
		return r.y
	}
	return textTop
}

// syncPanes keeps the panel with the keys on the tab on screen, and puts
// any panel whose tab was closed on it too.
func (m *Model) syncPanes() {
	p := m.panes
	if p == nil || p.root == nil || m.cur >= len(m.tabs) {
		return
	}
	p.focus.tab = m.tabs[m.cur]
	open := map[*tab]bool{}
	for _, t := range m.tabs {
		open[t] = true
	}
	for _, l := range p.root.leaves() {
		if !open[l.tab] {
			l.tab = m.tabs[m.cur]
		}
	}
}

// focusPane gives the keys to panel n.
func (m *Model) focusPane(n *paneNode) {
	p := m.panes
	if n == p.focus {
		return
	}
	m.saveNow()
	m.storeTab()
	p.focus = n
	for i, t := range m.tabs {
		if t == n.tab {
			m.showTab(i)
			break
		}
	}
	m.ensureVisible()
}

// ---- drawing --------------------------------------------------------------------------

// paneRows draws every panel, each with a header row naming its file.
func (m *Model) paneRows() []string {
	m.syncPanes()
	m.storeTab()
	keep := struct {
		buf         *Buffer
		hl          *Highlighter
		top, sub, l int
	}{m.buf, m.hl, m.top, m.topSub, m.left}
	names := map[*tab]string{} // before any panel's text is swapped in (tabName looks at m.buf)
	for i, t := range m.tabs {
		names[t] = m.tabName(i)
	}
	area := m.paneArea()
	grid := make([]strings.Builder, area.h)
	rects := m.paneRects()
	for _, leaf := range m.panes.root.leaves() {
		r := rects[leaf]
		t := leaf.tab
		tr := rect{r.x, r.y + 1, r.w, max(r.h-1, 1)}
		m.paneDraw = &tr
		m.buf, m.hl, m.top, m.topSub, m.left = t.buf, t.hl, t.top, t.topSub, t.left
		if leaf != m.panes.focus {
			m.ensureVisible() // a smaller panel may need the view moved to its cursor
			t.top, t.topSub, t.left = m.top, m.topSub, m.left
		}
		var text strings.Builder
		m.drawText(&text)
		rows := m.withMargins(strings.Split(strings.TrimSuffix(text.String(), "\n"), "\n"))
		m.paneDraw = nil
		lines := append([]string{m.paneHeader(leaf, names[leaf.tab], r.w)}, rows...)
		for i := 0; i < r.h && r.y-area.y+i < len(grid); i++ {
			row := ""
			if i < len(lines) {
				row = lines[i]
			}
			row = fitANSI(row, r.w)
			g := &grid[r.y-area.y+i]
			if r.x > 0 {
				g.WriteString(m.paneSeparator()) // the line between side-by-side panels
			}
			g.WriteString(row)
		}
	}
	m.buf, m.hl, m.top, m.topSub, m.left = keep.buf, keep.hl, keep.top, keep.sub, keep.l
	out := make([]string, len(grid))
	for i := range grid {
		out[i] = fitANSI(grid[i].String(), area.w)
	}
	return out
}

// fitANSI cuts or pads a row with colours in it to exactly w columns.
func fitANSI(s string, w int) string {
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w, "")
	}
	if n < w {
		return s + sgr(cText, cBG, false, false, false) + strings.Repeat(" ", w-n) + ansiReset
	}
	return s
}

func (m *Model) paneSeparator() string {
	fg := cGutterLine
	if p := m.panes; p != nil && p.mode != "" {
		fg = cDim
	}
	return sgr(fg, cBG, false, false, false) + "│" + ansiReset
}

// paneHeader is a panel's top row: its file's name, lit for the panel with
// the keys, with what the panel keys do while they are in use.
func (m *Model) paneHeader(n *paneNode, name string, w int) string {
	if name == "" {
		name = "new"
	}
	focus := n == m.panes.focus
	fg, bg, mark := cDim, cBarBG, "  "
	if focus {
		fg, bg, mark = cGlow, cStatusBG, "● "
	}
	text := " " + mark + name
	if focus {
		switch m.panes.mode {
		case "wait":
			text += "   N new · Q close · arrows go · R resize · Shift grabs · P done"
		case "move":
			text += "   arrows: go to a panel · P done"
		case "resize":
			text += "   resizing: arrows move the edge · P done"
		case "grab":
			text += "   grabbed: arrows move it · P leaves it here"
		}
	}
	s := sgr(fg, bg, focus, false, false) + text
	if n := ansi.StringWidth(text); n < w {
		s += strings.Repeat(" ", w-n)
	}
	return ansi.Truncate(s, w, "") + ansiReset
}

// ---- changing the panels ----------------------------------------------------------------

// newPane splits the panel with the keys; the new half shows a new tab.
func (m *Model) newPane() {
	m.storeTab()
	if m.panes == nil || m.panes.root == nil {
		leaf := &paneNode{tab: m.tabs[m.cur]}
		m.panes = &paneSet{root: leaf, focus: leaf}
	}
	p := m.panes
	old := p.focus
	r := m.paneArea()
	if m.panesOn() {
		r = m.paneRects()[old]
	}
	if r.w < 2*paneMinW+1 && r.h < 2*paneMinH {
		m.sayErr("This panel is too small to split.")
		return
	}
	side := r.w >= 2*paneMinW+1 && (r.w >= r.h*5/2 || r.h < 2*paneMinH)
	m.saveNow()
	m.addTab(newDraft())
	kept := &paneNode{tab: old.tab}
	fresh := &paneNode{tab: m.tabs[m.cur]}
	old.tab, old.side, old.ratio, old.a, old.b = nil, side, 0.5, kept, fresh
	kept.parent, fresh.parent = old, old
	p.focus = fresh
	how := "below"
	if side {
		how = "beside it"
	}
	m.say(fmt.Sprintf("New panel %s, with a new tab: %d panels. Alt+O opens a file in it.", how, m.paneCount()))
	m.ensureVisible()
}

// closePane closes the panel with the keys. Its file stays open as a tab,
// unless it is a new tab nothing was written in.
func (m *Model) closePane() {
	p := m.panes
	if !m.panesOn() {
		m.say("Only one panel. AltGr+P, then N makes another.")
		return
	}
	n := p.focus
	parent := n.parent
	other := parent.a
	if other == n {
		other = parent.b
	}
	// the other half takes the split's place
	*parent = paneNode{tab: other.tab, side: other.side, ratio: other.ratio, a: other.a, b: other.b, parent: parent.parent}
	if parent.a != nil {
		parent.a.parent, parent.b.parent = parent, parent
	}
	m.saveNow()
	m.storeTab()
	blank := m.blankDraft()
	gone := m.cur
	next := parent.leaves()[0]
	p.focus = next
	if blank && !m.tabShownElsewhere(n.tab, n) {
		m.tabs = append(m.tabs[:gone], m.tabs[gone+1:]...)
		m.cur = min(m.cur, len(m.tabs)-1)
	}
	for i, t := range m.tabs {
		if t == next.tab {
			m.showTab(i)
		}
	}
	if p.root.tab != nil {
		m.panes = nil // one panel left: no panels
	}
	m.say(fmt.Sprintf("Panel closed: %d left.", m.paneCount()))
}

// tabShownElsewhere: another panel than n shows t.
func (m *Model) tabShownElsewhere(t *tab, n *paneNode) bool {
	for _, l := range m.panes.root.leaves() {
		if l != n && l.tab == t {
			return true
		}
	}
	return false
}

// paneToward is the panel next to the one with the keys in direction d
// ("left", "right", "up", "down"): the nearest whose side faces it.
func (m *Model) paneToward(d string) *paneNode {
	rects := m.paneRects()
	f := rects[m.panes.focus]
	var best *paneNode
	bestDist, bestOver := 1<<30, -1
	for n, r := range rects {
		if n == m.panes.focus {
			continue
		}
		var dist, over int
		switch d {
		case "left":
			dist, over = f.x-(r.x+r.w), overlap(f.y, f.h, r.y, r.h)
		case "right":
			dist, over = r.x-(f.x+f.w), overlap(f.y, f.h, r.y, r.h)
		case "up":
			dist, over = f.y-(r.y+r.h), overlap(f.x, f.w, r.x, r.w)
		case "down":
			dist, over = r.y-(f.y+f.h), overlap(f.x, f.w, r.x, r.w)
		}
		if dist < 0 || over <= 0 {
			continue
		}
		if dist < bestDist || dist == bestDist && over > bestOver {
			best, bestDist, bestOver = n, dist, over
		}
	}
	return best
}

func overlap(a, al, b, bl int) int { return min(a+al, b+bl) - max(a, b) }

// resizePane moves the edge of the panel with the keys in direction d: the
// nearest split the right way round moves its line that way.
func (m *Model) resizePane(d string) {
	side := d == "left" || d == "right"
	for n := m.panes.focus.parent; n != nil; n = n.parent {
		if n.side != side {
			continue
		}
		step := 0.05
		if d == "left" || d == "up" {
			step = -step
		}
		n.ratio = min(max(n.ratio+step, 0.1), 0.9)
		return
	}
	way := "side by side"
	if !side {
		way = "one above the other"
	}
	m.say("No panels " + way + " here to resize. Up and Down, or Left and Right, may.")
}

// grabMove swaps the panel with the keys with the one in direction d; the
// keys stay with it.
func (m *Model) grabMove(d string) {
	o := m.paneToward(d)
	if o == nil {
		m.say("No panel that way.")
		return
	}
	f := m.panes.focus
	f.tab, o.tab = o.tab, f.tab
	m.panes.focus = o
}

// ---- keys --------------------------------------------------------------------------------

// paneKey handles AltGr+P and the keys after it. done is false when the
// key is not a panel key (a mode it ended still lets the key through).
func (m *Model) paneKey(k tea.Key) (tea.Cmd, bool) {
	if m.mode != 0 || m.help || m.prompt != pNone || m.picker != nil || m.modesOpen || m.themeOpen ||
		m.learn != nil || m.tabMode || m.sessionOpen || (m.treeFocus && m.showTree && m.tree != nil) {
		return nil, false
	}
	altP := k.Text == "þ" || m.altGr.down && k.Code == 'p' && k.Mod == 0
	grabP := k.Text == "Þ" || m.altGr.down && (k.Code == 'p' || k.Code == 'P') && k.Mod == tea.ModShift
	p := m.panes
	mode := ""
	if p != nil {
		mode = p.mode
		if idle := time.Since(p.at); mode == "move" && idle > paneMoveIdle || (mode == "wait" || mode == "resize") && idle > paneWaitIdle {
			p.mode, mode = "", ""
		}
	}
	arrow := map[rune]string{tea.KeyLeft: "left", tea.KeyRight: "right", tea.KeyUp: "up", tea.KeyDown: "down"}[k.Code]
	if k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModShift) != 0 {
		arrow = ""
	}
	letter := rune(0)
	if k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		letter = k.Code
		if r := []rune(k.Text); len(r) == 1 {
			switch r[0] { // AltGr still held: the letters it types on a UK keyboard
			case '”':
				letter = 'n'
			case '@':
				letter = 'q'
			case '¶':
				letter = 'r'
			}
		}
	}
	setMode := func(s string) {
		if m.panes == nil {
			return
		}
		m.panes.mode, m.panes.at = s, time.Now()
	}
	switch {
	case grabP:
		if mode == "grab" {
			setMode("")
			m.say("Panel left here.")
			return nil, true
		}
		if !m.panesOn() {
			m.say("Only one panel to grab. AltGr+P, then N makes another.")
			return nil, true
		}
		setMode("grab")
		m.say("Panel grabbed: the arrows move it. P leaves it there.")
		return nil, true
	case altP && mode == "":
		if m.panes == nil {
			leaf := &paneNode{tab: m.tabs[m.cur]}
			m.panes = &paneSet{root: leaf, focus: leaf}
		}
		setMode("wait")
		m.say("Panels: N new · Q close · arrows go to a panel · R resize · AltGr+Shift+P grabs · P done.")
		return paneTickCmd(), true
	case mode == "":
		return nil, false
	}
	// a panel mode is on
	if altP || letter == 'p' || k.Code == tea.KeyEscape || k.Code == tea.KeyEnter {
		if mode == "grab" {
			m.say("Panel left here.")
		} else {
			m.msg = ""
		}
		setMode("")
		m.dropLonePane()
		return nil, true
	}
	switch mode {
	case "wait":
		switch {
		case letter == 'n':
			setMode("")
			m.newPane()
			return nil, true
		case letter == 'q':
			setMode("")
			m.closePane()
			return nil, true
		case letter == 'r':
			if !m.panesOn() {
				setMode("")
				m.say("Only one panel: nothing to resize. AltGr+P, then N makes another.")
				return nil, true
			}
			setMode("resize")
			m.say("Resize: the arrows move this panel's edge. P when done.")
			return nil, true // the tick from AltGr+P goes on while a mode is on
		case arrow != "":
			setMode("move")
			m.paneGo(arrow)
			return nil, true
		}
	case "move":
		if arrow != "" {
			setMode("move")
			m.paneGo(arrow)
			return nil, true
		}
	case "resize":
		if arrow != "" {
			setMode("resize")
			m.resizePane(arrow)
			m.ensureVisible()
			return nil, true
		}
	case "grab":
		if arrow != "" {
			setMode("grab")
			m.grabMove(arrow)
			return nil, true
		}
		return nil, true // grabbed: other keys wait until P leaves it
	}
	// any other key ends the mode and does what it always does
	setMode("")
	m.dropLonePane()
	return nil, false
}

// paneGo gives the keys to the panel in direction d.
func (m *Model) paneGo(d string) {
	if !m.panesOn() {
		m.say("Only one panel. AltGr+P, then N makes another.")
		return
	}
	if o := m.paneToward(d); o != nil {
		m.focusPane(o)
		m.msg = ""
	} else {
		m.say("No panel that way.")
	}
}

// dropLonePane forgets a panel set with one panel (AltGr+P, then nothing).
func (m *Model) dropLonePane() {
	if m.panes != nil && m.panes.root != nil && m.panes.root.tab != nil && m.panes.mode == "" {
		m.panes = nil
	}
}

// paneTicked ends a mode whose keys were left alone, and keeps ticking
// while one is on.
func (m *Model) paneTicked() tea.Cmd {
	p := m.panes
	if p == nil || p.mode == "" || p.mode == "grab" {
		return nil
	}
	idle := time.Since(p.at)
	if p.mode == "move" && idle > paneMoveIdle || p.mode != "move" && idle > paneWaitIdle {
		p.mode = ""
		m.msg = ""
		m.dropLonePane()
		return nil
	}
	return paneTickCmd()
}

// paneClick gives the keys to the panel clicked in. It says whether the
// click was on a panel's header row (nothing else happens for it).
func (m *Model) paneClick(x, y int) bool {
	if !m.panesOn() {
		return false
	}
	for n, r := range m.paneRects() {
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			m.focusPane(n)
			return y == r.y
		}
	}
	return false
}

// ---- kept with the session ----------------------------------------------------------------

// panesText writes the panels down: "v50(t0,h40(t1,t2)) 2" (v: side by
// side, h: one above the other, the first part's share in %; tN: the Nth
// file tab; then which panel has the keys). "" with no panels.
func (m *Model) panesText() string {
	if !m.panesOn() && (m.panes == nil || m.panes.root == nil || m.panes.root.tab != nil) {
		return ""
	}
	m.syncPanes()
	index := map[*tab]int{}
	n := 0
	for _, t := range m.tabs {
		if b := t.buf; b.Path != "" && fileExists(b.Path) {
			index[t] = n
			n++
		}
	}
	var sb strings.Builder
	focus, at := 0, 0
	var write func(p *paneNode)
	write = func(p *paneNode) {
		if p.tab != nil {
			if p == m.panes.focus {
				focus = at
			}
			at++
			if i, ok := index[p.tab]; ok {
				fmt.Fprintf(&sb, "t%d", i)
			} else {
				sb.WriteString("t-")
			}
			return
		}
		way := "h"
		if p.side {
			way = "v"
		}
		fmt.Fprintf(&sb, "%s%d(", way, int(p.ratio*100+0.5))
		write(p.a)
		sb.WriteByte(',')
		write(p.b)
		sb.WriteByte(')')
	}
	write(m.panes.root)
	return fmt.Sprintf("%s %d", sb.String(), focus)
}

// panesFromText puts the panels back from panesText; paths are the file
// tabs in the order it counted them.
func (m *Model) panesFromText(s string, paths []string) {
	m.panes = nil
	spec, focusText, _ := strings.Cut(strings.TrimSpace(s), " ")
	if spec == "" || len(m.tabs) == 0 {
		return
	}
	tabOf := func(i int) *tab {
		if i >= 0 && i < len(paths) {
			if j := m.findTab(paths[i]); j >= 0 {
				return m.tabs[j]
			}
		}
		return m.tabs[m.cur]
	}
	pos := 0
	var read func(parent *paneNode) *paneNode
	read = func(parent *paneNode) *paneNode {
		if pos >= len(spec) {
			return nil
		}
		switch c := spec[pos]; c {
		case 't':
			pos++
			end := pos
			for end < len(spec) && (spec[end] == '-' || spec[end] >= '0' && spec[end] <= '9') {
				end++
			}
			i, err := strconv.Atoi(spec[pos:end])
			if err != nil {
				i = -1
			}
			pos = end
			return &paneNode{tab: tabOf(i), parent: parent}
		case 'v', 'h':
			pos++
			end := pos
			for end < len(spec) && spec[end] >= '0' && spec[end] <= '9' {
				end++
			}
			pct, _ := strconv.Atoi(spec[pos:end])
			pos = end
			if pos >= len(spec) || spec[pos] != '(' {
				return nil
			}
			pos++
			n := &paneNode{side: c == 'v', ratio: min(max(float64(pct)/100, 0.1), 0.9), parent: parent}
			n.a = read(n)
			if pos >= len(spec) || spec[pos] != ',' || n.a == nil {
				return nil
			}
			pos++
			n.b = read(n)
			if pos >= len(spec) || spec[pos] != ')' || n.b == nil {
				return nil
			}
			pos++
			return n
		}
		return nil
	}
	root := read(nil)
	if root == nil || root.tab != nil {
		return
	}
	leaves := root.leaves()
	f, _ := strconv.Atoi(focusText)
	focus := leaves[min(max(f, 0), len(leaves)-1)]
	m.panes = &paneSet{root: root, focus: focus}
	for i, t := range m.tabs {
		if t == focus.tab {
			m.storeTab()
			m.showTab(i)
		}
	}
}
