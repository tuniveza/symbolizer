package main

// The look: a factory floor. Brick walls, brushed iron plates held by rivets, slate and stone,
// copper rails with a little patina, and the ember glow of the forge on whatever is chosen.
// Every texture is made here, once, from noise: nothing is downloaded or shipped.

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// The palette: mineral and natural, with the forge's fire as the only bright thing.
var (
	cSoot      = rgb(0x14100e) // the darkest: soot in the mortar
	cIron      = rgb(0x2a2724) // iron plate
	cIronHi    = rgb(0x48433d) // its lit edge
	cIronLo    = rgb(0x0f0d0c) // its shadow edge
	cSlate     = rgb(0x24272b) // slate: the stage floor
	cStone     = rgb(0x8a8075) // limestone: quiet text
	cBone      = rgb(0xe9dfcf) // bone white: text
	cBrick     = rgb(0x8e3a26) // brick red
	cBrickDark = rgb(0x5a2214)
	cCopper    = rgb(0xb8733d) // copper rails
	cPatina    = rgb(0x5f9c86) // verdigris: "it builds"
	cEmber     = rgb(0xff6a1f) // the forge
	cEmberHot  = rgb(0xffb347) // white-hot
	cRust      = rgb(0xc4452b) // trouble
	cOchre     = rgb(0xd29a3a) // a hint
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

// ---- fonts ----

// Typefaces by role: "Saira" (condensed, stamped on metal: labels and titles), "Noto" (the program's words).
func loadFonts() []font.FontFace {
	var faces []font.FontFace
	add := func(path, name string, weight font.Weight) {
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		got, err := opentype.ParseCollection(data)
		if err != nil {
			return
		}
		for _, f := range got {
			f.Font.Typeface = font.Typeface(name)
			f.Font.Weight = weight
			faces = append(faces, f)
		}
	}
	home, _ := os.UserHomeDir()
	saira := home + "/.local/share/fonts/SairaCondensed/SairaCondensed-"
	add(saira+"Medium.ttf", "Saira", font.Normal)
	add(saira+"SemiBold.ttf", "Saira", font.SemiBold)
	add(saira+"Bold.ttf", "Saira", font.Bold)
	add(saira+"ExtraBold.ttf", "Saira", font.ExtraBold)
	add("/usr/share/fonts/noto/NotoSans-Regular.ttf", "Noto", font.Normal)
	add("/usr/share/fonts/noto/NotoSans-Medium.ttf", "Noto", font.Medium)
	add("/usr/share/fonts/noto/NotoSans-Bold.ttf", "Noto", font.Bold)
	return append(faces, gofont.Collection()...) // the fallback for anything missing
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(loadFonts()))
	th.Palette.Fg, th.Palette.Bg = cBone, cIron
	th.Palette.ContrastBg, th.Palette.ContrastFg = cEmber, cSoot
	th.Face = "Noto"
	return th
}

var (
	fSaira     = font.Font{Typeface: "Saira", Weight: font.SemiBold}
	fSairaBold = font.Font{Typeface: "Saira", Weight: font.ExtraBold}
	fNoto      = font.Font{Typeface: "Noto"}
	fNotoBold  = font.Font{Typeface: "Noto", Weight: font.Bold}
)

// label draws text; it returns its size.
func label(gtx layout.Context, th *material.Theme, f font.Font, size unit.Sp, c color.NRGBA, s string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{} // as big as its words, not as big as the room
	l := material.Label(th, size, s)
	l.Font, l.Color, l.MaxLines = f, c, 1
	return l.Layout(gtx)
}

// measure: how big a widget would be, without drawing it (and the recording, to draw it later).
func measure(gtx layout.Context, w layout.Widget) (layout.Dimensions, op.CallOp) {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return d, m.Stop()
}

// at draws a recorded call at an offset.
func at(gtx layout.Context, p image.Point, c op.CallOp) {
	defer op.Offset(p).Push(gtx.Ops).Pop()
	c.Add(gtx.Ops)
}

// ---- textures, made once ----

type textures struct {
	wall, iron, slate, ironDark paint.ImageOp
}

var tex *textures

func texturesNow() *textures {
	if tex == nil {
		r := rand.New(rand.NewSource(1795))
		tex = &textures{
			wall:     paint.NewImageOp(brickWall(r, 1024, 768)),
			iron:     paint.NewImageOp(brushedIron(r, 1024, 512, cIron)),
			ironDark: paint.NewImageOp(brushedIron(r, 1024, 512, mix(cIron, cSoot, 0.45))),
			slate:    paint.NewImageOp(slateFloor(r, 1024, 1024)),
		}
	}
	return tex
}

// value noise, smooth, 0..1
type noise struct{ g [256]float64 }

func newNoise(r *rand.Rand) *noise {
	n := &noise{}
	for i := range n.g {
		n.g[i] = r.Float64()
	}
	return n
}

func (n *noise) at(x, y float64) float64 {
	xi, yi := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-math.Floor(x), y-math.Floor(y)
	h := func(a, b int) float64 { return n.g[(a*73+b*179+(a*b)%251)&255] }
	s := func(t float64) float64 { return t * t * (3 - 2*t) }
	a, b := h(xi, yi), h(xi+1, yi)
	c, d := h(xi, yi+1), h(xi+1, yi+1)
	return (a+(b-a)*s(fx))*(1-s(fy)) + (c+(d-c)*s(fx))*s(fy)
}

func (n *noise) fbm(x, y float64) float64 {
	v, amp, f := 0.0, 0.5, 1.0
	for i := 0; i < 5; i++ {
		v += amp * n.at(x*f, y*f)
		amp, f = amp/2, f*2.03
	}
	return v
}

func shade(c color.NRGBA, k float64) color.RGBA {
	cl := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v))) }
	return color.RGBA{R: cl(float64(c.R) * k), G: cl(float64(c.G) * k), B: cl(float64(c.B) * k), A: 255}
}

// brickWall: old fired bricks in running bond, each its own clay, soot-dark mortar, darkened for a backdrop.
func brickWall(r *rand.Rand, w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	n := newNoise(r)
	bw, bh, mortar := 96, 34, 4
	clays := []color.NRGBA{rgb(0x6e2c1c), rgb(0x7a3420), rgb(0x5e2617), rgb(0x84402a), rgb(0x693022), rgb(0x55241a)}
	tint := map[[2]int]color.NRGBA{}
	for y := 0; y < h; y++ {
		row := y / bh
		off := 0
		if row%2 == 1 {
			off = bw / 2
		}
		for x := 0; x < w; x++ {
			col := (x + off) / bw
			lx, ly := (x+off)%bw, y%bh
			grain := n.fbm(float64(x)/9, float64(y)/9)
			if lx < mortar || ly < mortar {
				img.SetRGBA(x, y, shade(rgb(0x2a221c), 0.55+0.5*grain))
				continue
			}
			key := [2]int{col, row}
			c, ok := tint[key]
			if !ok {
				c = clays[r.Intn(len(clays))]
				tint[key] = c
			}
			edge := 1.0
			if lx < mortar+3 || ly < mortar+3 {
				edge = 1.18 // the lit top-left arris
			} else if lx > bw-4 || ly > bh-4 {
				edge = 0.78
			}
			pit := 1.0
			if n.at(float64(x)/2.1, float64(y)/2.1) > 0.86 {
				pit = 0.7
			}
			k := (0.62 + 0.55*grain) * edge * pit * 0.42 // a dim backdrop: the plates sit in front of it
			img.SetRGBA(x, y, shade(c, k))
		}
	}
	return img
}

// brushedIron: long horizontal brush strokes, a faint mill-scale mottle.
func brushedIron(r *rand.Rand, w, h int, base color.NRGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	n := newNoise(r)
	streak := make([]float64, h)
	for y := range streak {
		streak[y] = r.Float64()
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s := 0.5*streak[y] + 0.5*n.at(float64(x)/140, float64(y)/1.2)
			mottle := n.fbm(float64(x)/60, float64(y)/60)
			img.SetRGBA(x, y, shade(base, 0.82+0.22*s+0.18*(mottle-0.5)))
		}
	}
	return img
}

// slateFloor: cleft slate, cool grey-green with darker veins.
func slateFloor(r *rand.Rand, w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	n := newNoise(r)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := n.fbm(float64(x)/80+0.3*float64(y)/200, float64(y)/26)
			vein := math.Abs(math.Sin((float64(x)/70 + v*6)))
			k := 0.78 + 0.35*v - 0.12*math.Pow(1-vein, 6)
			img.SetRGBA(x, y, shade(cSlate, k))
		}
	}
	return img
}

// ---- drawing materials ----

// fillTex covers rect with a texture, tiled (never scaled, so the grain stays crisp).
func fillTex(gtx layout.Context, t paint.ImageOp, r image.Rectangle, radius int) {
	defer clip.UniformRRect(r, radius).Push(gtx.Ops).Pop()
	size := t.Size()
	for y := r.Min.Y; y < r.Max.Y; y += size.Y {
		for x := r.Min.X; x < r.Max.X; x += size.X {
			stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			t.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			stack.Pop()
		}
	}
}

func fillRect(gtx layout.Context, c color.NRGBA, r image.Rectangle, radius int) {
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, radius).Op(gtx.Ops))
}

func gradient(gtx layout.Context, r image.Rectangle, radius int, top, bottom color.NRGBA) {
	defer clip.UniformRRect(r, radius).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(r.Min.Y)), Color1: top, Stop2: f32.Pt(0, float32(r.Max.Y)), Color2: bottom}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// shadow: a soft drop shadow under a plate (a few widening, fading layers).
func shadow(gtx layout.Context, r image.Rectangle, radius, depth int) {
	for i := depth; i > 0; i-- {
		a := uint8(70 / depth)
		fillRect(gtx, alpha(cSoot, a), r.Add(image.Pt(0, i/2+1)).Inset(-i), radius+i)
	}
}

// bevel: the lit top edge and the dark bottom edge of a plate.
func bevel(gtx layout.Context, r image.Rectangle, radius int, hi, lo color.NRGBA) {
	stroke := func(c color.NRGBA, rr image.Rectangle) {
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: clip.UniformRRect(rr, radius).Path(gtx.Ops), Width: 1.2}.Op())
	}
	stroke(lo, r.Add(image.Pt(0, 1)))
	stroke(hi, r)
}

// rivet: a domed rivet head with a highlight.
func rivet(gtx layout.Context, p image.Point, size int) {
	r := image.Rectangle{Min: p.Sub(image.Pt(size/2, size/2)), Max: p.Add(image.Pt(size/2, size/2))}
	paint.FillShape(gtx.Ops, alpha(cSoot, 160), clip.Ellipse(r.Add(image.Pt(0, 1))).Op(gtx.Ops))
	defer clip.Ellipse(r).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(float32(r.Min.X), float32(r.Min.Y)), Color1: rgb(0x8d857b),
		Stop2: f32.Pt(float32(r.Max.X), float32(r.Max.Y)), Color2: rgb(0x2b2622)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// plate: a riveted iron plate, the panels everything sits on.
func plate(gtx layout.Context, r image.Rectangle, dark bool) {
	t := texturesNow()
	shadow(gtx, r, 6, 6)
	if dark {
		fillTex(gtx, t.ironDark, r, 6)
	} else {
		fillTex(gtx, t.iron, r, 6)
	}
	bevel(gtx, r, 6, alpha(cIronHi, 200), alpha(cIronLo, 220))
	if r.Dx() > 60 && r.Dy() > 40 {
		in := 9
		for _, p := range []image.Point{{r.Min.X + in, r.Min.Y + in}, {r.Max.X - in, r.Min.Y + in},
			{r.Min.X + in, r.Max.Y - in}, {r.Max.X - in, r.Max.Y - in}} {
			rivet(gtx, p, 7)
		}
	}
}

// glow: the forge's light round something chosen.
func glow(gtx layout.Context, r image.Rectangle, radius int, c color.NRGBA) {
	for i := 10; i > 0; i -= 2 {
		paint.FillShape(gtx.Ops, alpha(c, uint8(22-i*2)), clip.Stroke{Path: clip.UniformRRect(r.Inset(-i), radius+i).Path(gtx.Ops), Width: 2}.Op())
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: clip.UniformRRect(r, radius).Path(gtx.Ops), Width: 1.6}.Op())
}

// copperRail: a thin copper rule with a highlight, between sections.
func copperRail(gtx layout.Context, x0, x1, y int) {
	fillRect(gtx, alpha(cSoot, 180), image.Rect(x0, y+1, x1, y+3), 1)
	gradient(gtx, image.Rect(x0, y-1, x1, y+2), 1, mix(cCopper, cEmberHot, 0.25), mix(cCopper, cSoot, 0.4))
}

// stamped: a label struck into metal (dark below, light above).
func stamped(gtx layout.Context, th *material.Theme, p image.Point, size unit.Sp, c color.NRGBA, s string) layout.Dimensions {
	d, call := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return label(gtx, th, fSairaBold, size, c, s)
	})
	_, under := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		return label(gtx, th, fSairaBold, size, alpha(cSoot, 200), s)
	})
	at(gtx, p.Add(image.Pt(0, 1)), under)
	at(gtx, p, call)
	return d
}

// ---- small helpers ----

type fontT = font.Font
type colourT = color.NRGBA

func unitSp(v float32) unit.Sp { return unit.Sp(v) }

func offsetPush(gtx layout.Context, p image.Point) op.TransformStack { return op.Offset(p).Push(gtx.Ops) }

func clipRect(gtx layout.Context, r image.Rectangle) clip.Stack { return clip.Rect(r).Push(gtx.Ops) }

func keyFocus(tag event.Tag) key.FocusCmd { return key.FocusCmd{Tag: tag} }

// lamp: an indicator lamp, lit, with a glass highlight.
func lamp(gtx layout.Context, centre image.Point, r int, c color.NRGBA) {
	for i := 3; i > 0; i-- {
		paint.FillShape(gtx.Ops, alpha(c, uint8(30/i)), clip.Ellipse(image.Rect(centre.X-r-i*2, centre.Y-r-i*2, centre.X+r+i*2, centre.Y+r+i*2)).Op(gtx.Ops))
	}
	paint.FillShape(gtx.Ops, mix(c, cSoot, 0.35), clip.Ellipse(image.Rect(centre.X-r, centre.Y-r, centre.X+r, centre.Y+r)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, c, clip.Ellipse(image.Rect(centre.X-r+2, centre.Y-r+2, centre.X+r-2, centre.Y+r-2)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, alpha(cBone, 150), clip.Ellipse(image.Rect(centre.X-r/2, centre.Y-r+3, centre.X, centre.Y-r/3)).Op(gtx.Ops))
}

// fitText: s cut (with …) so it's at most maxW wide in that font.
func fitText(gtx layout.Context, th *material.Theme, f font.Font, size unit.Sp, s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if textWidthT(gtx, th, f, size, s) <= maxW {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi { // the longest start that fits with its …
		mid := (lo + hi + 1) / 2
		if textWidthT(gtx, th, f, size, string(r[:mid])+"…") <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

func textWidthT(gtx layout.Context, th *material.Theme, f font.Font, size unit.Sp, s string) int {
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = 1 << 20
	d, _ := measure(gtx, func(gtx layout.Context) layout.Dimensions { return label(gtx, th, f, size, cBone, s) })
	return d.Size.X
}
