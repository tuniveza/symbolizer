package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"
)

// runeWidth is how many screen columns a letter takes. x is where it starts,
// so a tab can reach the next tab stop.
func runeWidth(r rune, x int) int {
	if r == '\t' {
		return tabWidth - x%tabWidth
	}
	if r < 0x300 {
		if r < 0x20 || r == 0x7f {
			return 1 // shown as a symbol
		}
		return 1
	}
	return max(runewidth.RuneWidth(r), 0)
}

func (m *Model) View() tea.View {
	var sb strings.Builder
	sb.Grow(m.width * m.height * 4)
	switch {
	case m.help:
		m.drawHelp(&sb)
	case m.picker != nil:
		m.drawPicker(&sb)
	case m.readBig() != "":
		m.readBigView(&sb) // the page in the middle of sy (C) or over all of it (F) (read.go)
	case m.diaryViewer():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		m.diaryRows(&sb)
		sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.statusBar(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case m.inManager():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		m.managerRows(&sb) // manager.go
		sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.managerStatus(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case m.inRead():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		m.readRows(&sb) // read.go
		sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.readStatus(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case m.inDesign():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.designTopBar(), textTop, m.width))
		sb.WriteByte('\n')
		m.designRows(&sb) // design.go
		sb.WriteString(paintRow(m.designToolbar(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.designStatus(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case m.inCodex():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.codexTopBar(), textTop, m.width))
		sb.WriteByte('\n')
		m.codexRows(&sb) // codex_draw.go
		sb.WriteString(paintRow(m.codexStrip(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.codexStatus(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case m.inDraw():
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.drawTopBar(), textTop, m.width))
		sb.WriteByte('\n')
		m.drawRows(&sb) // draw_paint.go
		sb.WriteString(paintRow(m.drawStrip(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.drawStatus(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	case !modes[m.mode].ready:
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		m.emptyModeRows(&sb)
		sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.statusBar(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	default:
		sb.WriteString(paintRow(m.topPanel(), 0, m.width))
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.tabBar(), 1, m.width))
		sb.WriteByte('\n')
		var rows []string
		if m.inBrick() && m.brick != nil && m.brick.bd.on {
			rows = m.builderRows(m.textHeight()) // the program as blocks (brick_builder.go)
		} else if m.stampTableOn() {
			rows = m.stampTableRows(m.textHeight()) // Stamper's table editor (stamp_table.go)
		} else if m.panesOn() {
			rows = m.withReadPanel(m.paneRows()) // the panels (panes.go)
		} else {
			var text strings.Builder
			m.drawText(&text)
			rows = m.withMargins(strings.Split(strings.TrimSuffix(text.String(), "\n"), "\n"))
			rows = m.withReadPanel(rows) // the reader beside the code (read_panel.go)
		}
		if m.mode == 0 {
			rows = m.withRunBox(rows)                // a program's window over the code (run_box.go)
			rows = append(rows, m.runPanelRows()...) // F5's build panel, under the code
		}
		for _, r := range rows {
			sb.WriteString(r)
			sb.WriteByte('\n')
		}
		if m.inBrick() {
			m.brickRows(&sb) // brick's panel (brick_mode.go)
		}
		if m.inStamp() {
			sb.WriteString(paintRow(m.stampBar(), m.height-3, m.width)) // Stamper's keys (stamp_bar.go)
		} else {
			sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
		}
		sb.WriteByte('\n')
		sb.WriteString(paintRow(m.statusBar(), m.height-2, m.width))
		sb.WriteByte('\n')
		sb.WriteString(m.bottomLine())
	}
	content := sb.String()
	if m.tabMode {
		content = m.overlayTabRows(content)
	}
	if m.modesOpen {
		content = m.overlay(content, m.modesBox())
	}
	if m.showTree && m.tree != nil && !m.help && m.picker == nil {
		content = m.overlay(content, m.fileManagerBox())
	}
	if m.themeOpen {
		content = m.overlay(content, m.themesBox())
	}
	if m.sessionOpen {
		content = m.overlay(content, m.sessionBox()) // AltGr+S (sessionbox.go)
	}
	if m.learn != nil {
		content = m.overlay(content, m.learnBox()) // learn.go
	}
	if !m.help && m.picker == nil && !m.modesOpen && !m.themeOpen && m.learn == nil && !m.tabMode && !m.diaryViewer() && !m.inDesign() && !m.inManager() && !m.inCodex() && !m.inDraw() && !m.inRead() && !(m.read != nil && m.read.panel && m.read.focus) && !(m.treeFocus && m.showTree) {
		content = m.overlaySuggest(content) // suggest.go
	}
	if m.micro.open && !m.help && m.picker == nil {
		content = m.overlayMicro(content) // micro.go
	}
	content = m.overlayPlate(content)
	if m.buildBar {
		content = strings.TrimSuffix(content, "\n") + "\n" + m.buildBarRow() // build_bar.go
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.inDesign() {
		v.MouseMode = tea.MouseModeAllMotion // the mouse moving with no button: what it is over (Space)
	}
	v.ReportFocus = true // the lock plate only shows in the window being typed in
	v.KeyboardEnhancements.ReportEventTypes = true
	// Every key as a code (with its text), so AltGr on its own can be seen.
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	v.BackgroundColor = hex(cBG)
	v.ForegroundColor = hex(cText)
	name := m.tabName(m.cur) + " — Symbolizer"
	v.WindowTitle = name
	if !m.help && m.picker == nil && !m.modesOpen && !m.themeOpen && m.learn == nil && !m.tabMode && modes[m.mode].ready && !m.diaryViewer() && !m.inDesign() && !m.inManager() && !m.inCodex() && !m.inDraw() && !m.inRead() && !(m.read != nil && m.read.panel && m.read.focus && m.mode == 0 && m.prompt == pNone) && !(m.treeFocus && m.showTree && m.prompt == pNone) {
		v.Cursor = m.cursor()
	}
	return v
}

func (m *Model) cursor() *tea.Cursor {
	if m.prompt == pConfirm || m.prompt == pReplaceAsk {
		return nil
	}
	if m.prompt == pNone && m.inBrick() && m.brick != nil && m.brick.bd.on {
		return nil // the builder marks its chosen block itself (brick_builder.go)
	}
	if m.prompt == pNone && m.stampTableOn() {
		return nil // the table editor marks its chosen cell itself (stamp_table.go)
	}
	if m.prompt != pNone {
		c := m.input.Cursor()
		if c == nil {
			return nil
		}
		c.Y = m.height - 1
		return c
	}
	b := m.buf
	cur := m.rowAt(b.Cursor.Row, b.Cursor.Col)
	y := -1
	top := m.textY()
	for i, v := range m.screenRows() {
		if v == cur {
			y = i + top
			break
		}
	}
	left, _, _ := m.zone()
	start := m.treeWidth() + left + m.gutterWidth()
	lr := m.rowsOf(cur.r)
	x := colToX(m.line(b.Cursor.Row), b.Cursor.Col) - lr.x[cur.k] - m.left + start + m.rowOffset(cur.r, cur.k)
	if m.wrap {
		x = min(x, start+m.textWidth()-1) // on spaces hanging past the edge
	}
	if y < top || y >= top+m.textHeight() || x < start || x >= start+m.textWidth() {
		return nil
	}
	c := tea.NewCursor(x, y)
	c.Shape = tea.CursorBar
	c.Blink = false
	c.Color = hex(cEmber)
	return c
}

// fit cuts or pads a styled string to exactly w columns.
func fit(s string, w int, pad lipgloss.Style) string {
	sw := lipgloss.Width(s)
	if sw > w {
		return lipgloss.NewStyle().MaxWidth(w).Render(s)
	}
	return s + pad.Render(strings.Repeat(" ", w-sw))
}

func (m *Model) statusBar() string {
	b := m.buf
	where := m.tabName(m.cur)
	if b.Draft {
		where = sessionText(b) // the tab shows the made-up file name
	}
	left := m.syBlock(cStatusBG) + stStatus.Render(" ") + stStatus.Render(where)
	syRight := stStatus.Render(" ") + m.syBlock(cStatusBG)
	state, short := "", ""
	switch {
	case m.saveErr != "":
		state = lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(cError)).Bold(true).Render("  ✗ not saved")
		short = state
	case b.Binary:
		state = lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(cWarning)).Bold(true).Render("  ⊘ not text · never saved")
		short = state
	case m.savePaused:
		state = lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(cWarning)).Bold(true).Render("  ⏸ saving paused")
		short = state
	case b.Draft:
		state = stStatusDim.Render("  ✓ kept as a session · Ctrl+S names it")
		short = stStatusDim.Render("  ✓")
	case b.Path != "":
		state = stStatusDim.Render("  ✓ saves by itself")
		short = stStatusDim.Render("  ✓")
	}

	var parts []string
	if s, e, ok := b.Selection(); ok {
		n := len([]rune(b.Get(s, e)))
		if e.Row > s.Row {
			parts = append(parts, fmt.Sprintf("%d letters, %d lines selected", n, e.Row-s.Row+1))
		} else {
			parts = append(parts, fmt.Sprintf("%d selected", n))
		}
	}
	parts = append(parts, m.hl.Name)
	parts = append(parts, fmt.Sprintf("Ln %d, Col %d", b.Cursor.Row+1, b.Cursor.Col+1))
	parts = append(parts, fmt.Sprintf("%d lines", len(b.Lines)))
	// On a narrow window, shorten in this order: the saving words, the build
	// number (first its time, then all of it), the line count, the language, the key mode word (its mark
	// stays). The cursor position always stays.
	full, small := m.keyModeSign(false), m.keyModeSign(true)
	withBuild, shortBuild := parts, parts
	if buildNumber != "" {
		withBuild = append(parts[:len(parts):len(parts)], buildNumber)
		// Short: just the commit, without the time it was built.
		shortBuild = append(parts[:len(parts):len(parts)], strings.Join(strings.Fields(buildNumber)[:2], " "))
	}
	tries := []struct {
		state string
		sign  string
		parts []string
	}{
		{state, full, withBuild}, {short, full, withBuild}, {short, full, shortBuild}, {short, full, parts}, {short, full, parts[:len(parts)-1]},
		{short, full, parts[len(parts)-2 : len(parts)-1]}, {short, small, parts[len(parts)-2 : len(parts)-1]},
	}
	// The build's name in the middle comes before the saving words and the
	// build's time (the owner asked, 12 Dec 2026): first look for the longest
	// layout that still leaves the name room; only then one without it.
	for _, needName := range []bool{true, false} {
		for _, t := range tries {
			l := left + t.state
			right := t.sign + m.lampSign() + stStatus.Render("  ") + stStatusDim.Render(strings.Join(t.parts, "  ·  ")) + syRight
			if gap := m.width - lipgloss.Width(l) - lipgloss.Width(right); gap >= 1 {
				mid, named := centreName(m.width, lipgloss.Width(l), gap)
				if m.buildBar { // the name has its own bar (build_bar.go)
					mid, named = stStatus.Render(strings.Repeat(" ", gap)), true
				}
				if named || !needName || buildName == "" {
					return l + mid + right
				}
			}
		}
	}
	signs := small
	return fit(left+short, m.width-lipgloss.Width(signs)-lipgloss.Width(syRight), stStatus) + signs + syRight
}

// centreName fills the gap between the status bar's two sides: the build's
// name (build.go) in the middle of the whole bar, or, when the sides cover
// the middle, in the middle of the room between them; with no room, spaces.
func centreName(width, leftW, gap int) (string, bool) {
	name := buildName
	if name != "" {
		// iconGap (modes.go) keeps each ◈ centred in its own cell, so the
		// gaps on both sides match: ·◈·Name·◈·
		name = iconGap + "◈" + iconGap + name + iconGap + "◈" + iconGap
	}
	nw := lipgloss.Width(name)
	at := (width-nw)/2 - leftW // where it starts, counted from the gap's start
	if at < 2 || at+nw > gap-2 {
		at = (gap - nw) / 2 // the middle is covered: the middle of the free room
	}
	if name == "" || at < 2 || at+nw > gap-2 {
		return stStatus.Render(strings.Repeat(" ", gap)), false
	}
	st := lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(buildGlowColour(time.Now())))
	return stStatus.Render(strings.Repeat(" ", at)) + st.Render(name) + stStatus.Render(strings.Repeat(" ", gap-at-nw)), true
}

// The build name glows softly (the owner asked, 12 Dec 2026): its colour
// rises from a dim accent to a slightly bright one and back, once every
// buildGlowPeriod, redrawn every buildGlowEvery.
const (
	buildGlowPeriod = 4 * time.Second
	buildGlowEvery  = 150 * time.Millisecond
	buildGlowSteps  = 16 // colours along the way (few, so they are made once)
)

type buildGlowTick struct{}

func buildGlowNext() tea.Cmd {
	if buildName == "" {
		return nil
	}
	return tea.Tick(buildGlowEvery, func(time.Time) tea.Msg { return buildGlowTick{} })
}

func buildGlowColour(now time.Time) string {
	phase := float64(now.UnixMilli()%buildGlowPeriod.Milliseconds()) / float64(buildGlowPeriod.Milliseconds())
	t := math.Round((1-math.Cos(2*math.Pi*phase))/2*buildGlowSteps) / buildGlowSteps
	lo := mixHex(cStatusBG, cAccent, 0.6)
	hi := mixHex(cAccent, "#ffffff", 0.2)
	return mixHex(lo, hi, t)
}

func (m *Model) bottomLine() string {
	switch m.prompt {
	case pNone:
		if m.msg == "" {
			return stMessage.Render(strings.Repeat(" ", m.width))
		}
		st := stMessage
		if m.msgErr {
			st = stError
		}
		if m.inDesign() { // Design mode centres all its text
			return centreBar(st.Render(m.msg), m.width, stMessage)
		}
		return fit(st.Render(" "+m.msg), m.width, stMessage)
	case pConfirm:
		if m.inDesign() {
			return centreBar(stPrompt.Render(m.confirmText), m.width, stMessage)
		}
		return fit(stPrompt.Render(" "+m.confirmText), m.width, stMessage)
	case pReplaceAsk:
		return fit(stPrompt.Render(" Replace this one?  y = yes   n = skip   a = all   Esc = stop"),
			m.width, stMessage)
	}
	in := m.input.View()
	if m.msg != "" {
		st := stStatusDim.Background(hex(cBG))
		if m.msgErr {
			st = stError
		}
		in = fit(in, max(m.width/2, lipgloss.Width(in)+2), stMessage) + st.Render(m.msg)
	}
	return fit(in, m.width, stMessage)
}

// ---- the text ----------------------------------------------------------------------

type cell struct {
	fg, bg                  string
	bold, italic, underline bool
}

func (m *Model) drawText(sb *strings.Builder) {
	b := m.buf
	gw := m.gutterWidth()
	fullTW := m.textWidth()
	selS, selE, hasSel := b.Selection()
	bracketA, bracketB, hasBracket := m.matchBracket()
	var q []rune
	var fold bool
	if m.showMatches && m.query != "" {
		q, fold = m.queryRunes()
	}
	fw := m.stampFrameW() // Stamper: frames round the stamped areas (stamp_look.go)
	numFmt := fmt.Sprintf(" %%%dd ", gw-2-fw)
	blankGutter := strings.Repeat(" ", gw-fw)

	for _, v := range m.screenRows() {
		tw := fullTW
		r := v.r
		if r >= len(b.Lines) {
			sb.WriteString(sgr(cGutterLine, cBG, false, false, false))
			sb.WriteString(blankGutter)
			sb.WriteString(strings.Repeat(" ", max(tw+2*fw, 0)))
			sb.WriteString(ansiReset)
			sb.WriteByte('\n')
			continue
		}
		line := b.Lines[r]
		lr := m.rowsOf(r)
		from, to, baseX := lr.start[v.k], m.rowEnd(lr, r, v.k), lr.x[v.k]
		lastRow := v.k == len(lr.start)-1
		isCur := r == b.Cursor.Row
		rowBG := cBG
		if isCur && !hasSel {
			rowBG = cCurrentLine
		}
		rowBG = m.glowBG(r, rowBG) // changed by another program a moment ago (reload.go)
		// line number
		if isCur {
			sb.WriteString(sgr(cCurrentNum, rowBG, true, false, false))
		} else {
			sb.WriteString(sgr(cLineNumber, cBG, false, false, false))
		}
		gut := blankGutter // a wrapped line carrying on
		if v.k == 0 {
			gut = fmt.Sprintf(numFmt, r+1)
		}
		sb.WriteString(gut)
		if fw > 0 {
			sb.WriteString(m.stampEdgeLeft(r, rowBG)) // the left of its frame (stamp_look.go)
		}
		if fw > 0 && v.k == 0 {
			if k, ok := stampMarker(line); ok {
				m.stampBand(sb, line, k, r, tw) // a stamp's line: the top of its frame (stamp_look.go)
				continue
			}
			if m.stampRole(r) == frBottom {
				m.stampBottom(sb, r, tw, rowBG) // the blank line under an area: the frame's bottom
				continue
			}
		}
		if off := m.rowOffset(r, v.k); off > 0 { // centred, or a wrapped row: space in front of it
			sb.WriteString(sgr(cText, rowBG, false, false, false))
			sb.WriteString(strings.Repeat(" ", off))
			tw -= off
		}

		// search matches on this line
		var matches [][2]int
		if q != nil {
			for c := indexRunes(line, q, 0, fold); c >= 0; c = indexRunes(line, q, c+len(q), fold) {
				matches = append(matches, [2]int{c, c + len(q)})
				if len(matches) > 500 {
					break
				}
			}
		}
		spans := m.hl.Line(r)
		si, mi := 0, 0
		x := 0
		last := ""
		// the dim unit hint, drawn inside the line at its column (ghost.go)
		ghostCol, ghost := -1, ""
		if isCur {
			if h, ok := m.showHint(); ok && h.Ghost != "" && h.End >= from && (h.End < to || h.End == to && lastRow) {
				ghostCol, ghost = h.End, h.Ghost
			}
		}
		putGhost := func() {
			if x < m.left {
				return
			}
			g := []rune(ghost)
			if room := m.left + tw - x; len(g) > room {
				g = g[:max(room, 0)]
			}
			sb.WriteString(sgr(cDim, rowBG, false, true, false))
			sb.WriteString(string(g))
			last = ""
			x += len(g)
		}
		for c := from; c < to && x < m.left+tw; c++ {
			if c == ghostCol {
				putGhost()
				if x >= m.left+tw {
					break
				}
			}
			ch := line[c]
			w := runeWidth(ch, baseX+x)
			// colour from the syntax
			for si < len(spans) && spans[si].To <= c {
				si++
			}
			st := syntaxStyles[sNormal]
			if si < len(spans) && spans[si].From <= c {
				st = syntaxStyles[spans[si].Style]
			}
			cl := cell{st.fg, rowBG, st.bold, st.italic, st.underline}
			for mi < len(matches) && matches[mi][1] <= c {
				mi++
			}
			p := Pos{r, c}
			inSel := hasSel && !p.Less(selS) && p.Less(selE)
			switch {
			case inSel:
				cl.bg, cl.fg = cSelection, cSelectedText
			case mi < len(matches) && matches[mi][0] <= c:
				cl.bg = cSearch
				if hasSel && selS.Row == r && selS.Col == matches[mi][0] {
					cl.bg = cSearchNow
				}
			case hasBracket && (p == bracketA || p == bracketB):
				cl.bg, cl.bold = cBracket, true
			}
			// what to draw
			glyph := string(ch)
			switch {
			case ch == '\t':
				glyph = strings.Repeat(" ", w)
			case ch < 0x20 || ch == 0x7f:
				glyph = "·"
				cl.fg = cLineNumber
			}
			if fw > 0 && !inSel {
				if g, ok := m.stampGlyph(r, c, line, &cl); ok { // table lines, a title's gold (stamp_look.go)
					glyph = g
				}
			}
			if x+w <= m.left {
				x += w
				continue
			}
			if x < m.left { // a wide letter cut by the left edge
				glyph = strings.Repeat(" ", x+w-m.left)
			}
			if x+w > m.left+tw { // cut by the right edge
				glyph = strings.Repeat(" ", m.left+tw-x)
			}
			code := sgr(cl.fg, cl.bg, cl.bold, cl.italic, cl.underline)
			if code != last {
				sb.WriteString(code)
				last = code
			}
			sb.WriteString(glyph)
			x += w
		}
		if ghostCol == to && x < m.left+tw {
			putGhost()
		}
		// selection reaching past the end of the line shows one cell
		used := max(x-m.left, 0)
		if used < tw && lastRow && hasSel && selS.Row <= r && r < selE.Row {
			if x >= m.left {
				sb.WriteString(sgr(cSelectedText, cSelection, false, false, false))
				sb.WriteByte(' ')
				used++
			}
		}
		if used < tw {
			sb.WriteString(sgr(cText, rowBG, false, false, false))
			sb.WriteString(strings.Repeat(" ", tw-used))
		}
		if fw > 0 {
			sb.WriteString(m.stampEdgeRight(r, rowBG)) // the right of its frame (stamp_look.go)
		}
		sb.WriteString(ansiReset)
		sb.WriteByte('\n')
	}
}

const ansiReset = "\x1b[m"

var pairs = map[rune]rune{'(': ')', '[': ']', '{': '}', ')': '(', ']': '[', '}': '{'}

// matchBracket finds the bracket that pairs with the one at (or just before)
// the cursor. It looks at most 20 000 lines away.
func (m *Model) matchBracket() (Pos, Pos, bool) {
	b := m.buf
	l := b.Lines[b.Cursor.Row]
	c := b.Cursor.Col
	at := -1
	if c < len(l) && pairs[l[c]] != 0 {
		at = c
	} else if c > 0 && pairs[l[c-1]] != 0 {
		at = c - 1
	}
	if at < 0 {
		return Pos{}, Pos{}, false
	}
	open := l[at]
	close := pairs[open]
	dir := 1
	if open == ')' || open == ']' || open == '}' {
		dir = -1
	}
	depth := 0
	r, col := b.Cursor.Row, at
	for steps := 0; steps < 20000; {
		line := b.Lines[r]
		for col >= 0 && col < len(line) {
			switch line[col] {
			case open:
				depth++
			case close:
				depth--
				if depth == 0 {
					return Pos{b.Cursor.Row, at}, Pos{r, col}, true
				}
			}
			col += dir
		}
		r += dir
		steps++
		if r < 0 || r >= len(b.Lines) {
			break
		}
		if dir > 0 {
			col = 0
		} else {
			col = len(b.Lines[r]) - 1
		}
	}
	return Pos{}, Pos{}, false
}
