package main

// The stage: the program's window and what's in it, read from its lines, so each thing can be drawn as
// what it is (a button looks like a button) and moved by hand (which writes "at X Y" into its line).

import (
	"fmt"
	"image/color"
	"regexp"
	"strconv"
	"strings"
)

type Stage struct {
	Title    string
	W, H     int
	BG       color.NRGBA
	Game     bool
	Row      int // the line that makes the window (-1: none, the window opens by itself)
	Elements []*Element
	Kinds    []*Element // things that come and go (bullets are yellow dots): drawn as a sample, not placed
}

type Element struct {
	Kind, Name, Words string
	X, Y, W, H         int
	Placed, Sized      bool // its line says where it goes / how big
	Colour             color.NRGBA
	HasColour          bool
	Row                int
	Shape              string // sprites: square, circle, dot, oval
}

var (
	reWindow = regexp.MustCompile(`(?i)^open (?:a |the )?window(?: called ([^,]+?))?(?:,?\s*(\d+) by (\d+))?(?:,?\s*in ([a-z ]+?))?\.?$`)
	reGame   = regexp.MustCompile(`(?i)^(?:make|start|create|open) a game(?: called ([^,]+?))?(?:,?\s*(\d+) by (\d+))?(?: in ([a-z ]+?))?\.?$`)
	reMake   = regexp.MustCompile(`(?i)^(?:make|add|put|create) (?:a |an )?(button|canvas|text|label|box|panel|input box|text box|menu|tabs|3d view)s? called ([a-z]\w*)(.*)$`)
	reSprite = regexp.MustCompile(`(?i)^(?:the |a |an )?([a-z]\w*) is (?:a |an )?(?:([a-z ]+?) )?(square|box|rectangle|block|circle|ball|oval|disc|dot|spot)(?: (\d+) by (\d+))?(?: at (-?\d+) (-?\d+))?\.?$`)
	reLook   = regexp.MustCompile(`(?i)^([a-z]+) are (?:([a-z ]+?) )?(square|box|rectangle|block|circle|ball|oval|disc|dot|spot)e?s(?: (\d+) by (\d+))?\.?$`)
	reAt     = regexp.MustCompile(`(?i)\bat (-?\d+)(?:,?\s*|\s+and\s+)(-?\d+)`)
	reSize   = regexp.MustCompile(`(?i)\b(\d+) by (\d+)`)
	reSaying = regexp.MustCompile(`(?i)\bsaying "?([^",]+?)"?(?:\s+at\b|\s+in\b|,|$)`)
	reIn     = regexp.MustCompile(`(?i)\bin ([a-z]+(?: [a-z]+)?)\s*(?:,|$|with)`)
	reItems  = regexp.MustCompile(`(?i)\bwith (.+)$`)
)

var defaultSize = map[string][2]int{"button": {120, 36}, "canvas": {300, 200}, "text": {160, 24}, "box": {200, 120},
	"input box": {200, 32}, "menu": {80, 26}, "tabs": {300, 32}, "3d view": {300, 200}}

func readStage(lines []string) *Stage {
	st := &Stage{W: 640, H: 480, BG: rgb(0x1c1f26), Row: -1, Title: "window 1"}
	for row, raw := range lines {
		line := strings.TrimSpace(raw)
		if m := reWindow.FindStringSubmatch(line); m != nil && st.Row < 0 {
			st.Row = row
			st.title(m[1])
			st.size(m[2], m[3])
			if c, ok := colourOf(m[4]); ok {
				st.BG = c
			}
			continue
		}
		if m := reGame.FindStringSubmatch(line); m != nil && st.Row < 0 {
			st.Row, st.Game, st.W, st.H, st.BG, st.Title = row, true, 480, 360, rgb(0x000000), "Game"
			st.title(m[1])
			st.size(m[2], m[3])
			if c, ok := colourOf(m[4]); ok {
				st.BG = c
			}
			continue
		}
		if m := reMake.FindStringSubmatch(line); m != nil {
			kind := normalKind(strings.ToLower(m[1]))
			e := &Element{Kind: kind, Name: m[2], Row: row}
			rest := m[3]
			e.W, e.H = defaultSize[kind][0], defaultSize[kind][1]
			if s := reSize.FindStringSubmatch(rest); s != nil {
				e.W, e.H, e.Sized = atoi(s[1]), atoi(s[2]), true
			}
			if a := reAt.FindStringSubmatch(rest); a != nil {
				e.X, e.Y, e.Placed = atoi(a[1]), atoi(a[2]), true
			}
			if s := reSaying.FindStringSubmatch(rest); s != nil {
				e.Words = strings.TrimSpace(s[1])
			}
			if kind == "menu" || kind == "tabs" {
				if it := reItems.FindStringSubmatch(rest); it != nil {
					e.Words = it[1]
				}
			}
			if c := reIn.FindStringSubmatch(rest); c != nil {
				e.Colour, e.HasColour = colourOf(c[1])
			}
			st.Elements = append(st.Elements, e)
			continue
		}
		if m := reSprite.FindStringSubmatch(line); m != nil && st.Game {
			e := &Element{Kind: "sprite", Name: m[1], Row: row, Shape: normalShape(m[3]), W: 24, H: 24}
			e.Colour, e.HasColour = colourOf(m[2])
			if !e.HasColour {
				e.Colour, e.HasColour = cBone, true
			}
			if m[4] != "" {
				e.W, e.H, e.Sized = atoi(m[4]), atoi(m[5]), true
			}
			if m[6] != "" {
				e.X, e.Y, e.Placed = atoi(m[6]), atoi(m[7]), true
			} else {
				e.X, e.Y = (st.W-e.W)/2, (st.H-e.H)/2
			}
			st.Elements = append(st.Elements, e)
			continue
		}
		if m := reLook.FindStringSubmatch(line); m != nil && st.Game {
			e := &Element{Kind: "kind", Name: m[1], Row: row, Shape: normalShape(m[3]), W: 8, H: 8}
			e.Colour, e.HasColour = colourOf(m[2])
			if !e.HasColour {
				e.Colour, e.HasColour = cBone, true
			}
			if m[4] != "" {
				e.W, e.H, e.Sized = atoi(m[4]), atoi(m[5]), true
			}
			st.Kinds = append(st.Kinds, e)
		}
	}
	// things with no place yet: stacked down the left, as brick lays them out by itself
	y := 16
	for _, e := range st.Elements {
		if !e.Placed && e.Kind != "sprite" {
			e.X, e.Y = 16, y
			y += e.H + 10
		}
	}
	return st
}

func (st *Stage) title(t string) {
	if t = strings.Trim(strings.TrimSpace(t), `"`); t != "" {
		st.Title = t
	}
}

func (st *Stage) size(w, h string) {
	if w != "" {
		st.W, st.H = atoi(w), atoi(h)
	}
}

func normalKind(k string) string {
	switch k {
	case "label":
		return "text"
	case "panel":
		return "box"
	case "text box":
		return "input box"
	}
	return k
}

func normalShape(s string) string {
	switch strings.ToLower(s) {
	case "box", "rectangle", "block":
		return "square"
	case "ball", "disc":
		return "circle"
	case "spot":
		return "dot"
	}
	return strings.ToLower(s)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// placeLine writes a new place into a thing's line: its "at X Y" changed, or added.
func placeLine(line string, x, y int) string {
	at := fmt.Sprintf("at %d %d", x, y)
	if reAt.MatchString(line) {
		return reAt.ReplaceAllString(line, at)
	}
	trimmed := strings.TrimRight(line, " .")
	// before "in <colour>" / "with ..." if there's one, so it still reads well
	for _, marker := range []string{" in ", " with "} {
		if i := strings.LastIndex(strings.ToLower(trimmed), marker); i > 0 && !strings.Contains(strings.ToLower(trimmed[i:]), " saying ") {
			return trimmed[:i] + " " + at + trimmed[i:]
		}
	}
	return trimmed + " " + at
}

// ---- brick's colour words ----

var colours = map[string]uint32{
	"black": 0x000000, "white": 0xffffff, "red": 0xff0000, "green": 0x00c000, "blue": 0x0000ff, "yellow": 0xffff00,
	"orange": 0xff8c00, "purple": 0x800080, "pink": 0xff69b4, "grey": 0x808080, "gray": 0x808080, "brown": 0x8b4513,
	"gold": 0xffd700, "silver": 0xc0c0c0, "navy": 0x000080, "crimson": 0xdc143c, "lime": 0x32cd32, "teal": 0x008080,
	"cyan": 0x00ffff, "magenta": 0xff00ff, "maroon": 0x800000, "olive": 0x808000, "violet": 0xee82ee, "indigo": 0x4b0082,
	"beige": 0xf5f5dc, "tan": 0xd2b48c, "coral": 0xff7f50, "salmon": 0xfa8072, "turquoise": 0x40e0d0, "lavender": 0xe6e6fa,
	"amber": 0xffbf00, "rust": 0xb7410e, "copper": 0xb87333, "charcoal": 0x36454f, "cream": 0xfffdd0, "sky blue": 0x87ceeb,
	"dark green": 0x006400, "dark blue": 0x00008b, "dark red": 0x8b0000, "light blue": 0xadd8e6, "light green": 0x90ee90,
}

func colourOf(word string) (color.NRGBA, bool) {
	v, ok := colours[strings.ToLower(strings.TrimSpace(word))]
	return rgb(v), ok
}
