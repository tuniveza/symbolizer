package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The emblem: a small symbol lit like an ember: dim at the edges, brightest
// at the centre. Each day has its own family of shapes (diamonds, stars, suns
// and moons, flowers, rings, runes ...), and each run picks a fresh variation
// within it: a centre, a ring of dots, chevrons or arrows pointing in, and
// sometimes thin brackets round that, e.g. ⟨ › ◆ ‹ ⟩. Either side of the
// title it is mirrored round the title (left half + centre, title, centre +
// right half), and its halves wrap the SY block.

// emblemShapes is one family of shapes. Pairs are (left, right), both
// pointing in, toward the centre.
type emblemShapes struct {
	centres []rune
	inner   [][2]rune
	outer   [][2]rune
}

// Plain Unicode shapes that sit centred in a terminal cell (checked in kitty,
// 8 Dec 2026). Nerd Font ones leaned left in their cell, so the title looked lopsided.
var (
	dots     = [][2]rune{{'·', '·'}, {'•', '•'}, {'∙', '∙'}}
	chevrons = [][2]rune{{'›', '‹'}, {'❯', '❮'}, {'»', '«'}}
	arrows   = [][2]rune{{'▸', '◂'}, {'⊳', '⊲'}, {'⋗', '⋖'}}
	brackets = [][2]rune{{'⟨', '⟩'}, {'⦑', '⦒'}, {'⧼', '⧽'}, {'(', ')'}, {'⸢', '⸣'}}
)

func mix2(lists ...[][2]rune) [][2]rune {
	var out [][2]rune
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

var emblemFamilies = []emblemShapes{
	{centres: []rune("◆◇◈❖⬥"), inner: mix2(dots, chevrons, arrows), outer: mix2(brackets, dots)},                       // diamonds
	{centres: []rune("✦✧✶✷✸✹✻✼❋✵"), inner: mix2(dots, [][2]rune{{'⋆', '⋆'}}, chevrons), outer: mix2(brackets, dots)},   // stars
	{centres: []rune("★☆✪✫✬✭✮"), inner: mix2(dots, arrows), outer: mix2(brackets, [][2]rune{{'⋆', '⋆'}})},              // bright stars
	{centres: []rune("☀☼✺☉"), inner: mix2(dots, [][2]rune{{'☾', '☽'}}), outer: mix2(brackets, dots)},                   // suns and moons
	{centres: []rune("❀✿❁✾❃"), inner: mix2(dots, [][2]rune{{'◦', '◦'}}), outer: mix2(brackets, [][2]rune{{'⁖', '⁖'}})}, // flowers
	{centres: []rune("◉◎●○"), inner: mix2(dots, [][2]rune{{'◦', '◦'}}, arrows), outer: mix2(brackets, dots)},           // rings
	{centres: []rune("ᛟᛝ᛭ᚼ"), inner: mix2(dots, chevrons), outer: mix2(brackets, [][2]rune{{'⁘', '⁘'}})},               // runes
	{centres: []rune("⟡❖◈✧"), inner: mix2(arrows, chevrons), outer: mix2(brackets, [][2]rune{{'∴', '∴'}, {'⁙', '⁙'}})}, // ember sparks
}

type emblem struct {
	left, right []rune // read outwards-in on the left, inwards-out on the right
	centre      rune
}

// todaysFamily is the family of shapes for today: the same all day, a new one each day.
func todaysFamily(now time.Time) emblemShapes {
	y, m, d := now.Date()
	day := uint64(y*10000 + int(m)*100 + d)
	r := rand.New(rand.NewPCG(day, day*0x9E3779B97F4A7C15))
	return emblemFamilies[r.IntN(len(emblemFamilies))]
}

func newEmblem() emblem {
	r := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) // each run: a fresh variation of today's family
	sh := todaysFamily(time.Now())
	e := emblem{centre: sh.centres[r.IntN(len(sh.centres))]}
	if r.IntN(5) == 0 { // now and then the centre alone
		return e
	}
	in := sh.inner[r.IntN(len(sh.inner))]
	e.left, e.right = []rune{in[0]}, []rune{in[1]}
	if r.IntN(2) == 0 { // sometimes a second ring, never the same shape twice
		out := sh.outer[r.IntN(len(sh.outer))]
		if out != in {
			e.left = append([]rune{out[0]}, e.left...)
			e.right = append(e.right, out[1])
		}
	}
	return e
}

// ringColour lights the emblem like an ember: the centre in the accent, the
// next ring in the ember colour, the outer ring dimmer, toward the bar.
func ringColour(dist int) string {
	switch dist {
	case 0:
		return cAccent
	case 1:
		return cEmber
	}
	c := toRGB(cGradient[0]).mix(toRGB(cDim), 0.45)
	return fmt.Sprintf("#%02x%02x%02x", int(c.r), int(c.g), int(c.b))
}

// paint draws one shape, dist rings out from the centre.
func (e emblem) paint(ch rune, dist int, bg string) string {
	fg := ringColour(dist)
	if bg == blockFill() { // inside a block: sunk a little into the fill, so it does not shout
		c := toRGB(fg).mix(toRGB(bg), 0.4)
		fg = fmt.Sprintf("#%02x%02x%02x", int(c.r), int(c.g), int(c.b))
	}
	return lipgloss.NewStyle().Foreground(hex(fg)).Background(hex(bg)).Render(string(ch))
}

// halves gives the left and right parts (without the centre).
func (e emblem) halves(bg string) (string, string) {
	var l, r strings.Builder
	for i, ch := range e.left {
		l.WriteString(e.paint(ch, len(e.left)-i, bg))
	}
	for i, ch := range e.right {
		r.WriteString(e.paint(ch, i+1, bg))
	}
	return l.String(), r.String()
}

// full is the whole emblem.
func (e emblem) full(bg string) string {
	l, r := e.halves(bg)
	return l + e.paint(e.centre, 0, bg) + r
}

// around puts text between the emblem's two halves, mirrored: the left half
// and centre, the text, then the centre and right half, so the right side is
// the left side flipped.
func (e emblem) around(text, gap, bg string) string {
	l, r := e.halves(bg)
	c := e.paint(e.centre, 0, bg)
	return l + c + gap + text + gap + c + r
}

// wrap puts text in the middle of the emblem, where its centre would be.
func (e emblem) wrap(text, bg string, textStyle lipgloss.Style) string {
	l, r := e.halves(bg)
	sp := lipgloss.NewStyle().Background(hex(bg)).Render(" ")
	return l + sp + textStyle.Background(hex(bg)).Render(text) + sp + r
}

// blockFill is the soft fill of the SY and mode blocks: the bar colour with a
// little ember in it (calmer than a solid orange pill).
func blockFill() string {
	c := toRGB(cStatusBG).mix(toRGB(cEmber), 0.20)
	return fmt.Sprintf("#%02x%02x%02x", int(c.r), int(c.g), int(c.b))
}

// block puts content in a block with rounded ends (Nerd Font caps), sitting
// on a bar of colour outer.
func block(content, outer string) string {
	fill := blockFill()
	cap := lipgloss.NewStyle().Foreground(hex(fill)).Background(hex(outer))
	l, r := icon("\ue0b6", ""), icon("\ue0b4", "")
	pad := lipgloss.NewStyle().Background(hex(fill)).Render(" ")
	if l == "" {
		return pad + content + pad
	}
	return cap.Render(l) + content + cap.Render(r)
}

// syBlock is "SY" inside the emblem, in a block.
func (m *Model) syBlock(outer string) string {
	text := lipgloss.NewStyle().Foreground(hex(cAccent)).Bold(true)
	return block(m.emblem.wrap("SY", blockFill(), text), outer)
}
