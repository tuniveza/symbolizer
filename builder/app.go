package main

// The app: four riveted plates on a brick wall.
//
//	┌ BRICK BUILDER ── game.txt ─── ▶ Run  ✓ Check  ↶ ↷  Live  [Blocks|Stage] ─── ✓ Ready: 694 bytes ┐
//	│ Palette        │ Blocks (or Stage)                              │ Inspector                       │
//	│ (search)       │  ▐ set score to 0                              │  the chosen block's holes       │
//	│ ── Window ──   │  ▐ repeat 3 times:                             │  or the chosen thing's actions  │
//	│  button …      │    ▐ add 1 to score                            │                                 │
//	└────────────────┴────────────────────────────────────────────────┴─────────────────────────────────┘
//	  the forge's log: what brick says about the program
//
// Dragging is one thing everywhere: a block, a palette brick or a thing on the stage is picked up by
// a press, follows the pointer, and lands where it's let go.

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"syscall"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type view int

const (
	viewBlocks view = iota
	viewStage
)

// Drag: what's being carried, from where.
type Drag struct {
	Kind    string // "block", "item", "element"
	Block   Block
	Item    Item
	Element *Element
	Start   f32.Point // where it was picked up (window coordinates)
	At      f32.Point // where the pointer is now
	Moved   bool
	Offset  f32.Point // pointer to the thing's corner
}

type App struct {
	th      *material.Theme
	prog    *Program
	brick   *Brick
	book    *Book
	check   map[string]any // the latest check answer
	checked int            // the program version it's for
	asked   int            // the version last sent
	things  []Thing
	yours   []string
	notes   []string

	view     view
	sel      int // the chosen block's row (-1: none)
	selElem  string
	target   *Slot // where a palette brick goes when clicked (nil: after the chosen block, or at the end)
	drag     *Drag
	hover    *Slot
	lastTap  time.Time
	tapRow   int

	// areas (window coordinates), from the last frame: for hit tests across plates
	paletteR, centreR, inspectorR image.Rectangle
	slots   []Slot
	cards   []Card
	items   []ItemBox
	stageAt stageGeom

	paletteScroll, blocksScroll int
	search                      widget.Editor
	searched                    string
	suggest                     map[string]any
	fields                      []widget.Editor
	fieldFor                    string // the block/brick the fields are for
	form                        *Form
	focusFirst                  bool

	btnRun, btnCheck, btnUndo, btnRedo, btnLive, btnBlocks, btnStage, btnApply, btnRemove, btnCancel, btnText widget.Clickable
	actionBtns                                                                                         []widget.Clickable

	live      bool
	liveProc  *os.Process
	liveShown int
	message   string
	messageAt time.Time
	run       func(string, bool) // starts a built program (window or console)
	quit      func()             // closes the window
	doneR, stageBtnR image.Rectangle // where DONE and STAGE were drawn (for the tests' pointer)
	invalidate func()
}

// Form: a brick being added (from the palette, at a slot) or a block being changed.
type Form struct {
	Title  string
	Say    string
	Holes  []string
	Preset map[string]string
	Slot   *Slot // where a new line goes
	Row    int   // the line being changed (-1: a new line)
	Indent string
	Brick  string
}

func newApp(path string, invalidate func()) (*App, error) {
	p, err := loadProgram(path)
	if err != nil {
		return nil, err
	}
	a := &App{th: newTheme(), prog: p, sel: -1, invalidate: invalidate, checked: -1, asked: -1, liveShown: -1}
	a.search.SingleLine, a.search.Submit = true, true
	a.brick = startBrick(invalidate)
	a.brick.Ask("book", nil)
	a.run = runProgram
	go func() { // the file, if sy (or anything) changes it; the debounced check
		for range time.Tick(400 * time.Millisecond) {
			invalidate()
		}
	}()
	return a, nil
}

func (a *App) say(s string) { a.message, a.messageAt = s, time.Now() }

// ---- each frame ----

func (a *App) Layout(gtx layout.Context) layout.Dimensions {
	a.answers()
	a.keys(gtx)
	a.housekeeping()
	size := gtx.Constraints.Max
	t := texturesNow()
	fillTex(gtx, t.wall, image.Rectangle{Max: size}, 0) // the brick wall behind everything
	dp := gtx.Dp
	top := image.Rect(dp(12), dp(10), size.X-dp(12), dp(10)+dp(58))
	logH := dp(86)
	body := image.Rect(dp(12), top.Max.Y+dp(12), size.X-dp(12), size.Y-dp(12)-logH-dp(10))
	palW, insW := dp(300), dp(360)
	a.paletteR = image.Rect(body.Min.X, body.Min.Y, body.Min.X+palW, body.Max.Y)
	a.inspectorR = image.Rect(body.Max.X-insW, body.Min.Y, body.Max.X, body.Max.Y)
	a.centreR = image.Rect(a.paletteR.Max.X+dp(12), body.Min.Y, a.inspectorR.Min.X-dp(12), body.Max.Y)
	logR := image.Rect(body.Min.X, body.Max.Y+dp(10), body.Max.X, body.Max.Y+dp(10)+logH)

	a.topBar(gtx, top)
	a.palette(gtx, a.paletteR)
	if a.view == viewStage {
		a.stage(gtx, a.centreR)
	} else {
		a.blocks(gtx, a.centreR)
	}
	a.inspector(gtx, a.inspectorR)
	a.forgeLog(gtx, logR)
	a.pointerOver(gtx, image.Rectangle{Max: size})
	a.drawDrag(gtx)
	return layout.Dimensions{Size: size}
}

// answers: everything brick said since the last frame.
func (a *App) answers() {
	for {
		select {
		case ans := <-a.brick.Answers:
			a.answer(ans)
		default:
			return
		}
	}
}

func (a *App) answer(ans Answer) {
	if ans.Err != "" {
		a.say("brick: " + ans.Err)
		return
	}
	d := ans.Data
	switch ans.What {
	case "book":
		a.book = readBook(d)
	case "check":
		v := int(num(d, "version"))
		if v != a.prog.Version {
			return // it was typed on meanwhile: the next check comes
		}
		a.check, a.checked = d, v
		a.things = readThings(d)
		a.yours = nil
		for _, y := range list(d, "yours") {
			s, _ := y.(string)
			a.yours = append(a.yours, s)
		}
		a.notes = nil
		for _, n := range list(d, "notes") {
			s, _ := n.(string)
			a.notes = append(a.notes, s)
		}
		a.liveFollow(d)
	case "run":
		if p := str(d, "program"); p != "" {
			a.run(p, yes(a.check, "window"))
			a.say("Running " + filepath.Base(p) + ".")
		} else {
			a.say("It didn't build: the log below says why.")
		}
	case "preview":
		a.liveStart(str(d, "program"))
	case "suggest":
		a.suggest = d
	}
}

func (a *App) housekeeping() {
	if a.prog.Version != a.asked && !a.brick.Busy("check") {
		a.asked = a.prog.Version
		a.brick.Ask("check", map[string]any{"text": a.prog.Text(), "path": a.prog.Path, "version": a.prog.Version})
	}
	if a.prog.saved != a.prog.Version {
		if err := a.prog.Save(); err != nil {
			a.say("Couldn't save: " + err.Error())
		}
	} else if a.prog.ChangedOnDisk() {
		a.prog.Reload() // sy (or an editor) changed it: the blocks follow
		a.say("The file changed outside: read again.")
	}
	if a.search.Text() != a.searched {
		a.searched = a.search.Text()
		a.paletteScroll = 0
		if len(strings.TrimSpace(a.searched)) >= 3 {
			a.brick.Ask("suggest", map[string]any{"words": a.searched, "text": a.prog.Text(), "path": a.prog.Path})
		}
	}
}

// keys: the shortcuts, wherever the keys are.
func (a *App) keys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "Z", Required: key.ModShortcut}, key.Filter{Name: "Z", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "Y", Required: key.ModShortcut}, key.Filter{Name: "S", Required: key.ModShortcut},
			key.Filter{Name: "R", Required: key.ModAlt}, key.Filter{Name: key.NameDeleteForward},
			key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameTab, Required: key.ModCtrl},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == "Z" && e.Modifiers.Contain(key.ModShift), e.Name == "Y":
			a.prog.Redo()
		case e.Name == "Z":
			a.prog.Undo()
		case e.Name == "S":
			a.prog.saved = -1
			a.say("Saved.")
		case e.Name == "R":
			a.runNow()
		case e.Name == key.NameDeleteForward:
			a.removeChosen()
		case e.Name == key.NameUpArrow, e.Name == key.NameDownArrow:
			a.stepChosen(map[bool]int{true: -1, false: 1}[e.Name == key.NameUpArrow])
		case e.Name == key.NameEscape:
			a.form, a.drag, a.target = nil, nil, nil
		case e.Name == key.NameTab:
			a.view = 1 - a.view
		}
	}
}

// toText: the same program, textual (brick open --text: in Symbolizer, in a terminal); this window closes.
func (a *App) toText() {
	a.prog.saved = -1
	a.prog.Save()
	cmd := exec.Command("python3", filepath.Join(brickHome(), "brick.py"), "open", a.prog.Path, "--text")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		a.say("brick couldn't open it textual: " + err.Error())
		return
	}
	a.liveStop()
	if a.quit != nil {
		a.quit()
	}
}

func (a *App) runNow() {
	a.brick.Ask("run", map[string]any{"text": a.prog.Text(), "path": a.prog.Path})
	a.say("Building it ...")
}

func (a *App) stepChosen(by int) {
	blocks := a.prog.Blocks()
	if len(blocks) == 0 {
		return
	}
	i := blockIndex(blocks, a.sel)
	i = max(0, min(len(blocks)-1, i+by))
	a.choose(blocks[i].Row)
}

func blockIndex(blocks []Block, row int) int {
	at := 0
	for i, b := range blocks {
		if b.Row <= row {
			at = i
		}
	}
	return at
}

func (a *App) choose(row int) {
	a.sel, a.form, a.target = row, nil, nil
	a.selElem = ""
	if row >= 0 && row < len(a.prog.Lines) {
		st := readStage(a.prog.Lines)
		for _, e := range st.Elements {
			if e.Row == row {
				a.selElem = e.Name
			}
		}
	}
}

func (a *App) removeChosen() {
	blocks := a.prog.Blocks()
	for _, b := range blocks {
		if b.Row == a.sel {
			a.prog.Delete(b.Row, b.End)
			a.say("Removed: " + b.Text)
			a.sel = -1
			return
		}
	}
}

// ---- the top bar ----

func (a *App) topBar(gtx layout.Context, r image.Rectangle) {
	plate(gtx, r, false)
	dp := gtx.Dp
	x := r.Min.X + dp(24)
	cy := r.Min.Y + r.Dy()/2
	d := stamped(gtx, a.th, image.Pt(x, cy-dp(15)), 22, cEmber, "BRICK BUILDER")
	x += d.Size.X + dp(16)
	name := filepath.Base(a.prog.Path)
	_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fSaira, 15, cStone, name) })
	at(gtx, image.Pt(x, cy-dp(10)), call)
	x += dp(12) + textWidth(gtx, a.th, fSaira, 15, name) + dp(18)

	// narrow window: shorter names and less padding, and the status gauge always keeps its room
	statusRoom := textWidth(gtx, a.th, fSairaBold, 18, "READY · 00000 BYTES") + dp(90)
	short := r.Max.X-statusRoom-x < dp(900)
	shortName := map[string]string{"LIVE WINDOW: OFF": "LIVE", "LIVE WINDOW: ON": "LIVE: ON"}
	button := func(c *widget.Clickable, text string, hot bool) {
		pad := dp(28)
		if short {
			if s, ok := shortName[text]; ok {
				text = s
			}
			pad = dp(16)
		}
		w := textWidth(gtx, a.th, fSaira, 16, text) + pad
		if x+w > r.Max.X-statusRoom {
			return // no room left: the gauge comes first
		}
		br := image.Rect(x, cy-dp(17), x+w, cy+dp(17))
		if c == &a.btnStage {
			a.stageBtnR = br
		}
		a.metalButton(gtx, c, br, text, hot)
		x += w + dp(10)
	}
	button(&a.btnRun, "RUN", true)
	button(&a.btnCheck, "CHECK", false)
	button(&a.btnUndo, "UNDO", false)
	button(&a.btnRedo, "REDO", false)
	liveText := "LIVE WINDOW: OFF"
	if a.live {
		liveText = "LIVE WINDOW: ON"
	}
	button(&a.btnLive, liveText, a.live)
	x += dp(10)
	button(&a.btnBlocks, "BLOCKS", a.view == viewBlocks)
	button(&a.btnStage, "STAGE", a.view == viewStage)
	x += dp(10)
	button(&a.btnText, "TEXT", false)
	if a.btnText.Clicked(gtx) {
		a.toText()
	}

	if a.btnRun.Clicked(gtx) {
		a.runNow()
	}
	if a.btnCheck.Clicked(gtx) {
		a.asked = -1
		a.say("Checking every line again ...")
	}
	if a.btnUndo.Clicked(gtx) {
		a.prog.Undo()
	}
	if a.btnRedo.Clicked(gtx) {
		a.prog.Redo()
	}
	if a.btnLive.Clicked(gtx) {
		a.live = !a.live
		a.liveShown = -1
		if !a.live {
			a.liveStop()
		} else if a.check != nil {
			a.liveFollow(a.check)
		}
	}
	if a.btnBlocks.Clicked(gtx) {
		a.view = viewBlocks
	}
	if a.btnStage.Clicked(gtx) {
		a.view = viewStage
	}

	// the status, on the right: a gauge window with its lamp
	status, c := "READING", cOchre
	switch {
	case a.brick.Dead != "":
		status, c = strings.ToUpper(a.brick.Dead), cRust
	case a.check == nil || a.checked != a.prog.Version:
		status, c = "READING", cOchre
	case !yes(a.check, "ok"):
		status, c = "DOESN'T BUILD YET", cRust
	default:
		status, c = fmt.Sprintf("READY · %d BYTES", int(num(obj(a.check["layout"]), "file"))), cPatina
	}
	w := textWidth(gtx, a.th, fSairaBold, 18, status)
	sr := image.Rect(r.Max.X-w-dp(70), cy-dp(17), r.Max.X-dp(20), cy+dp(17))
	fillRect(gtx, alpha(cSoot, 200), sr, dp(4))
	bevel(gtx, sr, dp(4), alpha(cIronLo, 255), alpha(cIronHi, 120)) // pressed in: a gauge window
	lamp(gtx, image.Pt(sr.Min.X+dp(18), cy), dp(7), c)
	_, sc := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fSairaBold, 18, c, status) })
	at(gtx, image.Pt(sr.Min.X+dp(34), cy-dp(13)), sc)
}

func textWidth(gtx layout.Context, th *material.Theme, f font.Font, size unit.Sp, s string) int {
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = 1 << 20
	d, _ := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, th, f, size, cBone, s) })
	return d.Size.X
}

// metalButton: a struck steel button; hot ones glow like the forge.
func (a *App) metalButton(gtx layout.Context, c *widget.Clickable, r image.Rectangle, text string, hot bool) {
	dp := gtx.Dp
	clicked := c.Clicked(gtx) // read before Layout, which would swallow it; kept for the caller below
	stack := op.Offset(r.Min).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	c.Layout(g, func(gtx layout.Context) layout.Dimensions {
		local := image.Rectangle{Max: r.Size()}
		pressed := c.Pressed()
		top, bottom := rgb(0x5a534b), rgb(0x2a2622)
		if hot {
			top, bottom = mix(cEmber, cEmberHot, 0.25), mix(cEmber, cBrickDark, 0.55)
		}
		if c.Hovered() {
			top, bottom = mix(top, cBone, 0.12), mix(bottom, cBone, 0.06)
		}
		if pressed {
			top, bottom = bottom, top
		}
		shadow(gtx, local, dp(4), 3)
		gradient(gtx, local, dp(4), top, bottom)
		bevel(gtx, local, dp(4), alpha(cBone, 70), alpha(cSoot, 200))
		fg := cBone
		if hot {
			fg = cSoot
		}
		tw := textWidth(gtx, a.th, fSaira, 16, text)
		_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fSaira, 16, fg, text) })
		at(gtx, image.Pt((local.Dx()-tw)/2, local.Dy()/2-dp(11)), call)
		pointer.CursorPointer.Add(gtx.Ops)
		return layout.Dimensions{Size: local.Size()}
	})
	stack.Pop()
	if clicked {
		c.Click()
	}
}

// ---- the forge's log ----

func (a *App) forgeLog(gtx layout.Context, r image.Rectangle) {
	plate(gtx, r, true)
	dp := gtx.Dp
	y := r.Min.Y + dp(12)
	x := r.Min.X + dp(24)
	write := func(c color.NRGBA, s string) {
		_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fNoto, 14, c, s) })
		at(gtx, image.Pt(x, y), call)
		y += dp(20)
	}
	if a.message != "" && time.Since(a.messageAt) < 8*time.Second {
		write(cEmberHot, a.message)
	}
	if a.check != nil {
		for _, p := range list(a.check, "problems") {
			s, _ := p.(string)
			if strings.TrimSpace(s) != "" && y < r.Max.Y-dp(18) {
				write(cRust, s)
			}
		}
		for _, n := range a.notes {
			if y < r.Max.Y-dp(18) {
				write(cOchre, n)
			}
		}
	}
	if y == r.Min.Y+dp(12) {
		write(cStone, "Drag a brick from the palette into the program. Click a block to change it. Alt+R runs it. Ctrl+Z undoes.")
	}
}

// ---- pointer: one handler over the whole window, so a drag can cross plates ----

func (a *App) pointerOver(gtx layout.Context, all image.Rectangle) {
	defer clip.Rect(all).Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop() // buttons and text fields under it get their presses too
	tag := &a.drag // any stable pointer
	event.Op(gtx.Ops, tag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				a.press(e.Position)
			}
		case pointer.Drag:
			a.dragTo(e.Position)
		case pointer.Release:
			a.release(e.Position)
		case pointer.Cancel:
			a.drag = nil
		case pointer.Scroll:
			a.scroll(e.Position, e.Scroll.Y)
		}
	}
}

func inside(p f32.Point, r image.Rectangle) bool {
	return p.X >= float32(r.Min.X) && p.X < float32(r.Max.X) && p.Y >= float32(r.Min.Y) && p.Y < float32(r.Max.Y)
}

func (a *App) press(p f32.Point) {
	switch {
	case inside(p, a.centreR) && a.view == viewBlocks:
		for _, c := range a.cards {
			if inside(p, c.R) {
				a.drag = &Drag{Kind: "block", Block: c.Block, Start: p, At: p,
					Offset: f32.Pt(p.X-float32(c.R.Min.X), p.Y-float32(c.R.Min.Y))}
				return
			}
		}
	case inside(p, a.centreR) && a.view == viewStage:
		if e := a.stageHit(p); e != nil {
			x, y := a.stageAt.toScreen(e.X, e.Y)
			a.drag = &Drag{Kind: "element", Element: e, Start: p, At: p, Offset: f32.Pt(p.X-x, p.Y-y)}
			return
		}
		a.choose(-1)
	case inside(p, a.paletteR):
		for _, it := range a.items {
			if inside(p, it.R) {
				a.drag = &Drag{Kind: "item", Item: it.Item, Start: p, At: p,
					Offset: f32.Pt(p.X-float32(it.R.Min.X), p.Y-float32(it.R.Min.Y))}
				return
			}
		}
	}
}

func (a *App) dragTo(p f32.Point) {
	if a.drag == nil {
		return
	}
	a.drag.At = p
	if !a.drag.Moved && (absf(p.X-a.drag.Start.X) > 4 || absf(p.Y-a.drag.Start.Y) > 4) {
		a.drag.Moved = true
	}
	a.hover = nil
	if a.drag.Moved && a.drag.Kind != "element" && inside(p, a.centreR) && a.view == viewBlocks {
		a.hover = a.slotAt(p)
	}
}

func (a *App) release(p f32.Point) {
	d := a.drag
	a.drag = nil
	slot := a.hover
	a.hover = nil
	if d == nil {
		return
	}
	if !d.Moved { // a click
		switch d.Kind {
		case "block":
			if d.Block.Row == a.tapRow && time.Since(a.lastTap) < 400*time.Millisecond {
				a.openChange(d.Block) // a double click: change its words
			} else {
				a.choose(d.Block.Row)
			}
			a.tapRow, a.lastTap = d.Block.Row, time.Now()
		case "item":
			a.addItem(d.Item, a.clickTarget())
		case "element":
			a.choose(d.Element.Row)
			a.selElem = d.Element.Name
		}
		return
	}
	switch d.Kind {
	case "block":
		if slot != nil {
			if a.prog.Move(d.Block.Row, d.Block.End, slot.Row, slot.Indent) {
				a.say("Moved: " + d.Block.Text)
			} else {
				a.say("A block can't go inside itself.")
			}
		}
	case "item":
		if slot != nil {
			a.addItem(d.Item, slot)
		} else if inside(p, a.centreR) && a.view == viewStage {
			a.addItem(d.Item, a.clickTarget())
		}
	case "element":
		x, y := a.stageAt.toStage(p.X-d.Offset.X, p.Y-d.Offset.Y)
		e := d.Element
		x, y = max(0, min(x, a.stageAt.st.W-e.W)), max(0, min(y, a.stageAt.st.H-e.H))
		a.prog.Replace(e.Row, a.prog.Lines[e.Row][:len(a.prog.Lines[e.Row])-len(strings.TrimLeft(a.prog.Lines[e.Row], " \t"))]+
			placeLine(strings.TrimSpace(a.prog.Lines[e.Row]), x, y))
		a.choose(e.Row)
		a.say(fmt.Sprintf("%s is at %d %d now.", e.Name, x, y))
	}
}

func (a *App) scroll(p f32.Point, dy float32) {
	switch {
	case inside(p, a.paletteR):
		a.paletteScroll = max(0, a.paletteScroll+int(dy))
	case inside(p, a.centreR) && a.view == viewBlocks:
		a.blocksScroll = max(0, a.blocksScroll+int(dy))
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// drawDrag: what's carried, under the pointer, a little lifted.
func (a *App) drawDrag(gtx layout.Context) {
	d := a.drag
	if d == nil || !d.Moved {
		return
	}
	dp := gtx.Dp
	text := ""
	switch d.Kind {
	case "block":
		text = d.Block.Text
	case "item":
		text = d.Item.Label
	case "element":
		return // the stage draws it where it'll land
	}
	w := min(textWidth(gtx, a.th, fNoto, 15, text)+dp(40), dp(520))
	r := image.Rect(0, 0, w, dp(36)).Add(image.Pt(int(d.At.X-d.Offset.X)+dp(6), int(d.At.Y-d.Offset.Y)+dp(6)))
	shadow(gtx, r, dp(5), 12)
	gradient(gtx, r, dp(5), mix(cCopper, cEmberHot, 0.3), mix(cCopper, cBrickDark, 0.5))
	glow(gtx, r, dp(5), cEmber)
	_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, a.th, fNotoBold, 15, cSoot, text) })
	at(gtx, image.Pt(r.Min.X+dp(16), r.Min.Y+dp(7)), call)
}
