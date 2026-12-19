package main

// ---- Web mode's look panel: a block's look, or the site's, picked from lists -------------------------
//
// Alt + S while editing on the page (web_page.go) opens the look panel on
// the right: colours, size, weight, slant, lining up, font, space inside and
// round it, corners, border, width and shadow, each picked with ← → from a
// short list (the owner asked, 19 Dec 2026, for no CSS by hand). The top line
// says what it changes: just this block (its style="…"), every block like it
// on this page (the page's CSS), or on every page (the site's CSS).
// Alt + G is the site's own look: page colour, words colour, font, size,
// width. Every change is written and saved at once; Ctrl + Z takes it back.

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

type lookOpt struct {
	name, val string
	also      []cssDecl // set with it (a width centres the block too)
}

type lookProp struct {
	name, prop string
	opts       []lookOpt // the first is "as it is": no value
	colour     bool
}

type webLook struct {
	site  bool // the whole site's look
	row   int  // 0: what it changes (not for the site); then the properties
	scope int  // 0 just this one, 1 every one like it on this page, 2 on every page
	ref   elRef
	w     int // its width, for the mouse
}

var lookColours = []lookOpt{
	{"as it is", "", nil}, {"Ember", "#ff6600", nil}, {"Gold", "#ffb400", nil}, {"Glow", "#fff0d6", nil},
	{"White", "#ffffff", nil}, {"Grey", "#9a9a9a", nil}, {"Red", "#ff4d4d", nil}, {"Green", "#52b788", nil},
	{"Blue", "#7cc6fe", nil}, {"Purple", "#c8b6ff", nil}, {"Pink", "#ff8fb8", nil}, {"Deep ember", "#24120b", nil},
	{"Charcoal", "#1e1e1e", nil}, {"Black", "#000000", nil},
}

var lookFonts = []lookOpt{{"as it is", "", nil}, {"Serif", "Georgia, 'Times New Roman', serif", nil}, {"Sans", "system-ui, 'Segoe UI', sans-serif", nil}, {"Mono", "ui-monospace, 'Cascadia Code', monospace", nil}, {"Rounded", "'Trebuchet MS', 'Nunito', sans-serif", nil}}

var lookAligns = []lookOpt{{"as it is", "", nil}, {"Left", "left", nil}, {"Centre", "center", nil}, {"Right", "right", nil}, {"Both edges", "justify", nil}}

func lookWidths(sizes []string) []lookOpt {
	out := []lookOpt{{"as it is", "", nil}}
	for i, n := range []string{"Narrow", "Medium", "Wide", "Full"} {
		out = append(out, lookOpt{n, sizes[i], []cssDecl{{"margin-left", "auto"}, {"margin-right", "auto"}}})
	}
	return out
}

var blockLook = []lookProp{
	{"Words colour", "color", lookColours, true},
	{"Background", "background", append([]lookOpt{lookColours[0], {"None", "none", nil}}, lookColours[1:]...), true},
	{"Size", "font-size", []lookOpt{{"as it is", "", nil}, {"Small", "0.85em", nil}, {"Large", "1.25em", nil}, {"Larger", "1.6em", nil}, {"Huge", "2.2em", nil}}, false},
	{"Weight", "font-weight", []lookOpt{{"as it is", "", nil}, {"Bold", "700", nil}, {"Normal", "400", nil}, {"Light", "300", nil}}, false},
	{"Slant", "font-style", []lookOpt{{"as it is", "", nil}, {"Slanted", "italic", nil}, {"Upright", "normal", nil}}, false},
	{"Line up", "text-align", lookAligns, false},
	{"Font", "font-family", lookFonts, false},
	{"Space inside", "padding", []lookOpt{{"as it is", "", nil}, {"None", "0", nil}, {"Small", "0.4em 0.8em", nil}, {"Medium", "1em 1.6em", nil}, {"Large", "2em 3em", nil}}, false},
	{"Space round", "margin", []lookOpt{{"as it is", "", nil}, {"None", "0", nil}, {"Small", "0.5em auto", nil}, {"Medium", "1.5em auto", nil}, {"Large", "3em auto", nil}}, false},
	{"Corners", "border-radius", []lookOpt{{"as it is", "", nil}, {"Square", "0", nil}, {"A little round", "6px", nil}, {"Round", "14px", nil}, {"Pill", "999px", nil}}, false},
	{"Border", "border", []lookOpt{{"as it is", "", nil}, {"None", "none", nil}, {"Thin ember", "1px solid #ff6600", nil}, {"Thick ember", "3px solid #ff6600", nil}, {"Thin gold", "1px solid #ffb400", nil}, {"Dashed", "1px dashed #ff6600", nil}, {"Dotted grey", "2px dotted #9a9a9a", nil}}, false},
	{"Width", "max-width", lookWidths([]string{"20rem", "32rem", "48rem", "100%"}), false},
	{"Shadow", "box-shadow", []lookOpt{{"as it is", "", nil}, {"None", "none", nil}, {"Soft", "0 4px 18px rgba(0, 0, 0, 0.45)", nil}, {"Ember glow", "0 0 18px rgba(255, 102, 0, 0.55)", nil}}, false},
}

var siteLook = []lookProp{
	{"Page colour", "background", lookColours, true},
	{"Words colour", "color", lookColours, true},
	{"Font", "font-family", lookFonts, false},
	{"Size", "font-size", []lookOpt{{"as it is", "", nil}, {"Small", "15px", nil}, {"Normal", "17px", nil}, {"Large", "19px", nil}, {"Larger", "21px", nil}}, false},
	{"Line up", "text-align", lookAligns, false},
	{"Width", "max-width", lookWidths([]string{"36rem", "48rem", "64rem", "100%"}), false},
	{"Space round", "padding", []lookOpt{{"as it is", "", nil}, {"None", "0", nil}, {"Small", "1rem", nil}, {"Medium", "2rem 1.5rem", nil}, {"Large", "4rem 2rem", nil}}, false},
}

func (l *webLook) props() []lookProp {
	if l.site {
		return siteLook
	}
	return blockLook
}

// rows: the lines that can be chosen (the first says what it changes)
func (l *webLook) rows() int {
	if l.site {
		return len(siteLook)
	}
	return 1 + len(blockLook)
}

func (l *webLook) prop(row int) (lookProp, bool) {
	if !l.site {
		row--
	}
	ps := l.props()
	if row < 0 || row >= len(ps) {
		return lookProp{}, false
	}
	return ps[row], true
}

func (m *Model) webLookOpen(site bool) {
	pe := m.web.pe
	l := &webLook{site: site}
	if !site {
		ref, ok := m.webUnit()
		if !ok {
			m.say("Choose a block first (↑↓). Alt+G is the whole site's look.")
			return
		}
		l.ref = ref
		l.row = 1
		m.say("The look of this " + tagWord(ref.tag) + ". ↑↓ choose · ← → change · the top line: just this one, or every one like it · Esc done.")
	} else {
		m.say("The whole site's look. ↑↓ choose · ← → change · Esc done.")
	}
	pe.look = l
}

// lookSelector is the CSS selector for every block like e: its class, or its tag.
func lookSelector(e *srcEl) (sel, words string) {
	if cs := strings.Fields(e.attr("class")); len(cs) > 0 {
		return "." + cs[0], "every ." + cs[0]
	}
	return e.ref.tag, "every " + tagWord(e.ref.tag)
}

// lookDecls is what the look changes now says, and where it is written.
func (m *Model) lookDecls() ([]cssDecl, *srcEl, string) {
	d := m.web.doc
	l := m.web.pe.look
	p := m.webPage()
	if l.site {
		return ruleDecls(d.site.CSS, "body"), nil, "body"
	}
	_, all := srcTree(p.HTML)
	e := findSrc(all, l.ref)
	if e == nil {
		return nil, nil, ""
	}
	sel, _ := lookSelector(e)
	switch l.scope {
	case 1:
		return ruleDecls(p.CSS, sel), e, sel
	case 2:
		return ruleDecls(d.site.CSS, sel), e, sel
	}
	return parseDecls(e.attr("style")), e, sel
}

func normCSS(v string) string { return strings.Join(strings.Fields(strings.ToLower(v)), " ") }

// lookIndex is which option the value is (-1: one of its own).
func lookIndex(p lookProp, v string) int {
	if v == "" {
		return 0
	}
	for i, o := range p.opts {
		if normCSS(o.val) == normCSS(v) {
			return i
		}
	}
	return -1
}

// webLookSet sets property p to option i where the look changes now.
func (m *Model) webLookSet(p lookProp, i int) {
	d := m.web.doc
	l := m.web.pe.look
	pg := m.webPage()
	if pg == nil {
		return
	}
	o := p.opts[i]
	sets := append([]cssDecl{{p.prop, o.val}}, o.also...)
	if o.val == "" { // as it is: what came with it goes too
		for _, op := range p.opts {
			for _, a := range op.also {
				sets = append(sets, cssDecl{a.prop, ""})
			}
		}
	}
	m.webSnapshot()
	if l.site {
		for _, s := range sets {
			d.site.CSS = setRuleDecl(d.site.CSS, "body", s.prop, s.val)
		}
	} else {
		_, all := srcTree(pg.HTML)
		e := findSrc(all, l.ref)
		if e == nil {
			return
		}
		sel, _ := lookSelector(e)
		switch l.scope {
		case 0:
			ds := parseDecls(e.attr("style"))
			for _, s := range sets {
				ds = setDecl(ds, s.prop, s.val)
			}
			pg.HTML = srcSetAttr(pg.HTML, e, "style", inlineDecls(ds))
		case 1:
			for _, s := range sets {
				pg.CSS = setRuleDecl(pg.CSS, sel, s.prop, s.val)
			}
		case 2:
			for _, s := range sets {
				d.site.CSS = setRuleDecl(d.site.CSS, sel, s.prop, s.val)
			}
		}
	}
	keep := m.web.pe.sel
	m.webSave("")
	m.web.pe.sel = keep
	what := strings.ToLower(p.name) + ": " + strings.ToLower(o.name)
	switch {
	case p.colour || p.prop == "text-align" || p.prop == "font-weight" || p.prop == "font-style":
		m.say("◆ " + what + ". Ctrl+Z takes it back.")
	default:
		m.say("◆ " + what + " (it shows in the web browser: Alt+O). Ctrl+Z takes it back.")
	}
}

func (m *Model) webLookKey(name string) tea.Cmd {
	l := m.web.pe.look
	switch name {
	case "esc", "alt+s", "alt+g":
		m.web.pe.look = nil
		m.say("Look panel closed.")
	case "up", "shift+tab":
		l.row = max(0, l.row-1)
	case "down", "tab", "enter":
		l.row = min(l.rows()-1, l.row+1)
	case "home":
		l.row = 0
	case "end":
		l.row = l.rows() - 1
	case "left", "right":
		m.webLookStep(map[bool]int{true: -1, false: 1}[name == "left"])
	case "ctrl+z":
		m.webUndo(false)
	case "ctrl+y", "ctrl+shift+z":
		m.webUndo(true)
	case "alt+o":
		m.webOpenBrowser()
	}
	return nil
}

func (m *Model) webLookStep(by int) {
	l := m.web.pe.look
	if !l.site && l.row == 0 {
		l.scope = (l.scope + by + 3) % 3
		return
	}
	p, ok := l.prop(l.row)
	if !ok {
		return
	}
	ds, _, _ := m.lookDecls()
	i := lookIndex(p, declVal(ds, p.prop))
	if i < 0 {
		i = 0
	}
	i = (i + by + len(p.opts)) % len(p.opts)
	m.webLookSet(p, i)
}

func (m *Model) webLookClick(ms tea.Mouse) {
	l := m.web.pe.look
	y := ms.Y - textTop
	row := -1
	switch {
	case l.site:
		row = y - 2
	case y == 2:
		row = 0
	case y >= 4:
		row = y - 3
	}
	if row < 0 || row >= l.rows() {
		return
	}
	if row == l.row { // a click on the chosen line: its next choice
		m.webLookStep(1)
		return
	}
	l.row = row
}

// webLookPanel draws the look panel, w wide and h high.
func (m *Model) webLookPanel(w, h int) []string {
	l := m.web.pe.look
	l.w = w
	bg := cBarBG
	edge := sgr(cGutterLine, cBG, false, false, false) + "▕" + ansiReset
	var out []string
	line := func(s string) { out = append(out, edge+mgPad(s, w-1, bg)+ansiReset) }
	ds, e, _ := m.lookDecls()
	what := "the whole site"
	if !l.site {
		if e == nil {
			what = "a block no longer there"
		} else {
			what = "this " + tagWord(e.ref.tag)
			if words := m.webUnitWords(m.web.pe.sel); words != "" {
				what += " “" + runewidth.Truncate(words, max(6, w-20-len(what)), "…") + "”"
			}
		}
	}
	line(sgr(cEmber, bg, true, false, false) + " ✦ Look " + sgr(cDim, bg, false, false, false) + "· " + sgr(cStatusText, bg, false, false, false) + what)
	out = append(out, edge+sgr(cGutterLine, bg, false, false, false)+strings.Repeat("─", w-1)+ansiReset)
	nameW := 14
	rowLine := func(i int, label, value string) {
		rbg := bg
		pre := "  "
		if i == l.row {
			rbg = cSelection
			pre = sgr(cEmber, rbg, true, false, false) + "▸ "
		}
		s := sgr(cStatusText, rbg, false, false, false) + pre + sgr(cStatusText, rbg, i == l.row, false, false) + padRight(label, nameW) + value
		out = append(out, edge+mgPad(s, w-1, rbg)+ansiReset)
	}
	if !l.site {
		scopes := []string{"just this one", "", ""}
		if e != nil {
			_, every := lookSelector(e)
			scopes[1], scopes[2] = every+" on this page", every+" on every page"
		}
		rbg := map[bool]string{true: cSelection, false: bg}[l.row == 0]
		rowLine(0, "Changes", sgr(cAccent, rbg, true, false, false)+"‹ "+scopes[l.scope]+" ›")
		out = append(out, edge+webBlank(w-1, bg))
	}
	start := 0
	if !l.site {
		start = 1
	}
	for row := start; row < l.rows(); row++ {
		p, _ := l.prop(row)
		v := declVal(ds, p.prop)
		i := lookIndex(p, v)
		rbg := map[bool]string{true: cSelection, false: bg}[row == l.row]
		name := ""
		switch {
		case i < 0:
			name = sgr(cWarning, rbg, false, true, false) + runewidth.Truncate("its own: "+v, max(8, w-nameW-8), "…")
		case i == 0:
			name = sgr(cDim, rbg, false, true, false) + "as it is"
		default:
			o := p.opts[i]
			if p.colour && cssColour(o.val) != "" {
				name = sgr(cssColour(o.val), rbg, false, false, false) + "██ " + sgr(cStatusText, rbg, false, false, false) + o.name
			} else {
				name = sgr(cStatusText, rbg, false, false, false) + o.name
			}
		}
		if row == l.row {
			name = sgr(cAccent, rbg, true, false, false) + "‹ " + name + sgr(cAccent, rbg, true, false, false) + " ›"
		}
		rowLine(row, p.name, name)
	}
	out = append(out, edge+webBlank(w-1, bg))
	for _, t := range []string{"↑↓ choose · ← → change · Esc done", "Ctrl+Z takes a change back", "Colours and lining up show here;", "sizes, fonts, space and borders", "in the web browser (Alt+O)."} {
		line(sgr(cDim, bg, false, true, false) + "  " + t)
	}
	for len(out) < h {
		out = append(out, edge+webBlank(w-1, bg))
	}
	return out[:h]
}
