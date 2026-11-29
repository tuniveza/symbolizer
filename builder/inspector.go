package main

// The inspector: the chosen block, its holes as fields (read back from its words, so "write hi in red"
// shows what: hi and colour: red), and for a thing on the window, the actions it can be given
// ("when start is clicked:", "set the text of start to …"): the design's "click an element, give it an
// action from a list".

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type widgetEditor = widget.Editor

// openChange: change a block's words: its brick's holes when its words fit one, else the whole line.
func (a *App) openChange(b Block) {
	a.choose(b.Row)
	say, values, brick := a.readBack(b)
	holes := holesOf(say, nil)
	a.form = &Form{Title: "Change: " + cut(b.Text, 30), Say: say, Holes: holes, Row: b.Row, Indent: b.Indent, Brick: brick}
	a.fields = make([]widget.Editor, len(holes))
	for i, h := range holes {
		a.fields[i].SingleLine, a.fields[i].Submit = true, true
		a.fields[i].SetText(values[h])
	}
	a.focusFirst = true
}

// readBack: the brick words a block's line fits ("write {what}[ in {colour}]") and the values in it.
func (a *App) readBack(b Block) (string, map[string]string, string) {
	if a.book != nil {
		_, names := a.blockGroup(b)
		var order []BookBrick
		for _, n := range names { // the bricks brick says the line became, first
			for _, br := range a.book.Bricks {
				if br.Name == n {
					order = append(order, br)
				}
			}
		}
		order = append(order, a.book.Bricks...)
		for _, br := range order {
			if br.Say == "" {
				continue
			}
			if v := matchSay(br.Say, b.Text); v != nil {
				return br.Say, v, br.Name
			}
		}
	}
	return "{the block's words}", map[string]string{"the block's words": b.Text}, ""
}

func (a *App) inspector(gtx layout.Context, r image.Rectangle) {
	dp := gtx.Dp
	plate(gtx, r, true)
	stamped(gtx, a.th, image.Pt(r.Min.X+dp(24), r.Min.Y+dp(10)), 16, cStone, "INSPECTOR")
	x, y := r.Min.X+dp(22), r.Min.Y+dp(48)
	w := r.Dx() - dp(44)
	text := func(f fontT, size float32, c colourT, s string) {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(w, dp(400))}
		d, call := measure(g, func(gtx layout.Context) layout.Dimensions {
			l := material.Label(a.th, unitSp(size), s)
			l.Font, l.Color = f, c
			return l.Layout(gtx)
		})
		at(gtx, image.Pt(x, y), call)
		y += d.Size.Y + dp(6)
	}

	if a.form != nil {
		a.drawForm(gtx, r, &x, &y, w, text)
		return
	}
	blocks := a.prog.Blocks()
	var chosen *Block
	for i := range blocks {
		if blocks[i].Row == a.sel {
			chosen = &blocks[i]
		}
	}
	if chosen == nil {
		text(fSairaBold, 18, cBone, "Nothing chosen")
		text(fNoto, 14, cStone, "Click a block (or a thing on the stage) to see it here. Double-click a block to change its words. Drag blocks to move them; Delete removes the chosen one.")
		y += dp(10)
		text(fSaira, 15, cOchre, fmt.Sprintf("%d lines · %d bricks in the book", len(blocks), a.bookSize()))
		return
	}
	g, names := a.blockGroup(*chosen)
	text(fSairaBold, 13, groupColour(g), strings.ToUpper(g))
	text(fNotoBold, 17, cBone, chosen.Text)
	if len(names) > 0 {
		text(fSaira, 14, cStone, "brick reads it as: "+strings.Join(names, " · "))
	}
	if p := a.problemAt(chosen.Row); p != "" {
		text(fNoto, 14, cRust, "Problem: "+p)
	}
	y += dp(6)
	a.inspectorButton(gtx, &a.btnApply, image.Rect(x, y, x+dp(150), y+dp(34)), "CHANGE IT", true)
	a.inspectorButton(gtx, &a.btnRemove, image.Rect(x+dp(160), y, x+dp(300), y+dp(34)), "REMOVE", false)
	if a.btnApply.Clicked(gtx) {
		a.openChange(*chosen)
	}
	if a.btnRemove.Clicked(gtx) {
		a.removeChosen()
		return
	}
	y += dp(48)

	// a thing on the window: the actions it can be given
	if a.selElem != "" && a.book != nil {
		copperRail(gtx, x, x+w, y)
		y += dp(12)
		text(fSairaBold, 15, cEmberHot, "GIVE "+strings.ToUpper(a.selElem)+" AN ACTION")
		var acts []Item
		for _, it := range a.book.fits(len(a.prog.Lines), a.things, nil) {
			for _, v := range it.Preset {
				if v == a.selElem {
					acts = append(acts, it)
				}
			}
		}
		for len(a.actionBtns) < len(acts) {
			a.actionBtns = append(a.actionBtns, widget.Clickable{})
		}
		for i, it := range acts {
			br := image.Rect(x, y, x+w, y+dp(32))
			a.inspectorButton(gtx, &a.actionBtns[i], br, it.Label, false)
			if a.actionBtns[i].Clicked(gtx) {
				a.addItem(it, &Slot{Row: len(a.prog.Lines), Label: "at the end"})
			}
			y += dp(38)
		}
		if len(acts) == 0 {
			text(fNoto, 14, cStone, "Nothing yet: the check is still reading the program.")
		}
	}
}

func (a *App) bookSize() int {
	if a.book == nil {
		return 0
	}
	return len(a.book.Bricks)
}

func (a *App) drawForm(gtx layout.Context, r image.Rectangle, x, y *int, w int, text func(fontT, float32, colourT, string)) {
	dp := gtx.Dp
	f := a.form
	text(fSairaBold, 18, cEmberHot, f.Title)
	if f.Slot != nil {
		text(fSaira, 14, cOchre, "goes "+f.Slot.Label)
	}
	*y += dp(6)
	values := map[string]string{}
	for k, v := range f.Preset {
		values[k] = v
	}
	submitted := false
	for i, h := range f.Holes {
		text(fSaira, 14, cStone, h)
		fr := image.Rect(*x, *y, *x+w, *y+dp(34))
		fillRect(gtx, alpha(cSoot, 230), fr, dp(4))
		bevel(gtx, fr, dp(4), alpha(cIronLo, 255), alpha(cIronHi, 110))
		stack := offsetPush(gtx, fr.Min.Add(image.Pt(dp(10), dp(7))))
		g := gtx
		g.Constraints = layout.Exact(image.Pt(fr.Dx()-dp(20), fr.Dy()-dp(10)))
		if a.focusFirst && i == 0 {
			gtx.Execute(keyFocus(&a.fields[i]))
			a.focusFirst = false
		}
		for {
			ev, ok := a.fields[i].Update(g)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submitted = true
			}
		}
		ed := material.Editor(a.th, &a.fields[i], "")
		ed.Font, ed.TextSize, ed.Color = fNoto, 15, cBone
		ed.Layout(g)
		stack.Pop()
		values[h] = a.fields[i].Text()
		*y += dp(42)
	}
	line, missing := fillSay(f.Say, values)
	*y += dp(4)
	text(fSaira, 13, cStone, "IT WRITES")
	text(fNotoBold, 15, cBone, line)
	*y += dp(8)
	a.doneR = image.Rect(*x, *y, *x+dp(150), *y+dp(34))
	a.inspectorButton(gtx, &a.btnApply, a.doneR, "DONE", true)
	a.inspectorButton(gtx, &a.btnCancel, image.Rect(*x+dp(160), *y, *x+dp(300), *y+dp(34)), "CANCEL", false)
	if a.btnCancel.Clicked(gtx) {
		a.form = nil
		return
	}
	if a.btnApply.Clicked(gtx) || submitted {
		if missing != "" {
			a.say("Fill in: " + missing)
			return
		}
		a.form = nil
		if f.Row >= 0 {
			a.prog.Replace(f.Row, f.Indent+line)
			a.choose(f.Row)
			a.say("Changed: " + line)
		} else {
			a.insertLine(f.Slot, line)
		}
	}
}

func (a *App) inspectorButton(gtx layout.Context, c *widget.Clickable, r image.Rectangle, s string, hot bool) {
	a.metalButton(gtx, c, r, s, hot)
}
