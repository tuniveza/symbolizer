package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The status line as four bars (the owner asked, 12 Dec 2026): the file on
// the left, the build's name in the exact centre, then the key mode and
// language, then the cursor's place and the build, at the right. Each bar
// has rounded ends and its own colour running across it; the gaps between
// them are the plain background (in kitty, its picture shows through). The
// side bars run through the theme's embers; the name's bar is ember at its
// ends and the build's own colour in the middle (the colour in its name,
// so every build looks different).

// buildColourHex is the colour each build name's first word stands for (build.go).
var buildColourHex = map[string]string{
	"Amber": "#ffb000", "Ash": "#9a9188", "Azure": "#2f8fff", "Berry": "#a3245c", "Black": "#202020",
	"Blue": "#2f5fff", "Brass": "#c9a43a", "Bronze": "#b0702c", "Brown": "#7a4a26", "Clay": "#b8653e",
	"Copper": "#c8662e", "Coral": "#ff6f5e", "Cream": "#f2e2b8", "Crimson": "#d4143c", "Cyan": "#1fd0e0",
	"Ember": "#ff5a10", "Forest": "#2e7a3a", "Frost": "#a8e0ff", "Gold": "#ffc61a", "Green": "#3cbf4a",
	"Grey": "#8a8a8a", "Honey": "#f0a828", "Indigo": "#5b3cc4", "Iron": "#6a6e74", "Ivory": "#f4ecd2",
	"Jade": "#1fa878", "Lemon": "#f2e33a", "Lilac": "#c4a2e8", "Lime": "#9be22a", "Maple": "#d0461e",
	"Mint": "#6ff0b4", "Moss": "#7a9a3a", "Navy": "#26408a", "Ochre": "#cc8a1a", "Olive": "#8a8a2a",
	"Orange": "#ff8000", "Peach": "#ffb08a", "Pearl": "#e8e2da", "Pine": "#2a6a4a", "Plum": "#8e3a8a",
	"Red": "#ff2a2a", "Rose": "#ff6a96", "Ruby": "#e0115f", "Rust": "#b7410e", "Sage": "#9cb08a",
	"Salt": "#eeeeea", "Sand": "#d8bf8a", "Silver": "#c0c4ca", "Sky": "#7ac4ff", "Slate": "#5a6a7a",
	"Snow": "#fafcff", "Steel": "#7a8ea2", "Stone": "#9a948a", "Storm": "#4a5a72", "Teal": "#1a9a9a",
	"Tin": "#a8aaa8", "Violet": "#8a3cff", "White": "#ffffff", "Wine": "#8a1a3a", "Yellow": "#ffe01a",
}

// buildColour is the running build's own colour, or the theme's ember.
func buildColour() string {
	if c, ok := buildColourHex[strings.SplitN(buildName, " ", 2)[0]]; ok {
		return c
	}
	return cEmber
}

// The colours across each bar, left to right.
func barFileStops() []string {
	return []string{mixHex(cStatusBG, cGradient[0], 0.34), mixHex(cStatusBG, cBG, 0.30)}
}
func barModeStops() []string {
	return []string{mixHex(cStatusBG, cBG, 0.30), mixHex(cStatusBG, cGradient[1], 0.30)}
}
func barPlaceStops() []string {
	return []string{mixHex(cStatusBG, cBG, 0.30), mixHex(cStatusBG, cGradient[2], 0.26)}
}
func barNameStops() []string {
	end := mixHex(cStatusBG, cGradient[1], 0.36)
	return []string{end, mixHex(cBG, buildColour(), 0.34), end}
}

// stopAt is the colour t (0 to 1) of the way along stops.
func stopAt(stops []string, t float64) rgbf {
	if len(stops) == 1 {
		return toRGB(stops[0])
	}
	t = max(0, min(1, t)) * float64(len(stops)-1)
	i := min(int(t), len(stops)-2)
	return toRGB(stops[i]).mix(toRGB(stops[i+1]), t-float64(i))
}

// gradBar puts content (drawn on the status colour) in a bar with rounded
// ends whose colour runs along stops. Cells on another colour (the SY
// block, a lit key mode) keep theirs. y is the screen row, for the grain.
func gradBar(content string, stops []string, y int) string {
	w := lipgloss.Width(content) + 2
	at := func(x int) rgbf {
		t := 0.0
		if w > 1 {
			t = float64(x) / float64(w-1)
		}
		return stopAt(stops, t)
	}
	sgr := func(c rgbf) string { return c.sgr() }
	keys := map[string]string{}
	r, g, b := rgb(cStatusBG)
	keys[fmt.Sprintf("48;2;%d;%d;%d", r, g, b)] = cStatusBG
	inner := repaint(content, keys, func(_ string, x int) string {
		return sgr(at(x + 1).add(2.5 * grain(x+1, y)))
	})
	capL, capR := icon("", ""), icon("", "")
	if capL == "" { // no Nerd Font: square ends
		return sgr(at(0)) + " \x1b[0m" + inner + sgr(at(w-1)) + " \x1b[0m"
	}
	fg := func(c rgbf) string {
		h := c.hex()
		r, g, b := rgb(h)
		return fmt.Sprintf("\x1b[0;38;2;%d;%d;%dm", r, g, b)
	}
	return fg(at(0)) + capL + "\x1b[0m" + inner + "\x1b[0m" + fg(at(w-1)) + capR + "\x1b[0m"
}

// gradBarFlat is gradBar with square, flat ends: just the content, its
// colour running along stops.
func gradBarFlat(content string, stops []string, y int) string {
	w := lipgloss.Width(content)
	keys := map[string]string{}
	r, g, b := rgb(cStatusBG)
	keys[fmt.Sprintf("48;2;%d;%d;%d", r, g, b)] = cStatusBG
	return repaint(content, keys, func(_ string, x int) string {
		t := 0.0
		if w > 1 {
			t = float64(x) / float64(w-1)
		}
		return stopAt(stops, t).add(2.5 * grain(x, y)).sgr()
	}) + "\x1b[0m"
}

// nameBar is the build's name in its bar: ·◈·Name·◈·, glowing in a light
// tint of the build's own colour.
func nameBar(y int, now time.Time) string {
	if buildName == "" {
		return ""
	}
	name := iconGap + "◈" + iconGap + buildName + iconGap + "◈" + iconGap
	st := lipgloss.NewStyle().Background(hex(cStatusBG)).Foreground(hex(nameGlowColour(now))).Bold(true)
	return gradBar(st.Render(name), barNameStops(), y)
}

// nameGlowColour: the build's colour, lightened, rising and falling with the
// glow (buildGlowColour's beat).
func nameGlowColour(now time.Time) string {
	phase := float64(now.UnixMilli()%buildGlowPeriod.Milliseconds()) / float64(buildGlowPeriod.Milliseconds())
	t := math.Round((1-math.Cos(2*math.Pi*phase))/2*buildGlowSteps) / buildGlowSteps
	c := buildColour()
	return mixHex(mixHex(c, "#ffffff", 0.45), mixHex(c, "#ffffff", 0.80), t)
}

// fourBars lays the bars on one line of the given width: file at the left,
// mode and place at the right (one cell apart), the name in the exact
// centre, or else (unless exact) the middle of the room left, or else not at all. ok is
// false when the sides do not fit; named says whether the name is there.
func fourBars(width int, file, name, mode, place string, exact bool) (line string, ok, named bool) {
	w1, w2, w3, w4 := lipgloss.Width(file), lipgloss.Width(name), lipgloss.Width(mode), lipgloss.Width(place)
	right := mode + " " + place
	wr := w3 + 1 + w4
	free := width - w1 - wr
	if free < 1 {
		return "", false, false
	}
	gap := func(n int) string { return strings.Repeat(" ", n) }
	if w2 > 0 {
		at := (width - w2) / 2
		if (at < w1+1 || at+w2 > width-wr-1) && !exact {
			at = w1 + (free-w2)/2
		}
		if at >= w1+1 && at+w2 <= width-wr-1 {
			return file + gap(at-w1) + name + gap(width-wr-at-w2) + right, true, true
		}
	}
	return file + gap(free) + right, true, false
}
