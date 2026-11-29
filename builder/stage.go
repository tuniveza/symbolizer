package main

// The stage: the program's window as it will look, on a slate floor, with each thing drawn as what it
// is: a button is a raised button with its words, a canvas a dark sheet, a text its words, a sprite its
// shape in its colour. Drag a thing to move it (its line gets "at X Y"); click it to give it an action
// in the inspector.

import (
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type stageGeom struct {
	st     *Stage
	origin image.Point // the window's content, top left, on screen
	scale  float32
}

func (g stageGeom) toScreen(x, y int) (float32, float32) {
	return float32(g.origin.X) + float32(x)*g.scale, float32(g.origin.Y) + float32(y)*g.scale
}

func (g stageGeom) toStage(x, y float32) (int, int) {
	if g.scale == 0 {
		return 0, 0
	}
	return int(math.Round(float64((x - float32(g.origin.X)) / g.scale))), int(math.Round(float64((y - float32(g.origin.Y)) / g.scale)))
}

func (g stageGeom) rect(e *Element) image.Rectangle {
	x, y := g.toScreen(e.X, e.Y)
	return image.Rect(int(x), int(y), int(x+float32(e.W)*g.scale), int(y+float32(e.H)*g.scale))
}

func (a *App) stageHit(p f32.Point) *Element {
	st := a.stageAt.st
	if st == nil {
		return nil
	}
	for i := len(st.Elements) - 1; i >= 0; i-- { // the one on top first
		if inside(p, a.stageAt.rect(st.Elements[i]).Inset(-3)) {
			return st.Elements[i]
		}
	}
	return nil
}

func (a *App) stage(gtx layout.Context, r image.Rectangle) {
	dp := gtx.Dp
	plate(gtx, r, false)
	stamped(gtx, a.th, image.Pt(r.Min.X+dp(24), r.Min.Y+dp(10)), 16, cStone, "THE STAGE")
	floor := r.Inset(dp(14))
	floor.Min.Y += dp(30)
	fillTex(gtx, texturesNow().slate, floor, dp(4))
	bevel(gtx, floor, dp(4), alpha(cIronLo, 255), alpha(cIronHi, 100))

	st := readStage(a.prog.Lines)
	if st.Row < 0 && len(st.Elements) == 0 {
		_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, a.th, fNoto, 16, cStone, "No window yet. Drag “open a window called …” or “make a game called …” in from the palette.")
		})
		at(gtx, image.Pt(floor.Min.X+dp(24), floor.Min.Y+dp(24)), call)
		a.stageAt = stageGeom{}
		return
	}
	// fit the window on the floor (never bigger than life), with room for its title bar and the kinds below
	titleH := dp(30)
	room := floor.Inset(dp(28))
	room.Max.Y -= dp(40)
	scale := float32(math.Min(1, math.Min(float64(room.Dx())/float64(st.W), float64(room.Dy()-titleH)/float64(st.H))))
	w, h := int(float32(st.W)*scale), int(float32(st.H)*scale)
	frame := image.Rect(0, 0, w, h+titleH).Add(image.Pt(room.Min.X+(room.Dx()-w)/2, room.Min.Y+(room.Dy()-h-titleH)/2))
	content := image.Rect(frame.Min.X, frame.Min.Y+titleH, frame.Max.X, frame.Max.Y)
	a.stageAt = stageGeom{st: st, origin: content.Min, scale: scale}

	// the window: a heavy frame with a stamped title bar, then the program's own background
	shadow(gtx, frame, dp(6), 14)
	fillTex(gtx, texturesNow().iron, frame.Inset(-dp(4)), dp(8))
	bevel(gtx, frame.Inset(-dp(4)), dp(8), alpha(cIronHi, 220), alpha(cIronLo, 255))
	bar := image.Rect(frame.Min.X, frame.Min.Y, frame.Max.X, content.Min.Y)
	gradient(gtx, bar, dp(4), rgb(0x3d3833), rgb(0x24201d))
	_, tc := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return label(gtx, a.th, fSairaBold, 15, cBone, strings.ToUpper(st.Title))
	})
	at(gtx, image.Pt(bar.Min.X+dp(14), bar.Min.Y+dp(5)), tc)
	for i, c := range []color.NRGBA{cRust, cOchre, cPatina} { // three lamps
		cx := bar.Max.X - dp(18) - i*dp(18)
		paint.FillShape(gtx.Ops, c, clip.Ellipse(image.Rect(cx-dp(5), bar.Min.Y+dp(10), cx+dp(5), bar.Min.Y+dp(20))).Op(gtx.Ops))
	}
	fillRect(gtx, st.BG, content, 0)
	if st.Row >= 0 && a.sel == st.Row {
		glow(gtx, frame, dp(4), cEmber)
	}

	cl := pushClip(gtx, content)
	for _, e := range st.Elements {
		er := a.stageAt.rect(e)
		if d := a.drag; d != nil && d.Kind == "element" && d.Moved && d.Element.Row == e.Row {
			x, y := a.stageAt.toStage(d.At.X-d.Offset.X, d.At.Y-d.Offset.Y)
			x, y = max(0, min(x, st.W-e.W)), max(0, min(y, st.H-e.H))
			moved := *e
			moved.X, moved.Y = x, y
			fillRect(gtx, alpha(cSoot, 60), er, dp(3)) // where it was
			er = a.stageAt.rect(&moved)
		}
		a.drawElement(gtx, er, e, scale)
		if a.sel == e.Row || a.selElem == e.Name {
			glow(gtx, er, dp(3), cEmber)
		}
		if !e.Placed && e.Kind != "sprite" {
			_, nc := measure(gtx, func(gtx layout.Context) layout.Dimensions {
				return label(gtx, a.th, fSaira, 11, alpha(cOchre, 220), "placed by brick: drag to place")
			})
			at(gtx, image.Pt(er.Max.X+dp(6), er.Min.Y), nc)
		}
	}
	cl.Pop()

	// things that come and go: their look, under the window
	x := frame.Min.X
	for _, k := range st.Kinds {
		kr := image.Rect(x, frame.Max.Y+dp(14), x+max(dp(6), int(float32(k.W)*scale)), frame.Max.Y+dp(14)+max(dp(6), int(float32(k.H)*scale)))
		drawShape(gtx, kr, k.Shape, k.Colour)
		_, kc := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, a.th, fSaira, 14, cBone, k.Name+": come and go")
		})
		at(gtx, image.Pt(kr.Max.X+dp(8), kr.Min.Y-dp(4)), kc)
		x = kr.Max.X + dp(30) + textWidth(gtx, a.th, fSaira, 14, k.Name+": come and go")
	}
}

// drawElement: a thing as it'll look in brick's own window (bitwin's look), a little richer.
func (a *App) drawElement(gtx layout.Context, r image.Rectangle, e *Element, scale float32) {
	dp := gtx.Dp
	size := func(px float32) float32 { return float32(math.Max(9, float64(px*scale))) }
	words := func(c color.NRGBA, px float32, s string, centre bool) {
		_, call := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			l := label(gtx, a.th, fNoto, unitSp(size(px)), c, s)
			return l
		})
		tw := textWidth(gtx, a.th, fNoto, unitSp(size(px)), s)
		x := r.Min.X + dp(6)
		if centre {
			x = r.Min.X + (r.Dx()-tw)/2
		}
		at(gtx, image.Pt(x, r.Min.Y+(r.Dy()-int(size(px)*1.4))/2), call)
	}
	switch e.Kind {
	case "button":
		top, bottom := rgb(0x4b5466), rgb(0x394050)
		if e.HasColour {
			top, bottom = mix(e.Colour, cBone, 0.15), mix(e.Colour, cSoot, 0.3)
		}
		shadow(gtx, r, dp(4), 3)
		gradient(gtx, r, dp(5), top, bottom)
		bevel(gtx, r, dp(5), alpha(cBone, 70), alpha(cSoot, 180))
		txt := e.Words
		if txt == "" {
			txt = e.Name
		}
		words(rgb(0xf3f4f6), 15, txt, true)
	case "canvas", "3d view":
		fillRect(gtx, rgb(0x101217), r, 0)
		paint.FillShape(gtx.Ops, rgb(0x2e333d), clip.Stroke{Path: clip.Rect(r).Path(), Width: 1}.Op())
		words(alpha(cStone, 160), 12, e.Kind+" "+e.Name, false)
	case "text":
		c := rgb(0xe5e7eb)
		if e.HasColour {
			c = e.Colour
		}
		s := e.Words
		if s == "" {
			s = e.Name
		}
		words(c, 16, s, false)
	case "box":
		c := rgb(0x262a33)
		if e.HasColour {
			c = e.Colour
		}
		fillRect(gtx, c, r, dp(6))
		paint.FillShape(gtx.Ops, rgb(0x363c48), clip.Stroke{Path: clip.UniformRRect(r, dp(6)).Path(gtx.Ops), Width: 1}.Op())
	case "input box":
		fillRect(gtx, rgb(0x14161b), r, dp(4))
		paint.FillShape(gtx.Ops, rgb(0x454c59), clip.Stroke{Path: clip.UniformRRect(r, dp(4)).Path(gtx.Ops), Width: 1}.Op())
		words(alpha(cStone, 200), 14, e.Name+" …", false)
	case "menu":
		words(rgb(0xe5e7eb), 14, e.Name+" ▾", false)
	case "tabs":
		fillRect(gtx, rgb(0x23272f), r, 0)
		items := strings.FieldsFunc(e.Words, func(r rune) bool { return r == ',' })
		if len(items) == 0 {
			items = []string{e.Name}
		}
		words(rgb(0xaeb4be), 13, strings.Join(trimAll(items), "   │   "), false)
	case "sprite":
		drawShape(gtx, r, e.Shape, e.Colour)
	}
}

func drawShape(gtx layout.Context, r image.Rectangle, shape string, c color.NRGBA) {
	switch shape {
	case "circle", "oval", "dot":
		paint.FillShape(gtx.Ops, c, clip.Ellipse(r).Op(gtx.Ops))
	default:
		fillRect(gtx, c, r, 0)
	}
}

func trimAll(xs []string) []string {
	for i := range xs {
		xs[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(xs[i]), "and "))
	}
	return xs
}
