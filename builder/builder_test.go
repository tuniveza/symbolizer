package main

// The builder drawn on the GPU without a window (gioui.org/gpu/headless), with real brick behind it,
// and driven with real pointer events through Gio's input router.

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

const testProgram = `make a game called Space, 480 by 360 in black
set score to 0
the player is a green square 24 by 24 at 228 320
bullets are yellow dots 6 by 6
enemies are red circles 24 by 24
the arrow keys move the player 5
every bullet moves up 8
when space is pressed, make a bullet at the player
when a bullet touches an enemy:
  remove that bullet
  remove that enemy
  add 1 to score
show score
`

type rig struct {
	t      *testing.T
	a      *App
	w      *headless.Window
	router input.Router
	size   image.Point
	start  time.Time
}

func newRig(t *testing.T, text string) *rig { return newRigSized(t, text, 1560, 940) }

func newRigSized(t *testing.T, text string, width, height int) *rig {
	dir := t.TempDir()
	path := filepath.Join(dir, "game.txt")
	os.WriteFile(path, []byte(text), 0o644)
	t.Setenv("BRICK_MOVES", "off")
	a, err := newApp(path, func() {})
	if err != nil {
		t.Fatal(err)
	}
	a.run = func(string, bool) {}
	size := image.Pt(width, height)
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, a: a, w: w, size: size, start: time.Now().Add(-time.Hour)}
	t.Cleanup(w.Release)
	return r
}

func (r *rig) frame() {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(r.size), Metric: unitMetric(), Now: time.Now(), Source: r.router.Source()}
	r.a.Layout(gtx)
	r.router.Frame(&ops)
	if err := r.w.Frame(&ops); err != nil {
		r.t.Fatal(err)
	}
}

// settle: frames until brick has answered the book and the check of the current version.
func (r *rig) settle() {
	end := time.Now().Add(60 * time.Second)
	for time.Now().Before(end) {
		r.frame()
		if r.a.book != nil && r.a.checked == r.a.prog.Version {
			r.frame()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.t.Fatalf("brick didn't answer (book %v, checked %d, version %d)", r.a.book != nil, r.a.checked, r.a.prog.Version)
}

func (r *rig) shot(name string) {
	img := image.NewRGBA(image.Rectangle{Max: r.size})
	if err := r.w.Screenshot(img); err != nil {
		r.t.Fatal(err)
	}
	dir := os.Getenv("SHOTS")
	if dir == "" {
		dir = r.t.TempDir()
	}
	f, _ := os.Create(filepath.Join(dir, name+".png"))
	png.Encode(f, img)
	f.Close()
}

func (r *rig) pointer(kind pointer.Kind, p f32.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: p, Time: time.Since(r.start)}
	if kind == pointer.Drag {
		ev.Kind = pointer.Move // the router turns a move with a button down into a drag
	}
	if kind == pointer.Press || kind == pointer.Drag {
		ev.Buttons = pointer.ButtonPrimary
	}
	r.router.Queue(ev)
	r.frame()
}

func (r *rig) drag(from, to f32.Point) {
	r.pointer(pointer.Press, from)
	for i := 1; i <= 6; i++ {
		t := float32(i) / 6
		r.pointer(pointer.Drag, f32.Pt(from.X+(to.X-from.X)*t, from.Y+(to.Y-from.Y)*t))
	}
	r.pointer(pointer.Release, to)
}

func centre(rc image.Rectangle) f32.Point {
	return f32.Pt(float32(rc.Min.X+rc.Max.X)/2, float32(rc.Min.Y+rc.Max.Y)/2)
}

func TestBuilderDrawsAndBrickAnswers(t *testing.T) {
	r := newRig(t, testProgram)
	r.settle()
	r.shot("blocks")
	if len(r.a.cards) != 13 {
		t.Fatalf("13 blocks expected, %d drawn", len(r.a.cards))
	}
	if !yes(r.a.check, "ok") {
		t.Fatalf("the program should build: %v", r.a.check["problems"])
	}
	if len(r.a.items) < 10 {
		t.Fatalf("the palette should offer bricks, %d", len(r.a.items))
	}
	r.a.view = viewStage
	r.frame()
	r.shot("stage")
	if r.a.stageAt.st == nil || len(r.a.stageAt.st.Elements) < 1 {
		t.Fatal("the stage should show the player")
	}
}

func TestDragABlockToMoveIt(t *testing.T) {
	r := newRig(t, "write a\nwrite b\nwrite c\n")
	r.settle()
	first, last := r.a.cards[0].R, r.a.cards[2].R
	r.drag(centre(first), f32.Pt(float32(last.Min.X+40), float32(last.Max.Y+6)))
	if got := r.a.prog.Text(); got != "write b\nwrite c\nwrite a\n" {
		t.Fatalf("after dragging the first block to the end: %q", got)
	}
}

func TestDragFromThePaletteIntoALoop(t *testing.T) {
	r := newRig(t, "repeat 3 times:\n  write a\nwrite b\n")
	r.settle()
	var beep ItemBox
	for _, it := range r.a.items {
		if it.Item.Brick == "beep" {
			beep = it
		}
	}
	if beep.R.Empty() {
		r.a.search.SetText("beep")
		r.frame()
		for _, it := range r.a.items {
			if it.Item.Brick == "beep" {
				beep = it
			}
		}
	}
	if beep.R.Empty() {
		t.Fatal("no beep in the palette")
	}
	inner := r.a.cards[1].R // "write a", inside the loop
	r.drag(centre(beep.R), f32.Pt(float32(inner.Min.X+40), float32(inner.Max.Y+5)))
	if got := r.a.prog.Text(); got != "repeat 3 times:\n  write a\n  beep\nwrite b\n" {
		t.Fatalf("beep dropped inside the loop, after write a: %q", got)
	}
}

func TestClickChoosesAndDoubleClickChanges(t *testing.T) {
	r := newRig(t, "write hello in red\n")
	r.settle()
	c := centre(r.a.cards[0].R)
	r.pointer(pointer.Press, c)
	r.pointer(pointer.Release, c)
	if r.a.sel != 0 {
		t.Fatalf("a click chooses the block (sel %d)", r.a.sel)
	}
	r.pointer(pointer.Press, c)
	r.pointer(pointer.Release, c)
	r.frame()
	if r.a.form == nil || len(r.a.form.Holes) != 2 {
		t.Fatalf("a double click opens its holes: %+v", r.a.form)
	}
	if r.a.fields[0].Text() != "hello" || r.a.fields[1].Text() != "red" {
		t.Fatalf("the holes are read back from the words: %q %q", r.a.fields[0].Text(), r.a.fields[1].Text())
	}
	r.shot("change")
}

func TestDragAThingOnTheStage(t *testing.T) {
	r := newRig(t, "open a window called Live, 400 by 300\nmake a button called start saying Go at 30 40\n")
	r.settle()
	r.a.view = viewStage
	r.frame()
	e := r.a.stageAt.st.Elements[0]
	from := centre(r.a.stageAt.rect(e))
	r.drag(from, f32.Pt(from.X+100*r.a.stageAt.scale, from.Y+50*r.a.stageAt.scale))
	line := r.a.prog.Lines[1]
	if !strings.Contains(line, "at 130 90") {
		t.Fatalf("the button's line should say where it is now: %q", line)
	}
	r.frame()
	r.shot("stage-moved")
}

func TestReadBack(t *testing.T) {
	v := matchSay("write {what to write}[ in {colour}]", "write hi there in red")
	if v["what to write"] != "hi there" || v["colour"] != "red" {
		t.Fatal(v)
	}
	if v := matchSay("write {what to write}[ in {colour}]", "write hi"); v["what to write"] != "hi" {
		t.Fatal(v)
	}
	if matchSay("repeat {how many} times:", "write hi") != nil {
		t.Fatal("not a repeat")
	}
}

func unitMetric() unit.Metric { return unit.Metric{PxPerDp: 1, PxPerSp: 1} }

func TestFormsComeFilledIn(t *testing.T) {
	r := newRig(t, "")
	r.settle()
	add := func(brick string) {
		t.Helper()
		for _, it := range r.a.items {
			if it.Item.Brick == brick {
				r.pointer(pointer.Press, centre(it.R))
				r.pointer(pointer.Release, centre(it.R))
				r.frame()
				r.frame()
				done := r.a.doneR // DONE, clicked with the pointer, with nothing typed
				r.pointer(pointer.Press, centre(done))
				r.pointer(pointer.Release, centre(done))
				r.frame()
				r.settle()
				return
			}
		}
		t.Fatalf("no %s in the palette", brick)
	}
	add("window window open plan")
	add("window make")
	want := "open a window called My Window, 400 by 300\nmake a button called button at 20 20\n"
	if got := r.a.prog.Text(); got != want {
		t.Fatalf("with no typing at all:\n%q\nwant\n%q", got, want)
	}
	if !yes(r.a.check, "ok") {
		t.Fatalf("and it builds: %v", r.a.check["problems"])
	}
}

func TestTopBarButtonsWorkWithThePointer(t *testing.T) {
	r := newRig(t, "write a\n")
	r.settle()
	r.pointer(pointer.Press, centre(r.a.stageBtnR))
	r.pointer(pointer.Release, centre(r.a.stageBtnR))
	r.frame()
	if r.a.view != viewStage {
		t.Fatal("STAGE, clicked with the pointer, shows the stage")
	}
}

func TestTypingInTheSearch(t *testing.T) {
	r := newRig(t, "write a\n")
	r.settle()
	sr := r.a.paletteR
	box := image.Rect(sr.Min.X+20, sr.Min.Y+50, sr.Max.X-20, sr.Min.Y+76)
	r.pointer(pointer.Press, centre(box))
	r.pointer(pointer.Release, centre(box))
	r.router.Queue(key.EditEvent{Text: "beep"})
	r.frame()
	r.frame()
	if r.a.search.Text() != "beep" || len(r.a.items) == 0 || r.a.items[0].Item.Brick != "beep" {
		t.Fatalf("typed into the search: %q, first item %+v", r.a.search.Text(), r.a.items)
	}
}
