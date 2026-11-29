package main

// The program is brick's own English text file: the one true copy. The builder reads its blocks from
// the lines (indented lines are inside the line above them) and every change it makes is a change to
// the lines, so sy, the text and the builder always agree.

import (
	"os"
	"strings"
	"time"
)

type Block struct {
	Row, Depth, End int    // its line, how far in, the last line inside it
	Text, Indent    string // the words, and the spaces before them
	Holds           bool   // it ends with ':': lines go inside it
}

type Program struct {
	Path    string
	Lines   []string
	Version int
	undo    [][]string
	redo    [][]string
	saved   int
	loaded  time.Time
}

func loadProgram(path string) (*Program, error) {
	p := &Program{Path: path}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	p.Lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		p.Lines = nil
	}
	p.loaded = time.Now()
	return p, nil
}

func (p *Program) Text() string {
	if len(p.Lines) == 0 {
		return ""
	}
	return strings.Join(p.Lines, "\n") + "\n"
}

func (p *Program) Save() error {
	if p.Path == "" || p.saved == p.Version {
		return nil
	}
	err := os.WriteFile(p.Path, []byte(p.Text()), 0o644)
	if err == nil {
		p.saved = p.Version
		p.loaded = time.Now()
	}
	return err
}

// ChangedOnDisk: the file was changed by someone else (sy, an editor) since it was read or saved.
func (p *Program) ChangedOnDisk() bool {
	st, err := os.Stat(p.Path)
	return err == nil && st.ModTime().After(p.loaded.Add(200*time.Millisecond))
}

func (p *Program) Reload() {
	if q, err := loadProgram(p.Path); err == nil {
		p.change(func() { p.Lines = q.Lines })
		p.saved, p.loaded = p.Version, q.loaded
	}
}

// change runs one edit as one undo step.
func (p *Program) change(edit func()) {
	p.undo = append(p.undo, append([]string(nil), p.Lines...))
	if len(p.undo) > 500 {
		p.undo = p.undo[1:]
	}
	p.redo = nil
	edit()
	p.Version++
}

func (p *Program) Undo() bool {
	if len(p.undo) == 0 {
		return false
	}
	p.redo = append(p.redo, p.Lines)
	p.Lines = p.undo[len(p.undo)-1]
	p.undo = p.undo[:len(p.undo)-1]
	p.Version++
	return true
}

func (p *Program) Redo() bool {
	if len(p.redo) == 0 {
		return false
	}
	p.undo = append(p.undo, p.Lines)
	p.Lines = p.redo[len(p.redo)-1]
	p.redo = p.redo[:len(p.redo)-1]
	p.Version++
	return true
}

// Blocks: every line that isn't blank or a note.
func (p *Program) Blocks() []Block {
	var out []Block
	var widths []int
	for i, line := range p.Lines {
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		w := len(strings.ReplaceAll(indent, "\t", "    "))
		for len(widths) > 0 && widths[len(widths)-1] >= w {
			widths = widths[:len(widths)-1]
		}
		out = append(out, Block{Row: i, Depth: len(widths), End: i, Text: text, Indent: indent, Holds: strings.HasSuffix(text, ":")})
		widths = append(widths, w)
	}
	for i := range out {
		for j := i + 1; j < len(out) && out[j].Depth > out[i].Depth; j++ {
			out[i].End = out[j].Row
		}
	}
	return out
}

// childIndent: the indent of the lines inside block b (its first child's, else two more spaces).
func (p *Program) childIndent(blocks []Block, b Block) string {
	for _, c := range blocks {
		if c.Row > b.Row && c.Row <= b.End && c.Depth == b.Depth+1 {
			return c.Indent
		}
	}
	return b.Indent + "  "
}

// Insert puts line before row (row past the end: at the end).
func (p *Program) Insert(row int, line string) {
	p.change(func() { p.insert(row, []string{line}) })
}

func (p *Program) insert(row int, lines []string) {
	row = max(0, min(row, len(p.Lines)))
	out := append([]string(nil), p.Lines[:row]...)
	out = append(out, lines...)
	p.Lines = append(out, p.Lines[row:]...)
}

func (p *Program) Replace(row int, line string) {
	if row < 0 || row >= len(p.Lines) {
		return
	}
	p.change(func() { p.Lines[row] = line })
}

// Delete removes the lines first..last.
func (p *Program) Delete(first, last int) {
	if first < 0 || last >= len(p.Lines) || first > last {
		return
	}
	p.change(func() { p.Lines = append(append([]string(nil), p.Lines[:first]...), p.Lines[last+1:]...) })
}

// Move takes the lines first..last (a block and what's inside it) to before row `to`, with a new
// indent for its first line (the others keep theirs relative to it). False when it would go inside itself.
func (p *Program) Move(first, last, to int, indent string) bool {
	if to > first && to <= last {
		return false // into itself
	}
	old := p.Lines[first][:len(p.Lines[first])-len(strings.TrimLeft(p.Lines[first], " \t"))]
	moved := make([]string, 0, last-first+1)
	for _, l := range p.Lines[first : last+1] {
		if strings.TrimSpace(l) == "" {
			moved = append(moved, l)
			continue
		}
		moved = append(moved, indent+strings.TrimPrefix(l, old))
	}
	p.change(func() {
		rest := append(append([]string(nil), p.Lines[:first]...), p.Lines[last+1:]...)
		if to > last {
			to -= last - first + 1
		}
		p.Lines = rest
		p.insert(to, moved)
	})
	return true
}
