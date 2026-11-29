package main

// The palette: only the bricks that fit where the next line goes, grouped by what they're for, your own
// blocks first. Type words in the search and brick reads them (the language layer): the block it reads
// them as comes first. Click a brick to add it, or drag it to exactly where it should go.

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget/material"
)

type ItemBox struct {
	R    image.Rectangle
	Item Item
}

// clickTarget: where a clicked brick goes: the chosen slot, else after the chosen block (inside it if it
// holds others), else at the end.
func (a *App) clickTarget() *Slot {
	if a.target != nil {
		return a.target
	}
	blocks := a.prog.Blocks()
	for _, b := range blocks {
		if b.Row == a.sel {
			if b.Holds {
				return &Slot{Row: b.End + 1, Indent: a.prog.childIndent(blocks, b), Depth: b.Depth + 1, Label: "inside \"" + cut(b.Text, 24) + "\""}
			}
			return &Slot{Row: b.End + 1, Indent: b.Indent, Depth: b.Depth, Label: "after \"" + cut(b.Text, 24) + "\""}
		}
	}
	return &Slot{Row: len(a.prog.Lines), Label: "at the end"}
}

func (a *App) paletteItems() []Item {
	if a.book == nil {
		return nil
	}
	t := a.clickTarget()
	items := a.book.fits(t.Row, a.things, a.yours)
	q := strings.ToLower(strings.TrimSpace(a.search.Text()))
	if q == "" {
		return items
	}
	var read, words, parts []Item
	if a.suggest != nil && strings.EqualFold(str(a.suggest, "words"), a.search.Text()) {
		if line := str(a.suggest, "line"); line != "" {
			read = append(read, Item{Label: "→ " + line, Say: line, Brick: "typed", Group: "brick reads your words"})
		}
		for _, r := range list(a.suggest, "ranked") {
			name := str(obj(r), "brick")
			for _, it := range items {
				if it.Brick == name {
					it.Group = "brick reads your words"
					read = append(read, it)
					break
				}
			}
		}
	}
	for _, it := range items {
		l := strings.ToLower(it.Label)
		switch {
		case strings.HasPrefix(l, q+" ") || l == q || strings.Contains(l, " "+q):
			words = append(words, it)
		case strings.Contains(l, q):
			parts = append(parts, it)
		}
	}
	seen := map[string]bool{}
	var out []Item
	for _, it := range append(append(read, words...), parts...) {
		if !seen[it.Label] {
			seen[it.Label] = true
			out = append(out, it)
		}
	}
	return out
}

func (a *App) palette(gtx layout.Context, r image.Rectangle) {
	dp := gtx.Dp
	plate(gtx, r, true)
	stamped(gtx, a.th, image.Pt(r.Min.X+dp(24), r.Min.Y+dp(10)), 16, cStone, "PALETTE")
	t := a.clickTarget()
	_, tc := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return label(gtx, a.th, fSaira, 13, cOchre, "adds "+t.Label)
	})
	at(gtx, image.Pt(r.Min.X+dp(110), r.Min.Y+dp(14)), tc)

	// the search: a slot cut into the plate
	sr := image.Rect(r.Min.X+dp(16), r.Min.Y+dp(44), r.Max.X-dp(16), r.Min.Y+dp(80))
	fillRect(gtx, alpha(cSoot, 230), sr, dp(4))
	bevel(gtx, sr, dp(4), alpha(cIronLo, 255), alpha(cIronHi, 110))
	{
		stack := offsetPush(gtx, sr.Min.Add(image.Pt(dp(12), dp(8))))
		g := gtx
		g.Constraints = layout.Exact(image.Pt(sr.Dx()-dp(24), sr.Dy()-dp(12)))
		ed := material.Editor(a.th, &a.search, "words, or a brick's name …")
		ed.Font, ed.TextSize, ed.Color, ed.HintColor = fNoto, 15, cBone, cStone
		ed.Layout(g)
		stack.Pop()
	}

	list := image.Rect(r.Min.X+dp(12), sr.Max.Y+dp(12), r.Max.X-dp(12), r.Max.Y-dp(12))
	cl := pushClip(gtx, list)
	items := a.paletteItems()
	a.items = a.items[:0]
	y := list.Min.Y - a.paletteScroll
	group := ""
	for _, it := range items {
		if it.Group != group {
			group = it.Group
			y += dp(6)
			copperRail(gtx, list.Min.X+dp(4), list.Max.X-dp(4), y+dp(10))
			w := textWidth(gtx, a.th, fSairaBold, 13, strings.ToUpper(group)) + dp(16)
			lr := image.Rect(list.Min.X+dp(14), y, list.Min.X+dp(14)+w, y+dp(20))
			fillRect(gtx, mix(cIron, cSoot, 0.5), lr, dp(3))
			_, gc := measure(gtx, func(gtx layout.Context) layout.Dimensions {
				return label(gtx, a.th, fSairaBold, 13, groupColour(group), strings.ToUpper(group))
			})
			at(gtx, image.Pt(lr.Min.X+dp(8), y), gc)
			y += dp(28)
		}
		box := image.Rect(list.Min.X+dp(6), y, list.Max.X-dp(6), y+dp(32))
		a.items = append(a.items, ItemBox{R: box.Intersect(list), Item: it})
		a.drawChip(gtx, box, it)
		y += dp(38)
	}
	if len(items) == 0 {
		msg := "Asking brick for its book …"
		if a.book != nil {
			msg = "Nothing fits those words."
		}
		_, mc := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fNoto, 14, cStone, msg) })
		at(gtx, image.Pt(list.Min.X+dp(8), list.Min.Y+dp(8)), mc)
	}
	cl.Pop()
	if over := y + a.paletteScroll - list.Max.Y + dp(20); a.paletteScroll > max(0, over) {
		a.paletteScroll = max(0, over)
	}
	// only what's visible can be picked up
	visible := a.items[:0]
	for _, ib := range a.items {
		if !ib.R.Empty() {
			visible = append(visible, ib)
		}
	}
	a.items = visible
}

// drawChip: a brick in the palette, a small stamped tile of its group's metal.
func (a *App) drawChip(gtx layout.Context, r image.Rectangle, it Item) {
	dp := gtx.Dp
	metal := groupColour(it.Group)
	if it.Brick == "typed" {
		metal = cEmber
	}
	shadow(gtx, r, dp(4), 3)
	gradient(gtx, r, dp(4), mix(cIronHi, metal, 0.18), mix(cIron, cSoot, 0.35))
	fillRect(gtx, metal, image.Rect(r.Min.X, r.Min.Y, r.Min.X+dp(6), r.Max.Y), dp(2))
	bevel(gtx, r, dp(4), alpha(cIronHi, 160), alpha(cIronLo, 200))
	text := it.Label
	if it.Holds && !strings.HasSuffix(text, ":") {
		text += " (holds others)"
	}
	_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fNoto, 14, cBone, cut(text, 40)) })
	at(gtx, image.Pt(r.Min.X+dp(16), r.Min.Y+dp(6)), call)
}

// addItem: a brick lands at a slot: written at once when it has no holes left, else the inspector asks.
func (a *App) addItem(it Item, slot *Slot) {
	if slot == nil {
		slot = a.clickTarget()
	}
	holes := holesOf(it.Say, it.Preset)
	if it.Brick == "typed" || len(holes) == 0 {
		line := presetSay(it.Say, it.Preset)
		if it.Brick != "typed" {
			line, _ = fillSay(line, map[string]string{})
		}
		a.insertLine(slot, line)
		return
	}
	a.form = &Form{Title: "Add: " + it.Label, Say: it.Say, Holes: holes, Preset: it.Preset, Slot: slot, Row: -1, Indent: slot.Indent, Brick: it.Brick}
	a.fields = make([]widgetEditor, len(holes))
	for i, h := range holes {
		a.fields[i].SingleLine, a.fields[i].Submit = true, true
		if v := a.holeDefault(h, it.Brick); v != "" { // filled in already, and chosen: typing replaces it
			a.fields[i].SetText(v)
			a.fields[i].SetCaret(len([]rune(v)), 0)
		}
	}
	a.fieldFor = ""
	a.focusFirst = true
}

// holeDefault: a sensible value for a hole, so a brick works with no typing: its example ("400 by 300"),
// a fresh name ("button2"), the next free place on the window, or a plain word for what it asks.
func (a *App) holeDefault(hole, brick string) string {
	h := strings.ToLower(hole)
	called := func(kind string) []string {
		var out []string
		for _, t := range a.things {
			if t.Called != "" && !strings.HasPrefix(t.Called, "zz") && (a.book == nil || a.book.isA(t.Kind, kind)) {
				out = append(out, t.Called)
			}
		}
		return out
	}
	fresh := func(base string) string { // a name nothing has yet
		taken := map[string]bool{}
		for _, t := range a.things {
			taken[strings.ToLower(t.Called)] = true
		}
		if !taken[base] {
			return base
		}
		for n := 2; ; n++ {
			if name := fmt.Sprint(base, n); !taken[name] {
				return name
			}
		}
	}
	first := func(kind string, nth int) string {
		if c := called(kind); len(c) > nth {
			return c[nth]
		}
		return ""
	}
	switch {
	case strings.HasPrefix(h, "check"):
		return "" // a check names things of the program's own: left for you
	case h == "title":
		if brick == "game" {
			return "My Game"
		}
		return "My Window"
	case strings.HasPrefix(h, "x y"):
		st := readStage(a.prog.Lines) // the next free place: under the lowest thing, on the left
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
		return first("button", 0)
	case h == "element":
		return first("gui element", 0)
	case h == "canvas", h == "menu", h == "input box", h == "sprite":
		return first(h, 0)
	case h == "thing, like bullet":
		if v := first("pool", 0); v != "" {
			return v
		}
	case h == "other thing, like enemy":
		if v := first("pool", 1); v != "" {
			return v
		}
	case h == "kind":
		return first("pool", 0)
	case h == "name or list", h == "list", h == "list name":
		if v := first("list", 0); v != "" && h != "list name" {
			return v
		}
		if h == "list name" {
			return fresh("things")
		}
	}
	if i := strings.Index(hole, ", like "); i > 0 { // the brick's own example
		return hole[i+len(", like "):]
	}
	plain := map[string]string{"what to write": "hello", "the question": "What is your name?",
		"name for the answer": "answer", "how many": "3", "how much": "1", "number": "10", "timer name": "timer",
		"value": "0", "what to add": "1", "file": "notes.txt", "word": "apple", "other word": "fruit",
		"some words": "red apples are sweet", "colour": "", "words": "", "title": "My Window", "what": "hello",
		"name for each one": "item", "the block's words": "", "its name, like player moves": ""}
	if v, ok := plain[h]; ok {
		return v
	}
	if h == "name" || strings.HasSuffix(h, "name") {
		return fresh("score")
	}
	return ""
}

func (a *App) insertLine(slot *Slot, line string) {
	a.prog.Insert(slot.Row, slot.Indent+line)
	a.choose(slot.Row)
	a.say("Added: " + line)
	if strings.HasSuffix(line, ":") { // a loop, an 'if', an event: what comes next goes inside it
		blocks := a.prog.Blocks()
		for _, b := range blocks {
			if b.Row == slot.Row {
				a.target = &Slot{Row: b.End + 1, Indent: b.Indent + "  ", Depth: b.Depth + 1, Label: "inside \"" + cut(b.Text, 24) + "\""}
			}
		}
		a.say("Added: " + line + "  Now add what goes inside it.")
	}
}
