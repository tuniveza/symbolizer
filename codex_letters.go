package main

// codex_letters.go — big Codex letters in real fonts (20 Nov 2026, owner
// asked: "fix the pixelated fonts and make them like proper fonts").
//
// In kitty, a line of big words is drawn with a real font (Noto Serif,
// Noto Sans, the maths font for script, fraktur and double …) into a
// picture, and the picture is shown with kitty's Unicode placeholders: each
// cell holds U+10EEEE with two marks saying which row and column of the
// picture it shows, and the cell's colour says which picture. To the screen
// that is still one normal cell, so pages, page turns and moving things all
// keep working. Outside kitty (and in tests) the block letters of
// codex_bigfont.go stay.

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/unix"
)

// codexRealFonts: real fonts are possible here (kitty; SY_REAL_FONTS=0 turns
// them off). Tests turn it off in TestMain.
var codexRealFonts = os.Getenv("KITTY_WINDOW_ID") != "" && os.Getenv("SY_REAL_FONTS") != "0"

// codexRealNow is on while Codex mode's own view is drawn: the Design board
// and others keep block letters (they change cell colours, which would
// break the picture a cell points at).
var codexRealNow bool

// syProgram is the running program (main.go), so pictures drawn during View
// can be sent to the terminal straight after.
var syProgram *tea.Program

type codexLettersMsg struct{}

// codexLetterImg is one line of words drawn as a picture.
type codexLetterImg struct {
	id         int
	cols, rows int
	xs         []float64 // where each letter starts, in pixels (one more: the end)
	padPx      float64
	cellW      int
	used       int // the frame it was last shown in
}

var codexLetters = struct {
	sync.Mutex
	imgs    map[string]*codexLetterImg
	next    int
	frame   int
	pending []string // escape codes not sent yet
	asked   bool     // a codexLettersMsg is on its way
	cellW   int
	cellH   int
}{imgs: map[string]*codexLetterImg{}, next: 1}

// codexLettersReady says whether big letters should be real-font pictures
// now, and reads the cell size in pixels once per frame.
func codexLettersBegin() {
	if !codexRealFonts {
		codexRealNow = false
		return
	}
	L := &codexLetters
	L.Lock()
	defer L.Unlock()
	L.frame++
	if ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 && ws.Xpixel > 0 {
		L.cellW, L.cellH = int(ws.Xpixel)/int(ws.Col), int(ws.Ypixel)/int(ws.Row)
	}
	codexRealNow = L.cellW > 0 && L.cellH > 0 && codexFontsLoad()
}

// codexLettersEnd asks for the pictures drawn this frame to be sent.
func codexLettersEnd() {
	codexRealNow = false
	L := &codexLetters
	L.Lock()
	defer L.Unlock()
	if len(L.imgs) > 300 { // forget pictures not shown for a while
		for k, im := range L.imgs {
			if L.frame-im.used > 50 {
				L.pending = append(L.pending, fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", im.id))
				delete(L.imgs, k)
			}
		}
	}
	if len(L.pending) > 0 && !L.asked && syProgram != nil {
		L.asked = true
		go syProgram.Send(codexLettersMsg{})
	}
}

// codexLettersCmd sends the waiting pictures to the terminal.
func codexLettersCmd() tea.Cmd {
	L := &codexLetters
	L.Lock()
	defer L.Unlock()
	L.asked = false
	if len(L.pending) == 0 {
		return nil
	}
	s := strings.Join(L.pending, "")
	L.pending = nil
	return tea.Raw(s)
}

// ---- fonts ---------------------------------------------------------------------------------

// codexRealFace is how one of the 16 Codex fonts is drawn for real: the font
// it uses (a fontconfig name), whether its words first go through the
// Unicode letters of codex_fx.go (script, fraktur …), and its tricks.
type codexRealFace struct {
	name      string
	unicode   bool
	smallCaps bool
	track     float64 // extra room between letters, in ems
	flip      bool
}

var codexRealFaces = [16]codexRealFace{
	{name: "Noto Serif"},                         // plain
	{name: "Noto Serif:bold"},                    // bold
	{name: "Noto Serif:italic"},                  // italic
	{name: "Noto Serif:bold:italic"},             // bold italic
	{name: "Noto Sans Math", unicode: true},      // script
	{name: "Noto Sans Math", unicode: true},      // bold script
	{name: "Noto Sans Math", unicode: true},      // fraktur
	{name: "Noto Sans Math", unicode: true},      // double
	{name: "monospace"},                          // mono
	{name: "Noto Sans"},                          // sans
	{name: "Noto Sans:bold"},                     // sans bold
	{name: "Noto Serif", smallCaps: true},        // small caps
	{name: "Noto Serif", track: 0.45},            // wide
	{name: "DejaVu Sans", unicode: true},         // circled
	{name: "Noto Sans Symbols 2", unicode: true}, // squared
	{name: "Noto Serif", flip: true},             // upside down
}

// codexFallbacks cover letters the chosen font lacks.
var codexFallbacks = []string{"Noto Sans Math", "DejaVu Sans", "Noto Sans Symbols 2", "Noto Sans Symbols", "Noto Sans"}

var codexFonts2 = struct {
	once  sync.Once
	ok    bool
	files map[string]*sfnt.Font
	faces map[string]font.Face
}{files: map[string]*sfnt.Font{}, faces: map[string]font.Face{}}

// codexFontsLoad finds and reads the fonts (once). False: none found, so
// the block letters stay.
func codexFontsLoad() bool {
	F := &codexFonts2
	F.once.Do(func() {
		names := append([]string{}, codexFallbacks...)
		for _, f := range codexRealFaces {
			names = append(names, f.name)
		}
		for _, n := range names {
			if _, seen := F.files[n]; seen {
				continue
			}
			F.files[n] = nil
			out, err := exec.Command("fc-match", "-f", "%{file}", n).Output()
			if err != nil || len(out) == 0 {
				continue
			}
			data, err := os.ReadFile(string(out))
			if err != nil {
				continue
			}
			if f, err := opentype.Parse(data); err == nil {
				F.files[n] = f
				F.ok = true
			}
		}
	})
	return F.ok
}

// codexFace is font name at px pixels (kept).
func codexFace(name string, px float64) font.Face {
	F := &codexFonts2
	f := F.files[name]
	if f == nil {
		return nil
	}
	key := fmt.Sprintf("%s|%.2f", name, px)
	if fc, ok := F.faces[key]; ok {
		return fc
	}
	fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	if len(F.faces) > 200 {
		F.faces = map[string]font.Face{}
	}
	F.faces[key] = fc
	return fc
}

// codexHas says whether font name has a letter for r.
func codexHas(name string, r rune) bool {
	f := codexFonts2.files[name]
	if f == nil {
		return false
	}
	var b sfnt.Buffer
	i, err := f.GlyphIndex(&b, r)
	return err == nil && i != 0
}

// codexGlyph is one letter to draw: in which font, how big (1 or the small
// caps' smaller size).
type codexGlyph struct {
	r     rune
	font  string
	scale float64
	src   int // the letter of the words it stands for
}

// codexGlyphs turns words into letters with their fonts.
func codexGlyphs(words []rune, cf int) []codexGlyph {
	face := codexRealFaces[(cf%16+16)%16]
	var out []codexGlyph
	add := func(r rune, scale float64, src int) {
		name := face.name
		if !codexHas(name, r) {
			name = ""
			for _, fb := range codexFallbacks {
				if codexHas(fb, r) {
					name = fb
					break
				}
			}
		}
		out = append(out, codexGlyph{r, name, scale, src})
	}
	for i, r := range words {
		switch {
		case face.unicode:
			for _, u := range codexFont(string(r), cf) {
				add(u, 1, i)
			}
		case face.smallCaps && r != ' ' && strings.ToUpper(string(r)) != string(r):
			for _, u := range strings.ToUpper(string(r)) {
				add(u, 0.78, i)
			}
		default:
			add(r, 1, i)
		}
	}
	return out
}

// ---- drawing a line --------------------------------------------------------------------------

// codexLetterLine is words in Codex font cf as a picture rows cells tall, at
// most maxCols cells wide, in colour ink: made (and queued for the terminal)
// the first time, kept after. Nil: it cannot be drawn this way.
func codexLetterLine(words []rune, cf, rows, maxCols int, ink string) *codexLetterImg {
	L := &codexLetters
	L.Lock()
	defer L.Unlock()
	cw, ch := L.cellW, L.cellH
	if cw <= 0 || ch <= 0 || rows <= 0 || maxCols <= 0 || len(words) == 0 {
		return nil
	}
	key := fmt.Sprintf("%d|%d|%d|%s|%d|%d|%s", cf, rows, maxCols, ink, cw, ch, string(words))
	if im, ok := L.imgs[key]; ok {
		im.used = L.frame
		return im
	}
	face := codexRealFaces[(cf%16+16)%16]
	gs := codexGlyphs(words, cf)
	H := float64(rows * ch)
	em := H * 0.86
	measure := func(em float64) ([]float64, float64) {
		xs := make([]float64, len(words)+1)
		x := 0.0
		for i := range xs {
			xs[i] = -1
		}
		var prev codexGlyph
		for gi, g := range gs {
			if xs[g.src] < 0 {
				xs[g.src] = x
			}
			fc := codexFace(g.font, em*g.scale)
			adv := em * 0.5
			if fc != nil {
				if a, ok := fc.GlyphAdvance(g.r); ok {
					adv = float64(a) / 64
				}
				if gi > 0 && prev.font == g.font && prev.scale == g.scale {
					x += float64(fc.Kern(prev.r, g.r)) / 64
				}
			}
			x += adv + face.track*em
			prev = g
		}
		end := x - face.track*em
		xs[len(words)] = end
		for i := len(words) - 1; i >= 0; i-- { // letters with no glyph of their own
			if xs[i] < 0 {
				xs[i] = xs[i+1]
			}
		}
		return xs, end
	}
	xs, width := measure(em)
	pad := float64(cw) / 2
	if room := float64(maxCols*cw) - 2*pad; width > room && width > 0 { // too wide: smaller, to fit
		em *= room / width
		xs, width = measure(em)
	}
	cols := min(int(math.Ceil((width+2*pad)/float64(cw))), maxCols)
	if cols <= 0 || cols > len(codexDiacritics) || rows > len(codexDiacritics) {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, cols*cw, rows*ch))
	inkC := rgbaOf(ink)
	src := image.NewUniform(inkC)
	base := H - em*0.26 // room under the line for g, p, y
	var prev codexGlyph
	x := pad
	for gi, g := range gs {
		fc := codexFace(g.font, em*g.scale)
		if fc == nil {
			x += em*0.5 + face.track*em
			continue
		}
		if gi > 0 && prev.font == g.font && prev.scale == g.scale {
			x += float64(fc.Kern(prev.r, g.r)) / 64
		}
		d := font.Drawer{Dst: img, Src: src, Face: fc, Dot: fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(base * 64)}}
		d.DrawString(string(g.r))
		if a, ok := fc.GlyphAdvance(g.r); ok {
			x += float64(a) / 64
		} else {
			x += em * 0.5
		}
		x += face.track * em
		prev = g
	}
	if face.flip {
		img = codexTurnOver(img)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	id := 0x5c0000 + L.next // sy's own pictures: never 0 in any byte that matters
	L.next = L.next%0xffff + 1
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	var sb strings.Builder
	for i := 0; i < len(b64); i += 4096 {
		end := min(i+4096, len(b64))
		more := 1
		if end == len(b64) {
			more = 0
		}
		if i == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,U=1,f=100,i=%d,c=%d,r=%d,q=2,m=%d;%s\x1b\\", id, cols, rows, more, b64[i:end])
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, b64[i:end])
		}
	}
	L.pending = append(L.pending, sb.String())
	if face.flip { // turned over: the letters run the other way
		for i := range xs {
			xs[i] = width - xs[i]
		}
	}
	im := &codexLetterImg{id: id, cols: cols, rows: rows, xs: xs, padPx: pad, cellW: cw, used: L.frame}
	L.imgs[key] = im
	return im
}

// codexTurnOver turns a picture upside down.
func codexTurnOver(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.SetRGBA(b.Dx()-1-x, b.Dy()-1-y, src.RGBAAt(x, y))
		}
	}
	return dst
}

// cell is what the cell at column col, row row of the picture holds.
func (im *codexLetterImg) cell(col, row int) (string, string) {
	return string([]rune{0x10EEEE, codexDiacritics[row], codexDiacritics[col]}), fmt.Sprintf("#%06x", im.id)
}

// colAt is the column of the picture where letter i of its words starts.
func (im *codexLetterImg) colAt(i int) int {
	i = min(max(i, 0), len(im.xs)-1)
	return int(math.Round((im.xs[i] + im.padPx) / float64(im.cellW)))
}

// codexIsPlaceholder says whether cell content g is part of a picture.
func codexIsPlaceholder(g string) bool { return strings.HasPrefix(g, "\U0010EEEE") }

// cvPlace puts a picture's cell at (x, y), on the colour already there.
func cvPlace(cv *boardCanvas, x, y int, g, idCol string) {
	if x < 0 || y < 0 || x >= cv.Width() || y >= cv.Height() {
		return
	}
	cell := cv.Lines[y][x]
	cell.Content, cell.Width = g, 1
	cell.Style.Fg = rgbaOf(idCol)
	cell.Style.Attrs = 0
	cv.Lines[y][x] = cell
}

// codexRealLine is a line of words at size as a real-font picture per rows
// tall and at most w wide, when real fonts are on now (else nil).
func codexRealLine(words []rune, size, font, per, w int, ink string) *codexLetterImg {
	if !codexRealNow || size <= 1 || len(words) == 0 {
		return nil
	}
	return codexLetterLine(words, font, per, w, ink)
}

// drawAt puts the picture's cells with its top left at (x, y), rows at most.
func (im *codexLetterImg) drawAt(cv *boardCanvas, x, y, rows int) {
	for ry := 0; ry < min(rows, im.rows); ry++ {
		for cx := 0; cx < im.cols; cx++ {
			g, id := im.cell(cx, ry)
			cvPlace(cv, x+cx, y+ry, g, id)
		}
	}
}

// codexRealText draws a big text thing in real fonts (when it is big and
// real fonts are on): each line a picture, its cells going through put so
// the thing's animation still moves them. False: not drawn this way.
func (m *Model) codexRealText(e *codexEl, l codexLook, x, y, w, h int, fg, paper string,
	put func(lx, ly int, g, cfg, cbg string, attrs uint8, ew, eh int)) bool {
	if !codexRealNow {
		return false
	}
	head := 0
	if e.Head > 0 && strings.TrimSpace(l.text) != "" {
		head = 1
	}
	lay := codexLay([]rune(l.text), l.font, l.size, w, min(w, codexReadW), h-head)
	if lay.size <= 1 || len(lay.lines) == 0 {
		return false
	}
	per := codexRowsPer(lay.size)
	ink := fg
	if l.ghost {
		ink = mixHex(fg, paper, 0.6)
	}
	type placed struct {
		im *codexLetterImg
		ox int
	}
	var ims []placed
	bw := 0
	for _, ln := range lay.lines {
		im := codexLetterLine(trimSpaces(ln.s), l.font, per, w, ink)
		if im == nil {
			return false
		}
		ims = append(ims, placed{im: im})
		bw = max(bw, im.cols)
	}
	// The block of lines sits at the slot's left, middle or right; each line
	// lined up inside it (as codexTextRows' rows are).
	bx := codexAlign(e.Align, w, bw)
	c := m.cx()
	minX, maxX := w, 0
	n := 0
	for i, p := range ims {
		ty := i * per
		if ty+per > h {
			break
		}
		ox := bx + codexAlign(e.Align, bw, p.im.cols)
		minX, maxX = min(minX, ox), max(maxX, ox+p.im.cols)
		for ry := 0; ry < per; ry++ {
			for cx := 0; cx < p.im.cols; cx++ {
				g, id := p.im.cell(cx, ry)
				put(ox+cx, ty+ry, g, id, "", 0, w, h)
			}
		}
		n = ty + per
	}
	if e.Head > 0 && maxX > minX && n < h {
		rule := codexHeadRule(e.Head)
		for rx := minX; rx < maxX; rx++ {
			put(rx, n, rule, mixHex(fg, paper, 0.35), "", 0, w, h)
		}
		n++
	}
	if maxX > minX {
		c.rects[e.ID] = [4]int{x + minX, y, maxX - minX, n}
	}
	return true
}
