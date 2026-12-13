package main

// Files reload by themselves: when another program (git, a formatter, another
// editor, Claude) changes an open file, the new text comes in within a second.
// Only the lines that changed are replaced, and Ctrl+Z takes the outside
// change back. The cursor jumps to the change and the changed lines glow for
// a few seconds, fading out (owner asked, 11 Dec 2026: "each change updated
// in real time in sy when Claude is interacting with my code").
//
// If the text in Symbolizer has changes not yet saved, the file is not
// reloaded: saving pauses and asks instead (autosave.go), so nothing is lost.

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type diskTick struct{}

const diskEvery = 700 * time.Millisecond

func watchDisk() tea.Cmd {
	return tea.Tick(diskEvery, func(time.Time) tea.Msg { return diskTick{} })
}

// checkDisk reloads every open file another program changed.
func (m *Model) checkDisk() tea.Cmd {
	m.storeTab()
	glow := false
	for i, t := range m.tabs {
		if i == m.cur && (m.saving || m.saveWaiting) {
			continue // our own save is on its way: its time is not known yet
		}
		if !m.reloadBuffer(t.buf) {
			continue
		}
		glow = true
		b := t.buf
		ind := 0
		for ind < len(b.Lines[b.glowFrom]) && (b.Lines[b.glowFrom][ind] == ' ' || b.Lines[b.glowFrom][ind] == '\t') {
			ind++
		}
		b.Cursor, b.Anchor, b.WantCol = b.Clamp(Pos{b.glowFrom, ind}), nil, -1 // to the change
		where := "line " + itoa(b.glowFrom+1)
		if b.glowTo > b.glowFrom {
			where = "lines " + itoa(b.glowFrom+1) + "–" + itoa(b.glowTo+1)
		}
		if i == m.cur {
			if !m.wrap {
				m.top = max(0, b.glowFrom-m.textHeight()/3) // the change a third of the way down
			}
			m.ensureVisible()
			m.say("Another program changed this file (" + where + ", glowing). Ctrl+Z takes it back.")
		} else {
			m.say("Another program changed " + m.tabName(i) + " (" + where + "). The new text is in.")
		}
	}
	if glow {
		return glowTick()
	}
	return nil
}

// how long changed lines glow, and how strongly at first
const (
	glowFor    = 3 * time.Second
	glowStrong = 0.32
)

type glowTickMsg struct{}

func glowTick() tea.Cmd {
	return tea.Tick(50*time.Millisecond, func(time.Time) tea.Msg { return glowTickMsg{} })
}

// glowing: is anything still fading? (another tick, to draw it fading)
func (m *Model) glowing() bool {
	return m.buf != nil && !m.buf.glowAt.IsZero() && time.Since(m.buf.glowAt) < glowFor
}

// glowBG is row r's background while it glows after an outside change, else bg.
func (m *Model) glowBG(r int, bg string) string {
	b := m.buf
	if b.glowAt.IsZero() || r < b.glowFrom || r > b.glowTo {
		return bg
	}
	left := 1 - float64(time.Since(b.glowAt))/float64(glowFor)
	if left <= 0 {
		return bg
	}
	t := float64(int(glowStrong*left*50)) / 50 // in steps, so the colour cache stays small
	return mixHex(bg, cEmber, t)
}

// reloadBuffer puts the file's new text into b if it changed on disk and b
// has nothing unsaved. It says whether the text changed.
func (m *Model) reloadBuffer(b *Buffer) bool {
	if b == nil || b.Binary || b.Modified() || !b.ChangedOnDisk() {
		return false
	}
	info, err := os.Stat(b.Path)
	if err != nil || info.Size() > 64<<20 {
		return false
	}
	nb := NewBuffer()
	if err := nb.Load(b.Path); err != nil {
		return false
	}
	changed := b.replaceLines(nb.Lines)
	b.CRLF, b.FinalNewline = nb.CRLF, nb.FinalNewline
	b.MarkSaved(b.Version(), nb.ModTime)
	return changed
}

// replaceLines swaps in new text, changing only the lines between the first
// and last that differ, as one undo step. The cursor keeps its place.
func (b *Buffer) replaceLines(lines [][]rune) bool {
	old := b.Lines
	same := func(a, c []rune) bool { return string(a) == string(c) }
	p := 0
	for p < len(old) && p < len(lines) && same(old[p], lines[p]) {
		p++
	}
	s := 0
	for s < len(old)-p && s < len(lines)-p && same(old[len(old)-1-s], lines[len(lines)-1-s]) {
		s++
	}
	if p == len(old) && p == len(lines) {
		return false
	}
	mid := make([]string, 0, len(lines)-s-p)
	for _, l := range lines[p : len(lines)-s] {
		mid = append(mid, string(l))
	}
	text := strings.Join(mid, "\n")
	var start, end Pos
	switch {
	case s > 0: // whole lines p .. len(old)-s-1
		start, end = Pos{p, 0}, Pos{len(old) - s, 0}
		if len(mid) > 0 {
			text += "\n"
		}
	case p > 0: // from the end of line p-1 to the end of the file
		start = Pos{p - 1, len(old[p-1])}
		end = Pos{len(old) - 1, len(old[len(old)-1])}
		if len(mid) > 0 {
			text = "\n" + text
		}
	default:
		end = Pos{len(old) - 1, len(old[len(old)-1])}
	}
	b.glowFrom = min(p, max(len(lines)-1, 0))
	b.glowTo = max(b.glowFrom, len(lines)-s-1) // only lines taken out: the line where they were
	b.glowAt = time.Now()
	cur := b.Cursor
	delta := len(lines) - len(old)
	b.BreakUndo()
	b.Change(start, end, text, "")
	b.BreakUndo()
	if cur.Row >= len(old)-s && s > 0 {
		cur.Row += delta // below the change: moves with its line
	}
	b.Cursor, b.Anchor, b.WantCol = b.Clamp(cur), nil, -1
	return true
}
