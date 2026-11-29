package main

// The blocks: the program as stamped plates, one per line. A block that holds others (a loop, an 'if',
// an event, a game rule) is a bracket: its plate, a recess where its lines sit, and a cap under them.
// Between the plates are the slots a dragged block or brick can land in.

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
)

type Card struct {
	R     image.Rectangle
	Block Block
}

// Slot: a place a new or moved line can go: before row, with this indent. Y is where its bar is drawn.
type Slot struct {
	Row    int
	Indent string
	Depth  int
	Y      int
	X      int
	Label  string
}

// groupColour: each kind of brick has its own metal.
func groupColour(g string) color.NRGBA {
	switch g {
	case "Window":
		return cPatina
	case "Game":
		return cOchre
	case "Flow":
		return cBrick
	case "Values":
		return rgb(0x5f7488) // blued steel
	case "Files & brain":
		return rgb(0x8a6f9e) // amethyst
	case "Yours":
		return cBone
	}
	return cCopper
}

// blockGroup: the group of the brick a line became (from the check), or a guess from its words.
func (a *App) blockGroup(b Block) (string, []string) {
	var names []string
	for _, n := range list(obj(a.check["bricks"]), fmt.Sprint(b.Row+1)) {
		s, _ := n.(string)
		names = append(names, s)
	}
	if len(names) > 0 {
		return brickGroup(names[0]), names
	}
	first := strings.ToLower(strings.Fields(b.Text + " x")[0])
	switch first {
	case "repeat", "for", "if", "forever", "otherwise", "while", "until":
		return "Flow", nil
	case "when", "every", "open":
		return "Window", nil
	}
	return "Console", nil
}

func (a *App) problemAt(row int) string {
	if a.check == nil || a.checked != a.prog.Version {
		return ""
	}
	for _, l := range list(a.check, "lines") {
		o := obj(l)
		if int(num(o, "number"))-1 == row {
			return str(o, "problem")
		}
	}
	return ""
}

func (a *App) blocks(gtx layout.Context, r image.Rectangle) {
	dp := gtx.Dp
	plate(gtx, r, false)
	floor := r.Inset(dp(14))
	floor.Min.Y += dp(30)
	stamped(gtx, a.th, image.Pt(r.Min.X+dp(24), r.Min.Y+dp(10)), 16, cStone, "THE PROGRAM")
	fillTex(gtx, texturesNow().slate, floor, dp(4))
	bevel(gtx, floor, dp(4), alpha(cIronLo, 255), alpha(cIronHi, 100)) // sunk into the plate

	blocks := a.prog.Blocks()
	cardH, gap, step := dp(36), dp(8), dp(26)
	x0 := floor.Min.X + dp(16)
	y := floor.Min.Y + dp(14) - a.blocksScroll
	a.cards, a.slots = a.cards[:0], a.slots[:0]
	clipStack := pushClip(gtx, floor)

	type open struct {
		b   Block
		top int
	}
	var stack []open
	addSlot := func(row int, indent string, depth int, yy int, labelText string) {
		a.slots = append(a.slots, Slot{Row: row, Indent: indent, Depth: depth, Y: yy, X: x0 + depth*step, Label: labelText})
	}
	closeTo := func(depth int) {
		for len(stack) > 0 && stack[len(stack)-1].b.Depth >= depth {
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			// the last place inside it, then its cap
			addSlot(o.b.End+1, a.prog.childIndent(blocks, o.b), o.b.Depth+1, y-gap/2, "inside \""+cut(o.b.Text, 24)+"\"")
			left := x0 + o.b.Depth*step
			g, _ := a.blockGroup(o.b)
			recess := image.Rect(left+dp(4), o.top, left+dp(14), y+dp(4))
			fillRect(gtx, alpha(cSoot, 170), recess, dp(2))
			capR := image.Rect(left, y, left+dp(160), y+dp(12))
			gradient(gtx, capR, dp(4), mix(groupColour(g), cIronHi, 0.3), mix(groupColour(g), cSoot, 0.55))
			bevel(gtx, capR, dp(4), alpha(cBone, 60), alpha(cSoot, 200))
			y += dp(12) + gap
		}
	}
	for _, b := range blocks {
		closeTo(b.Depth)
		addSlot(b.Row, b.Indent, b.Depth, y-gap/2, "before \""+cut(b.Text, 24)+"\"")
		left := x0 + b.Depth*step
		w := floor.Max.X - dp(16) - left
		card := image.Rect(left, y, left+w, y+cardH)
		a.cards = append(a.cards, Card{R: card, Block: b})
		a.drawCard(gtx, card, b)
		y += cardH + gap
		if b.Holds {
			stack = append(stack, open{b, y - gap})
		}
	}
	closeTo(0)
	addSlot(len(a.prog.Lines), "", 0, y-gap/2, "at the end")
	if len(blocks) == 0 {
		_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, a.th, fNoto, 16, cStone, "Empty. Drag a brick here from the palette, or click one.")
		})
		at(gtx, image.Pt(x0, floor.Min.Y+dp(20)), call)
	}
	// where a dragged thing would land
	if a.hover != nil && a.drag != nil {
		bar := image.Rect(a.hover.X, a.hover.Y-dp(2), floor.Max.X-dp(16), a.hover.Y+dp(2))
		glow(gtx, bar, dp(2), cEmber)
		fillRect(gtx, cEmberHot, bar, dp(2))
	}
	clipStack.Pop()
	// keep the scroll in range
	if over := y + a.blocksScroll - floor.Max.Y + dp(40); a.blocksScroll > max(0, over) {
		a.blocksScroll = max(0, over)
	}
}

func (a *App) drawCard(gtx layout.Context, r image.Rectangle, b Block) {
	dp := gtx.Dp
	g, names := a.blockGroup(b)
	metal := groupColour(g)
	problem := a.problemAt(b.Row)
	lifted := a.drag != nil && a.drag.Kind == "block" && a.drag.Moved && a.drag.Block.Row == b.Row
	if lifted {
		fillRect(gtx, alpha(cSoot, 120), r, dp(5)) // the empty place it was lifted from
		return
	}
	shadow(gtx, r, dp(5), 5)
	fillTex(gtx, texturesNow().iron, r, dp(5))
	// the metal tab on the left: its kind, struck with two rivets
	tab := image.Rect(r.Min.X, r.Min.Y, r.Min.X+dp(14), r.Max.Y)
	gradient(gtx, tab, dp(5), mix(metal, cBone, 0.18), mix(metal, cSoot, 0.45))
	rivet(gtx, image.Pt(tab.Min.X+dp(7), r.Min.Y+dp(9)), dp(5))
	rivet(gtx, image.Pt(tab.Min.X+dp(7), r.Max.Y-dp(9)), dp(5))
	bevel(gtx, r, dp(5), alpha(cIronHi, 200), alpha(cIronLo, 220))
	if a.sel == b.Row {
		glow(gtx, r, dp(5), cEmber)
	}
	if problem != "" {
		glow(gtx, r, dp(5), cRust)
	}
	textC := cBone
	if b.Holds {
		textC = mix(cBone, metal, 0.25)
	}
	// what brick read it as, stamped small on the right (or the trouble); the words get the room they need first
	note := strings.Join(names, " · ")
	noteC := cStone
	if problem != "" {
		note, noteC = "PROBLEM: "+problem, cRust
	}
	room := r.Dx() - dp(40)
	words := fitText(gtx, a.th, fNotoBold, 15, b.Text, room)
	left := room - textWidth(gtx, a.th, fNotoBold, 15, words) - dp(24)
	if note != "" && left > dp(50) {
		note = fitText(gtx, a.th, fSaira, 13, note, left)
		w := textWidth(gtx, a.th, fSaira, 13, note)
		_, nc := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fSaira, 13, noteC, note) })
		at(gtx, image.Pt(r.Max.X-w-dp(14), r.Min.Y+dp(10)), nc)
	}
	_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fNotoBold, 15, textC, words) })
	at(gtx, image.Pt(r.Min.X+dp(26), r.Min.Y+dp(8)), call)
}

// slotAt: the slot nearest the pointer (by height; the pointer's left-right picks the depth among slots
// at the same place).
func (a *App) slotAt(p f32.Point) *Slot {
	var best *Slot
	bestD := float32(1 << 30)
	for i := range a.slots {
		s := &a.slots[i]
		d := absf(p.Y-float32(s.Y)) + absf(p.X-float32(s.X)-40)/6
		if d < bestD {
			best, bestD = s, d
		}
	}
	return best
}

func cut(s string, n int) string {
	r := []rune(s)
	if n < 2 {
		n = 2
	}
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func pushClip(gtx layout.Context, r image.Rectangle) interface{ Pop() } {
	return clipRect(gtx, r)
}
