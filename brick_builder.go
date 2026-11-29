package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Brick's builder (Alt+B in brick mode, Alt+B again for the text): the program as
// blocks, and a tray of only the bricks that fit where the next block goes.
//
//	┌ Program ─────────────────────┐ ┌ Fits after "set x to 0" ┐
//	│ ▐ set score to 0              │ │ write                   │
//	│ ▐ repeat 3 times:             │ │ if                      │
//	│ │  ▐ add 1 to score           │ │ ── yours ──             │
//	│ └──                           │ │ greet {someone}         │
//	└──────────────────────────────┘ └─────────────────────────┘
//
// A block is a line of the program, and the lines indented under it are inside
// it. The builder writes the same English .txt the editor shows, so the text and
// the blocks always match (Ctrl+Z undoes a builder change too). The tray asks
// brick's book (brickbook.txt: what each brick needs, and how to say it) and the
// universe's map (the check: which line made each thing), so a brick that needs
// a list only shows after the line that makes one.

type brForm struct {
	title  string
	say    string   // the brick's words with holes: "write {what to write}[ in {colour}]"
	holes  []string // what each field asks
	values []string
	fresh  []bool // a field still showing its default: the first key typed replaces it
	field  int
	row    int    // the new line goes before this row ...
	indent string // ... with this indent
	edit   int    // E: the row whose words are being changed (-1: a new line)
	bundle bool   // G: the name of a new block made of the chosen ones
}

type brBuilder struct {
	on       bool
	row, end int // the chosen block's row, and the other end of a Shift+arrow choice (-1: none)
	tray     bool
	pick     int
	filter   string
	where    int // 0: after the chosen block, 1: inside it, 2: before it
	form     *brForm
	book     []any
	families map[string]any
	asked    bool
	suggest  map[string]any // what brick read the tray's typed words as (round 6: language.py)
	preview  *exec.Cmd      // the program's window, live beside the builder (round 4)
	hits      []brHit  // what's clickable where, from the last drawing (brick_builder_mouse.go)
	drag      *brDrag  // a block, tray brick or layout thing being carried
	drop      *brSlot  // where it would land
	endSlot   *brSlot  // the program's end
	layout    bool     // the Layout view: the window drawn in text, instead of the blocks
	selElem   string   // the thing chosen on the layout
	forElem   string   // the tray shows the actions for this thing
	lastClick time.Time
	lastRow   int
	geom      brGeom
	trayX     int
	shownV   int       // the text version the preview was built from, plus 1 (0: none)
	ruled    bool      // Hyprland was told how to place it
}

type brBlock struct {
	row, depth, end int // its line, how far in it is, the last line inside it
	text            string
	holds           bool // its line ends with ':': lines go inside it
	indent          string
}

var brHole = regexp.MustCompile(`\{([^}]*)\}`)
var brOptional = regexp.MustCompile(`\[([^\]]*)\]`)

// brBlocks reads the blocks from the text: every line that isn't blank or a note.
func (m *Model) brBlocks() []brBlock {
	var out []brBlock
	var widths []int
	for i, raw := range m.buf.Lines {
		line := string(raw)
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		w := len(strings.ReplaceAll(indent, "\t", "    "))
		for len(widths) > 0 && widths[len(widths)-1] >= w {
			widths = widths[:len(widths)-1]
		}
		out = append(out, brBlock{row: i, depth: len(widths), end: i, text: text, holds: strings.HasSuffix(text, ":"), indent: indent})
		widths = append(widths, w)
	}
	for i := range out {
		for j := i + 1; j < len(out) && out[j].depth > out[i].depth; j++ {
			out[i].end = out[j].row
		}
	}
	return out
}

func brBlockAt(blocks []brBlock, row int) int {
	at := 0
	for i, b := range blocks {
		if b.row <= row {
			at = i
		}
	}
	return at
}

// ---- where the next block goes, and what fits there ----

func (m *Model) brInsertAt() (row int, indent string, label string) {
	s := m.br()
	blocks := m.brBlocks()
	if len(blocks) == 0 {
		return len(m.buf.Lines), "", "the first block"
	}
	b := blocks[brBlockAt(blocks, s.bd.row)]
	switch {
	case s.bd.where == 1 && b.holds:
		indent = b.indent + "  "
		for _, c := range blocks {
			if c.row > b.row && c.row <= b.end && c.depth == b.depth+1 {
				indent = c.indent // its lines' own indent
				break
			}
		}
		return b.end + 1, indent, "inside: " + brCut(b.text, 18)
	case s.bd.where == 2:
		return b.row, b.indent, "before: " + brCut(b.text, 18)
	}
	return b.end + 1, b.indent, "after: " + brCut(b.text, 18)
}

type brTrayItem struct {
	label, say, brick string
	preset            map[string]string
}

// brFits: the bricks that fit before row: each of their needs is a thing on the
// map made by an earlier line (or there from the start), families counted.
func (m *Model) brFits(row int) []brTrayItem {
	s := m.br()
	things := list(s.watch, "things")
	isA := func(kind, wanted string) bool {
		for n := 0; kind != "" && n < 20; n++ {
			if kind == wanted {
				return true
			}
			kind = str(s.bd.families, kind)
		}
		return false
	}
	have := func(need string) bool {
		if need == "window" || need == "console" {
			return true // the world's defaults
		}
		for _, t := range things {
			o := obj(t)
			if l := int(num(o, "line")); (l == 0 || l <= row) && isA(str(o, "kind"), need) {
				return true
			}
		}
		return false
	}
	called := func(wanted string) []string { // the names of the things of a kind made before row
		var out []string
		for _, t := range things {
			o := obj(t)
			if l := int(num(o, "line")); l <= row && str(o, "called") != "" && isA(str(o, "kind"), wanted) &&
				!strings.HasPrefix(str(o, "called"), "zzbrickframe") {
				out = append(out, str(o, "called"))
			}
		}
		return out
	}
	var out []brTrayItem
	for _, e := range s.bd.book {
		o := obj(e)
		fits := true
		for _, n := range list(o, "needs") {
			ns, _ := n.(string)
			fits = fits && have(ns)
		}
		if !fits {
			continue
		}
		name, say := str(o, "name"), str(o, "say")
		expanded := false
		for hole, kind := range brNamedHoles { // "make a {kind}", "when {button} is clicked": one for each there is
			if !strings.Contains(say, "{"+hole+"}") {
				continue
			}
			for _, c := range called(kind) {
				preset := map[string]string{hole: c}
				out = append(out, brTrayItem{label: brLabel(brPreset(say, preset)), say: say, brick: name, preset: preset})
			}
			expanded = true
			break
		}
		if !expanded {
			out = append(out, brTrayItem{label: brLabel(say), say: say, brick: name})
		}
	}
	var yours []brTrayItem // your own blocks first: they're the ones you made for this
	for _, y := range list(s.watch, "yours") {
		ys, _ := y.(string)
		yours = append(yours, brTrayItem{label: brPlain(ys), say: ys, brick: "your word"})
	}
	out = append(yours, out...)
	if s.bd.forElem != "" { // a thing was clicked on the layout: its actions only
		var acts []brTrayItem
		for _, it := range out {
			for _, v := range it.preset {
				if v == s.bd.forElem {
					acts = append(acts, it)
				}
			}
		}
		out = acts
	}
	if f := strings.ToLower(s.bd.filter); f != "" {
		var read []brTrayItem // what brick read the words as: the brain's block, then the bricks they point at
		if s.bd.suggest != nil && strings.EqualFold(str(s.bd.suggest, "words"), s.bd.filter) {
			if line := str(s.bd.suggest, "line"); line != "" {
				read = append(read, brTrayItem{label: "↵ " + line, say: line, brick: "typed"})
			}
			for _, r := range list(s.bd.suggest, "ranked") {
				name := str(obj(r), "brick")
				for _, it := range out {
					if it.brick == name && it.brick != "your word" {
						read = append(read, it)
						break
					}
				}
			}
		}
		var words, parts []brTrayItem // "star": make a star before start
		for _, it := range out {
			label := strings.ToLower(it.label)
			switch {
			case strings.HasPrefix(label, f+" ") || label == f || strings.Contains(label, " "+f+" ") || strings.HasSuffix(label, " "+f):
				words = append(words, it)
			case strings.Contains(label, f):
				parts = append(parts, it)
			}
		}
		seen := map[string]bool{}
		out = nil
		for _, it := range append(append(read, words...), parts...) {
			if !seen[it.label] {
				seen[it.label] = true
				out = append(out, it)
			}
		}
	}
	return out
}

// brNamedHoles: holes the tray fills itself, one entry for each thing of that kind on the map.
var brNamedHoles = map[string]string{"kind": "pool", "button": "button", "canvas": "canvas", "input box": "input box",
	"menu": "menu", "element": "gui element", "sprite": "sprite"}

// brLabel: "write {what to write}[ in {colour}]" -> "write …" (the tray's name for it)
func brLabel(say string) string {
	say = brOptional.ReplaceAllString(say, "")
	say = brHole.ReplaceAllStringFunc(say, func(h string) string {
		if i := strings.Index(h, ", like "); i > 0 { // its example: "{element kind, like button}" -> "button…"
			return strings.TrimSuffix(h[i+len(", like "):], "}") + "…"
		}
		return "…"
	})
	return strings.Join(strings.Fields(say), " ")
}

// brPlain: "write {what to write}[ in {colour}]" -> "write what to write"
func brPlain(say string) string {
	say = brOptional.ReplaceAllString(say, "")
	say = brHole.ReplaceAllStringFunc(say, func(h string) string {
		name := strings.Trim(h, "{}")
		if i := strings.Index(name, ","); i > 0 {
			name = name[:i]
		}
		return name
	})
	return strings.Join(strings.Fields(say), " ")
}

func brCut(x string, n int) string {
	if utf8.RuneCountInString(x) > n {
		return string([]rune(x)[:n-1]) + "…"
	}
	return x
}

// ---- the keys ----

func (m *Model) builderKey(k, text string) (tea.Cmd, bool) {
	s := m.br()
	if k == "alt+b" {
		s.bd.on, s.bd.tray, s.bd.form = false, false, nil
		m.brPreviewStop()
		m.say("The text again. Alt+B: the blocks.")
		return nil, true
	}
	if s.bd.form != nil {
		return m.brFormKey(k, text), true
	}
	if s.bd.tray {
		return m.brTrayKey(k, text), true
	}
	if strings.HasPrefix(k, "ctrl+") || k == "alt+r" || k == "alt+c" || k == "f1" {
		return nil, false // save, undo, run, check ... as everywhere
	}
	blocks := m.brBlocks()
	at := 0
	if len(blocks) > 0 {
		at = brBlockAt(blocks, s.bd.row)
	}
	move := func(to int) {
		if len(blocks) > 0 {
			s.bd.row = blocks[max(0, min(to, len(blocks)-1))].row
		}
	}
	switch k {
	case "up":
		s.bd.end = -1
		move(at - 1)
	case "down":
		s.bd.end = -1
		move(at + 1)
	case "shift+up", "shift+down":
		if s.bd.end < 0 {
			s.bd.end = s.bd.row
		}
		if k == "shift+up" {
			move(at - 1)
		} else {
			move(at + 1)
		}
	case "home":
		move(0)
	case "end":
		move(len(blocks) - 1)
	case "enter":
		m.brOpenTray("")
	case "e", "E":
		if len(blocks) == 0 {
			return nil, true
		}
		b := blocks[at]
		s.bd.form = &brForm{title: "Change the words of this block", say: "{the block's words}", holes: []string{"the block's words"},
			values: []string{b.text}, row: b.row, indent: b.indent, edit: b.row}
	case "delete", "backspace":
		return m.brDelete(), true
	case "g", "G":
		m.brBundleAsk()
	case "esc":
		s.bd.end = -1
	default:
		if r, _ := utf8.DecodeRuneInString(text); text != "" && unicode.IsLetter(r) {
			m.brOpenTray(text) // typing a letter opens the tray, picking by those letters
		}
	}
	return nil, true
}

func (m *Model) brOpenTray(filter string) {
	s := m.br()
	s.bd.tray, s.bd.pick, s.bd.filter = true, 0, filter
	blocks := m.brBlocks()
	s.bd.where = 0
	if len(blocks) > 0 && blocks[brBlockAt(blocks, s.bd.row)].holds {
		s.bd.where = 1 // a loop, 'if' or new word: the next block goes inside it
	}
}

func (m *Model) brTrayKey(k, text string) tea.Cmd {
	s := m.br()
	row, indent, _ := m.brInsertAt()
	items := m.brFits(row)
	switch k {
	case "esc":
		s.bd.tray, s.bd.forElem = false, ""
	case "up":
		s.bd.pick = max(0, s.bd.pick-1)
	case "down":
		s.bd.pick = min(s.bd.pick+1, max(0, len(items)-1))
	case "tab":
		s.bd.where = (s.bd.where + 1) % 3
		blocks := m.brBlocks()
		if s.bd.where == 1 && (len(blocks) == 0 || !blocks[brBlockAt(blocks, s.bd.row)].holds) {
			s.bd.where = 2 // only a loop, 'if' or new word has an inside
		}
	case "backspace":
		if s.bd.filter != "" {
			_, n := utf8.DecodeLastRuneInString(s.bd.filter)
			s.bd.filter = s.bd.filter[:len(s.bd.filter)-n]
			s.bd.pick = 0
			return m.brSuggest()
		}
	case "enter":
		if len(items) == 0 {
			return nil
		}
		it := items[min(s.bd.pick, len(items)-1)]
		s.bd.tray, s.bd.forElem = false, ""
		f := &brForm{title: "Add " + it.label, say: it.say, row: row, indent: indent, edit: -1}
		for _, h := range brHole.FindAllStringSubmatch(it.say, -1) {
			if _, ok := it.preset[h[1]]; ok {
				continue
			}
			f.holes = append(f.holes, h[1])
		}
		f.values = make([]string, len(f.holes))
		f.fresh = make([]bool, len(f.holes))
		for i, h := range f.holes {
			f.values[i] = m.brHoleDefault(h, it.brick) // filled in: Enter, Enter … adds it as it stands
			f.fresh[i] = f.values[i] != ""
		}
		if len(f.holes) == 0 {
			return m.brFinish(f, it.preset)
		}
		s.bd.form = f
		s.bd.form.say = brPreset(it.say, it.preset)
	default:
		if text != "" && text != " " || text == " " && s.bd.filter != "" {
			s.bd.filter += text
			s.bd.pick = 0
			return m.brSuggest()
		}
	}
	return nil
}

// brSuggest asks brick what the tray's typed words mean, once there are a few letters (language.py).
func (m *Model) brSuggest() tea.Cmd {
	s := m.br()
	if len(strings.TrimSpace(s.bd.filter)) < 3 || s.busy["suggest"] {
		return nil // brickAnswer asks again for the newest words when the answer comes
	}
	return m.brickAsk("suggest", map[string]any{"words": s.bd.filter, "text": m.buf.Text(), "path": m.buf.Path})
}

func brPreset(say string, preset map[string]string) string {
	for h, v := range preset {
		say = strings.ReplaceAll(say, "{"+h+"}", v)
	}
	return say
}

func (m *Model) brFormKey(k, text string) tea.Cmd {
	s := m.br()
	f := s.bd.form
	switch k {
	case "esc":
		s.bd.form = nil
		m.say("Nothing added.")
	case "up", "shift+tab":
		f.field = max(0, f.field-1)
	case "down", "tab":
		f.field = min(f.field+1, len(f.holes)-1)
	case "backspace":
		if f.field < len(f.fresh) && f.fresh[f.field] {
			f.values[f.field], f.fresh[f.field] = "", false // the default goes at once
		} else if v := f.values[f.field]; v != "" {
			_, n := utf8.DecodeLastRuneInString(v)
			f.values[f.field] = v[:len(v)-n]
		}
	case "enter":
		if f.field < len(f.holes)-1 {
			f.field++
			return nil
		}
		return m.brFinish(f, nil)
	default:
		if text != "" {
			if f.field < len(f.fresh) && f.fresh[f.field] {
				f.values[f.field], f.fresh[f.field] = "", false // typing replaces the default
			}
			f.values[f.field] += text
		}
	}
	return nil
}

// brSay fills the brick's words: each hole with its field, a [part] only when its holes are filled.
func brSay(f *brForm) (string, string) {
	given := map[string]string{}
	for i, h := range f.holes {
		given[h] = strings.TrimSpace(f.values[i])
	}
	missing := ""
	say := brOptional.ReplaceAllStringFunc(f.say, func(part string) string {
		inner := strings.Trim(part, "[]")
		for _, h := range brHole.FindAllStringSubmatch(inner, -1) {
			if given[h[1]] == "" {
				return ""
			}
		}
		return inner
	})
	say = brHole.ReplaceAllStringFunc(say, func(h string) string {
		v := given[strings.Trim(h, "{}")]
		if v == "" && missing == "" {
			missing = strings.Trim(h, "{}")
		}
		return v
	})
	return strings.Join(strings.Fields(say), " "), missing
}

func (m *Model) brFinish(f *brForm, preset map[string]string) tea.Cmd {
	s := m.br()
	if preset != nil {
		f.say = brPreset(f.say, preset)
	}
	line, missing := brSay(f)
	if missing != "" {
		m.sayErr("Fill in: " + missing)
		return nil
	}
	s.bd.form = nil
	switch {
	case f.bundle:
		return m.brBundle(line)
	case f.edit >= 0:
		old := []rune(string(m.buf.Lines[f.edit]))
		m.buf.Change(Pos{f.edit, 0}, Pos{f.edit, len(old)}, f.indent+line, "")
		m.say("Changed.")
	default:
		m.brInsert(f.row, f.indent+line)
		s.bd.row = f.row
		m.say("Added: " + line)
	}
	return m.brickColour()
}

// brInsert puts a new line before row (at the end when row is past the last line).
func (m *Model) brInsert(row int, line string) {
	lines := m.buf.Lines
	switch {
	case len(lines) == 1 && len(lines[0]) == 0:
		m.buf.Change(Pos{0, 0}, Pos{0, 0}, line, "")
	case row < len(lines):
		m.buf.Change(Pos{row, 0}, Pos{row, 0}, line+"\n", "")
	default:
		last := len(lines) - 1
		if len(lines[last]) == 0 {
			m.buf.Change(Pos{last, 0}, Pos{last, 0}, line+"\n", "")
		} else {
			m.buf.Change(Pos{last, len(lines[last])}, Pos{last, len(lines[last])}, "\n"+line, "")
		}
	}
}

// brChosen: the first and last row of the chosen blocks (the lines inside them too).
func (m *Model) brChosen(blocks []brBlock) (int, int, []brBlock) {
	s := m.br()
	a, b := s.bd.row, s.bd.row
	if s.bd.end >= 0 {
		a, b = min(s.bd.row, s.bd.end), max(s.bd.row, s.bd.end)
	}
	var picked []brBlock
	first, last := -1, -1
	for _, bl := range blocks {
		if bl.row >= a && bl.row <= b {
			if first < 0 {
				first = bl.row
			}
			last = max(last, bl.end)
			picked = append(picked, bl)
		}
	}
	return first, last, picked
}

func (m *Model) brDelete() tea.Cmd {
	s := m.br()
	blocks := m.brBlocks()
	if len(blocks) == 0 {
		return nil
	}
	first, last, picked := m.brChosen(blocks)
	if first < 0 {
		return nil
	}
	lines := m.buf.Lines
	if last+1 < len(lines) {
		m.buf.Change(Pos{first, 0}, Pos{last + 1, 0}, "", "")
	} else if first > 0 {
		m.buf.Change(Pos{first - 1, len(lines[first-1])}, Pos{last, len(lines[last])}, "", "")
	} else {
		m.buf.Change(Pos{0, 0}, Pos{last, len(lines[last])}, "", "")
	}
	s.bd.end = -1
	s.bd.row = max(0, first-1)
	if len(picked) == 1 {
		m.say("Removed: " + picked[0].text)
	} else {
		m.say(fmt.Sprintf("Removed %d blocks.", len(picked)))
	}
	return m.brickColour()
}

// ---- bundles: several blocks become one block of your own ----

func (m *Model) brBundleAsk() {
	s := m.br()
	blocks := m.brBlocks()
	_, _, picked := m.brChosen(blocks)
	if len(picked) == 0 {
		return
	}
	for _, b := range picked {
		if b.holds || b.depth != picked[0].depth {
			m.sayErr("A bundle can't hold a loop, an 'if' or lines inside others yet: choose blocks side by side.")
			return
		}
	}
	s.bd.form = &brForm{title: fmt.Sprintf("Bundle %d blocks into a block of your own", len(picked)), say: "{its name, like player moves}",
		holes: []string{"its name, like player moves"}, values: []string{""}, edit: -1, bundle: true}
}

func (m *Model) brBundle(name string) tea.Cmd {
	s := m.br()
	name = strings.ToLower(strings.TrimSpace(name))
	if !regexp.MustCompile(`^[a-z][a-z ]*$`).MatchString(name) {
		m.sayErr("A block's name is plain words, like: player moves")
		return nil
	}
	blocks := m.brBlocks()
	first, last, picked := m.brChosen(blocks)
	def := []string{"to " + name + " means:"}
	for _, b := range picked {
		def = append(def, "  "+b.text)
	}
	top := 0 // after the notes at the top of the file
	for top < len(m.buf.Lines) && strings.HasPrefix(strings.TrimSpace(string(m.buf.Lines[top])), "#") {
		top++
	}
	m.buf.Group(func() {
		lines := m.buf.Lines
		m.buf.Change(Pos{first, 0}, Pos{last, len(lines[last])}, picked[0].indent+name, "")
		m.buf.Change(Pos{top, 0}, Pos{top, 0}, strings.Join(def, "\n")+"\n\n", "")
	})
	s.bd.end = -1
	s.bd.row = first + len(def) + 1
	m.say("Your new block \"" + name + "\" is in the tray now, under yours. Once it runs, brick keeps it in this folder's mywords.txt.")
	return m.brickColour()
}

// ---- drawing ----

func (m *Model) builderRows(h int) []string {
	s := m.br()
	w := m.width
	text := st(cText, cBG)
	dim := st(cDim, cBG)
	hot := st(cEmber, cBG).Bold(true)
	bad := st(cError, cBG).Bold(true)
	chosen := st(cBG, cEmber).Bold(true)
	trayW := min(34, max(20, w/3))
	progW := w - trayW - 1
	s.bd.hits = s.bd.hits[:0]
	toolbar := m.brToolbar(w) // row 0: the toolbar; the boxes under it
	h--
	blocks := m.brBlocks()
	at := 0
	if len(blocks) > 0 {
		at = brBlockAt(blocks, s.bd.row)
		s.bd.row = blocks[at].row
	}
	a, b := s.bd.row, s.bd.row
	if s.bd.end >= 0 {
		a, b = min(s.bd.row, s.bd.end), max(s.bd.row, s.bd.end)
	}
	problems := map[int]string{}
	for _, l := range list(s.watch, "lines") {
		o := obj(l)
		if p := str(o, "problem"); p != "" {
			problems[int(num(o, "number"))-1] = p
		}
	}
	bricks := obj(s.watch["bricks"])
	fresh := s.watch != nil && s.checkedV == m.buf.Version()

	// the program: one row per block, and a closing row under a block that holds others
	type prow struct {
		s     string
		block int
		slot  brSlot // what lands here: before this block / at the end of the one closing here
	}
	var rows []prow
	var open []brBlock
	childIndent := func(o brBlock) string {
		for _, c := range blocks {
			if c.row > o.row && c.row <= o.end && c.depth == o.depth+1 {
				return c.indent
			}
		}
		return o.indent + "  "
	}
	closeTo := func(depth int) {
		for len(open) > 0 && open[len(open)-1].depth >= depth {
			o := open[len(open)-1]
			open = open[:len(open)-1]
			rows = append(rows, prow{dim.Render(" " + strings.Repeat("│  ", o.depth) + "└──"), -1,
				brSlot{o.end + 1, childIndent(o), "inside \"" + brCut(o.text, 20) + "\""}})
		}
	}
	for i, bl := range blocks {
		closeTo(bl.depth)
		guide := dim.Render(" " + strings.Repeat("│  ", bl.depth))
		mark := hot.Render("▐ ")
		note := ""
		if p, ok := problems[bl.row]; ok && fresh {
			mark = bad.Render("✗ ")
			note = p
		} else if names := list(bricks, fmt.Sprint(bl.row+1)); len(names) > 0 && fresh {
			var ns []string
			for _, n := range names {
				x, _ := n.(string)
				ns = append(ns, x)
			}
			note = strings.Join(ns, " · ")
		}
		room := progW - 4 - bl.depth*3 - 2
		words := brCut(bl.text, max(8, room*2/3))
		line := guide + mark
		if bl.row >= a && bl.row <= b && s.bd.form == nil {
			line += chosen.Render(" " + words + " ")
		} else {
			line += text.Render(words)
		}
		if note != "" {
			left := room - lipgloss.Width(words) - 3
			if left > 6 {
				style := dim
				if _, ok := problems[bl.row]; ok {
					style = st(cError, cBG)
				}
				line += "  " + style.Render(brCut(note, left))
			}
		}
		rows = append(rows, prow{line, i, brSlot{bl.row, bl.indent, "before \"" + brCut(bl.text, 20) + "\""}})
		if bl.holds {
			open = append(open, bl)
		}
	}
	closeTo(0)
	end := brSlot{len(m.buf.Lines), "", "at the end"}
	if n := len(m.buf.Lines); n > 0 && len(m.buf.Lines[n-1]) == 0 {
		end.row = n - 1 // before the empty last line: the file keeps its last newline
	}
	s.bd.endSlot = &end
	if len(blocks) == 0 {
		rows = append(rows, prow{dim.Render(" No blocks yet. Enter (or a letter, or a click on + Add) opens the tray."), -1, end})
	}
	rows = append(rows, prow{"", -1, end}) // the place after everything
	for i := range rows { // where a dragged block or brick would land
		if d := s.bd.drop; d != nil && s.bd.drag != nil && rows[i].slot == *d {
			marker := hot.Render("➤ ") + st(cBG, cEmber).Render(" lands here: "+d.label+" ")
			if rows[i].s == "" {
				rows[i].s = marker
			} else {
				rows[i].s = marker + " " + rows[i].s
			}
		}
	}

	// the program box, scrolled to keep the chosen block in sight
	inner := h - 2
	pos := 0
	for i, r := range rows {
		if r.block == at {
			pos = i
		}
	}
	first := max(0, min(pos-inner/2, len(rows)-inner))
	var left []string
	left = append(left, brBoxTop("Program", progW, dim, hot))
	for i := first; i < first+inner; i++ {
		r := ""
		if i < len(rows) {
			r = rows[i].s
			kind := "slot"
			row := -1
			if rows[i].block >= 0 {
				kind, row = "block", blocks[rows[i].block].row
			}
			s.bd.hits = append(s.bd.hits, brHit{y: textTop + 2 + i - first, x0: 1, x1: progW - 1, kind: kind, row: row, slot: rows[i].slot})
		}
		left = append(left, dim.Render("│")+fit(r, progW-2, text)+dim.Render("│"))
	}
	left = append(left, dim.Render("└"+strings.Repeat("─", progW-2)+"┘"))
	if s.bd.layout { // the window drawn in text instead: the blocks' rows aren't on screen
		kept := s.bd.hits[:0]
		for _, hh := range s.bd.hits {
			if hh.kind != "block" && hh.kind != "slot" {
				kept = append(kept, hh)
			}
		}
		s.bd.hits = kept
		left = m.brLayoutBox(progW, h, textTop+1, 0)
	}

	// the tray, or the form
	s.bd.trayX = progW + 1
	right := m.builderSide(trayW, h, text, dim, hot, chosen)
	out := make([]string, h+1)
	out[0] = fit(toolbar, w, text)
	for i := 0; i < h; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i+1] = fit(l, progW, text) + " " + fit(r, trayW, text)
	}
	return out
}

func brBoxTop(title string, w int, dim, hot lipgloss.Style) string {
	t := " " + title + " "
	if lipgloss.Width(t) > w-4 {
		t = brCut(t, w-4)
	}
	return dim.Render("┌─") + hot.Render(t) + dim.Render(strings.Repeat("─", max(0, w-3-lipgloss.Width(t)))+"┐")
}

func (m *Model) builderSide(w, h int, text, dim, hot, chosen lipgloss.Style) []string {
	s := m.br()
	var title string
	var body []string
	switch {
	case s.bd.form != nil:
		f := s.bd.form
		title = f.title
		for i, hole := range f.holes {
			body = append(body, dim.Render(" "+brCut(hole, w-3)))
			v := f.values[i]
			if i == f.field && i < len(f.fresh) && f.fresh[i] {
				body = append(body, " "+st(cBG, cDim).Render(" "+brCut(v, w-6)+" ")+dim.Render(" type to replace"))
			} else if i == f.field {
				body = append(body, " "+chosen.Render(" "+brCut(v, w-6)+"▏"))
			} else {
				body = append(body, " "+text.Render(" "+brCut(v, w-5)))
			}
		}
		line, _ := brSay(f)
		body = append(body, "", dim.Render(" It writes:"), " "+hot.Render(brCut(line, w-3)))
		body = append(body, "", dim.Render(" Enter next / add · ↑↓ field"), dim.Render(" Esc nothing"))
	case s.bd.tray:
		row, _, where := m.brInsertAt()
		title = "Fits " + where
		items := m.brFits(row)
		if s.bd.filter != "" {
			body = append(body, dim.Render(" letters: ")+hot.Render(s.bd.filter))
		}
		var lines []string
		var lineItem []int // the item each line shows (-1: a heading)
		pickedAt := 0
		group := ""
		for i, it := range items {
			g := "bricks"
			if it.brick == "your word" {
				g = "yours"
			}
			if it.brick == "typed" {
				g = "brick reads your words"
			}
			if g != group && (s.bd.filter == "" || g != "bricks" || group != "") {
				group = g
				lines = append(lines, dim.Render(" ── "+g+" ──"))
				lineItem = append(lineItem, -1)
			}
			label := brCut(it.label, w-4)
			if i == min(s.bd.pick, len(items)-1) {
				pickedAt = len(lines)
				lines = append(lines, " "+chosen.Render(" "+label+" "))
			} else {
				lines = append(lines, " "+text.Render(" "+label))
			}
			lineItem = append(lineItem, i)
		}
		if len(items) == 0 {
			lines = append(lines, dim.Render(" Nothing fits those letters."))
		}
		room := h - 5 - len(body) // keep the picked one in sight, and say when there's more
		first := 0
		if pickedAt >= room {
			first = min(pickedAt-room+2, len(lines)-room)
		}
		if first > 0 {
			lines[first], lineItem[first] = dim.Render(" ▲ more above"), -1
		}
		if len(lines)-first > room {
			lines, lineItem = lines[:first+room], lineItem[:first+room]
			lines[len(lines)-1], lineItem[len(lines)-1] = dim.Render(" ▼ more below"), -1
		}
		for k := first; k < len(lines); k++ { // each brick shown can be clicked or dragged
			if lineItem[k] >= 0 {
				s.bd.hits = append(s.bd.hits, brHit{y: textTop + 2 + len(body) + k - first, x0: s.bd.trayX + 1,
					x1: s.bd.trayX + w - 1, kind: "item", item: lineItem[k]})
			}
		}
		body = append(body, lines[first:]...)
		body = append(body, "", dim.Render(" ↑↓ pick · Enter add"), dim.Render(" Tab where · Esc close"))
	default:
		title = "Keys"
		book := 0
		if s.bd.asked {
			book = len(s.bd.book)
		}
		body = []string{
			text.Render(" ↑↓ ") + dim.Render("pick a block"),
			text.Render(" Enter ") + dim.Render("add a block"),
			text.Render(" E ") + dim.Render("change its words"),
			text.Render(" Del ") + dim.Render("remove it"),
			text.Render(" Shift+↑↓ ") + dim.Render("choose several"),
			text.Render(" G ") + dim.Render("bundle them into"),
			dim.Render("   a block of your own"),
			text.Render(" Alt+R ") + dim.Render("run · ") + text.Render("Ctrl+Z ") + dim.Render("undo"),
			text.Render(" Alt+B ") + dim.Render("the text"),
			"",
			dim.Render(fmt.Sprintf(" %d bricks in the book", book)),
		}
	}
	out := []string{brBoxTop(title, w, dim, hot)}
	for i := 0; i < h-2; i++ {
		r := ""
		if i < len(body) {
			r = body[i]
		}
		out = append(out, dim.Render("│")+fit(r, w-2, text)+dim.Render("│"))
	}
	return append(out, dim.Render("└"+strings.Repeat("─", w-2)+"┘"))
}

// builderToggle: Alt+B in brick mode. The book is asked for once.
func (m *Model) builderToggle() tea.Cmd {
	s := m.br()
	s.bd.on = true
	s.bd.end = -1
	s.bd.row = m.buf.Cursor.Row
	m.say("The blocks. Enter adds one, Alt+B the text again.")
	live := m.brPreviewWanted(s.watch) // the latest check may already have the window to show
	if !s.bd.asked {
		s.bd.asked = true
		return tea.Batch(m.brickAsk("book", nil), m.brickColour(), live)
	}
	return tea.Batch(m.brickColour(), live)
}

func (m *Model) builderBook(d map[string]any) {
	s := m.br()
	s.bd.book = list(d, "bricks")
	s.bd.families = obj(d["families"])
}

// ---- the live window: a program with a window runs beside the builder ----
//
// Every check that builds (while the builder is open) and makes a window asks
// brick for the preview build: the same program with a text border round its
// window (+--[ title ]--, | down the sides). It replaces the window shown
// before, so the window follows every block you drop. It floats beside sy
// without taking the keys (a Hyprland rule for the app id brick-preview), and
// closes when the builder does (or sy quits).

const brPreviewRule = `hl.window_rule({ name = "brick-preview", match = { class = "^brick-preview$" }, float = true, no_initial_focus = true, move = "monitor_w-window_w-40 monitor_h-window_h-70" })`

// brPreviewWanted: after a check, should the live window be built again (or closed)?
func (m *Model) brPreviewWanted(d map[string]any) tea.Cmd {
	s := m.br()
	if !s.bd.on || s.checkedV != m.buf.Version() {
		return nil
	}
	if !yes(d, "window") {
		m.brPreviewStop()
		return nil
	}
	if !yes(d, "ok") || s.bd.shownV == s.checkedV+1 {
		return nil // it doesn't build: the window shows the last one that did
	}
	s.bd.shownV = s.checkedV + 1 // +1: an untouched file is version 0, and 0 means nothing is shown
	return m.brickAsk("preview", map[string]any{"text": m.buf.Text(), "path": m.buf.Path})
}

func (m *Model) brPreviewRun(program string) {
	s := m.br()
	if !s.bd.on || program == "" {
		return
	}
	m.brPreviewStop()
	if !s.bd.ruled && os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		s.bd.ruled = true
		_ = exec.Command("hyprctl", "eval", brPreviewRule).Run()
	}
	cmd := exec.Command(program)
	if m.buf.Path != "" {
		cmd.Dir = filepath.Dir(m.buf.Path)
	}
	cmd.Env = append(os.Environ(), "BRICK_APP_ID=brick-preview")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // its own group: stopped as one (brPreviewStop, and at quit)
	if err := cmd.Start(); err != nil {
		m.sayErr("The live window couldn't start: " + err.Error())
		brPreviewLog("couldn't start " + program + ": " + err.Error())
		return
	}
	s.bd.preview = cmd
	brPreviewNow = cmd.Process
	brPreviewLog(fmt.Sprintf("started %s (pid %d)", program, cmd.Process.Pid))
	go func() { // never left a zombie, and an early end is written down
		started := time.Now()
		err := cmd.Wait()
		brPreviewLog(fmt.Sprintf("pid %d ended after %s: %v", cmd.Process.Pid, time.Since(started).Round(time.Millisecond), err))
	}()
}

// brPreviewNow: the live window's process, for sy's quit (main.go) to close it too.
var brPreviewNow *os.Process

// brPreviewQuit: sy is closing: the live window goes with it.
func brPreviewQuit() {
	if brPreviewNow != nil {
		_ = syscall.Kill(-brPreviewNow.Pid, syscall.SIGTERM)
	}
}

// brPreviewLog notes what the live window did, in ~/.cache/sy-brick-preview.log (the last 200 lines).
func brPreviewLog(line string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	path := filepath.Join(home, ".cache", "sy-brick-preview.log")
	old, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(old), "\n"), "\n")
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	lines = append(lines, time.Now().Format("15:04:05 ")+line)
	_ = os.WriteFile(path, []byte(strings.TrimLeft(strings.Join(lines, "\n"), "\n")+"\n"), 0o644)
}

func (m *Model) brPreviewStop() {
	s := m.br()
	if s.bd.preview != nil && s.bd.preview.Process != nil {
		_ = syscall.Kill(-s.bd.preview.Process.Pid, syscall.SIGTERM) // its whole group
	}
	s.bd.preview, s.bd.shownV, brPreviewNow = nil, 0, nil
}

func brNewGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
