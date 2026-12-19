package main

// ---- a little CSS, for Web mode's page editing --------------------------------------------------
//
// The owner asked, 19 Dec 2026, to change how a page looks without writing
// CSS by hand (web_page.go). This file reads and writes just enough CSS for
// that: the declarations of a rule ("h2 { color: #ff6600; }") or of an
// element's style="…", and the colours a page's text view can show.
//
// The text view shows the colours, weight, slant and lining-up that a
// block's CSS gives it (from its style="…" and from simple rules: tag,
// .class, tag.class, #id). A colour that would be hard to read on its
// background is left out, so a page never goes unreadable.

import (
	"math"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// wLook is what a piece of text's CSS gives it in the text view.
type wLook struct {
	fg, bg string // "#rrggbb" or ""
	bold   int8   // 1 bold, -1 not bold, 0 as its kind is
	ital   int8
	align  string // "left", "right", "center" or ""
}

// ---- declarations ------------------------------------------------------------------------

type cssDecl struct{ prop, val string }

// parseDecls reads "color: red; margin: 0 auto" into its declarations.
func parseDecls(s string) []cssDecl {
	var out []cssDecl
	depth, from := 0, 0
	quote := rune(0)
	add := func(part string) {
		k, v, ok := strings.Cut(part, ":")
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if ok && k != "" {
			out = append(out, cssDecl{k, v})
		}
	}
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ';' && depth <= 0:
			add(s[from:i])
			from = i + 1
		}
	}
	add(s[from:])
	return out
}

func declVal(ds []cssDecl, prop string) string {
	v := ""
	for _, d := range ds {
		if d.prop == prop {
			v = d.val
		}
	}
	return v
}

// setDecl sets prop to val in ds ("" takes it out).
func setDecl(ds []cssDecl, prop, val string) []cssDecl {
	var out []cssDecl
	done := false
	for _, d := range ds {
		if d.prop == prop {
			if val != "" && !done {
				out = append(out, cssDecl{prop, val})
				done = true
			}
			continue
		}
		out = append(out, d)
	}
	if val != "" && !done {
		out = append(out, cssDecl{prop, val})
	}
	return out
}

// inlineDecls writes declarations as a style="…" value.
func inlineDecls(ds []cssDecl) string {
	var parts []string
	for _, d := range ds {
		parts = append(parts, d.prop+": "+d.val)
	}
	return strings.Join(parts, "; ")
}

// ---- rules ---------------------------------------------------------------------------------

type cssRule struct {
	sel        string // as written, trimmed
	from, to   int    // the rule: from its selector to after its "}"
	open, shut int    // its "{" and "}"
	decls      []cssDecl
}

// cssRules reads the rules at the top of a style sheet (not inside @media
// and the like; those are skipped whole). Comments are skipped.
func cssRules(css string) []cssRule {
	var out []cssRule
	i, n := 0, len(css)
	for i < n {
		// skip spaces and comments
		for i < n {
			if strings.HasPrefix(css[i:], "/*") {
				j := strings.Index(css[i+2:], "*/")
				if j < 0 {
					return out
				}
				i += j + 4
				continue
			}
			if css[i] == ' ' || css[i] == '\t' || css[i] == '\n' || css[i] == '\r' || css[i] == '}' || css[i] == ';' {
				i++
				continue
			}
			break
		}
		if i >= n {
			break
		}
		open := strings.IndexByte(css[i:], '{')
		if open < 0 {
			break
		}
		open += i
		sel := strings.TrimSpace(css[i:open])
		// find its "}" (a block inside, as in @media, counts)
		depth, j := 0, open
		for ; j < n; j++ {
			if css[j] == '{' {
				depth++
			} else if css[j] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j >= n {
			j = n - 1
		}
		if !strings.HasPrefix(sel, "@") {
			out = append(out, cssRule{sel: sel, from: i, to: j + 1, open: open, shut: j, decls: parseDecls(css[open+1 : j])})
		}
		i = j + 1
	}
	return out
}

// ruleDecls is what the rule for exactly sel says (the last one, if there are more).
func ruleDecls(css, sel string) []cssDecl {
	var got []cssDecl
	for _, r := range cssRules(css) {
		if r.sel == sel {
			got = r.decls
		}
	}
	return got
}

// setRuleDecl sets prop to val in the rule for sel ("" takes it out); a
// rule that is not there yet is put at the end. The rest of the style
// sheet stays as it was written.
func setRuleDecl(css, sel, prop, val string) string {
	rules := cssRules(css)
	for k := len(rules) - 1; k >= 0; k-- {
		r := rules[k]
		if r.sel != sel {
			continue
		}
		ds := setDecl(r.decls, prop, val)
		if len(ds) == 0 { // an empty rule goes
			from := r.from
			for from > 0 && (css[from-1] == ' ' || css[from-1] == '\t') {
				from--
			}
			to := r.to
			if to < len(css) && css[to] == '\n' {
				to++
			}
			return strings.TrimRight(css[:from]+css[to:], "\n")
		}
		return css[:r.from] + writeRule(sel, ds) + css[r.to:]
	}
	if val == "" {
		return css
	}
	ds := setDecl(nil, prop, val)
	if strings.TrimSpace(css) == "" {
		return writeRule(sel, ds)
	}
	return strings.TrimRight(css, "\n") + "\n" + writeRule(sel, ds)
}

func writeRule(sel string, ds []cssDecl) string {
	var b strings.Builder
	b.WriteString(sel + " {\n")
	for _, d := range ds {
		b.WriteString("  " + d.prop + ": " + d.val + ";\n")
	}
	b.WriteString("}")
	return b.String()
}

// ---- matching rules to elements, for the text view ----------------------------------------

type simpleRule struct {
	tag, class, id string // "" any
	spec           int    // how strong: id 100, class 10, tag 1
	order          int
	decls          []cssDecl
}

// simpleRules keeps the rules whose selectors are simple: tag, .class,
// tag.class, #id (a list of them, split by commas). html, body and :root
// are left out: the text view keeps its own page colours.
func simpleRules(css string) []simpleRule {
	var out []simpleRule
	for i, r := range cssRules(css) {
		for _, one := range strings.Split(r.sel, ",") {
			one = strings.TrimSpace(strings.ToLower(one))
			if one == "" || strings.ContainsAny(one, " >+~:[*") {
				continue
			}
			sr := simpleRule{order: i, decls: r.decls}
			switch {
			case strings.HasPrefix(one, "#"):
				sr.id, sr.spec = one[1:], 100
			case strings.Contains(one, "."):
				t, c, _ := strings.Cut(one, ".")
				sr.tag, sr.class, sr.spec = t, c, 10
				if t != "" {
					sr.spec = 11
				}
			default:
				sr.tag, sr.spec = one, 1
			}
			if sr.tag == "html" || sr.tag == "body" {
				continue
			}
			out = append(out, sr)
		}
	}
	return out
}

func (sr simpleRule) matches(n *html.Node) bool {
	if sr.tag != "" && sr.tag != n.Data {
		return false
	}
	if sr.id != "" && attr(n, "id") != sr.id {
		return false
	}
	if sr.class != "" && !hasClass(n, sr.class) {
		return false
	}
	return true
}

func hasClass(n *html.Node, c string) bool {
	for _, x := range strings.Fields(attr(n, "class")) {
		if strings.EqualFold(x, c) {
			return true
		}
	}
	return false
}

// elementDecls is every declaration that reaches n: its rules, weakest
// first, then its own style="…".
func elementDecls(rules []simpleRule, n *html.Node) []cssDecl {
	var hit []simpleRule
	for _, r := range rules {
		if r.matches(n) {
			hit = append(hit, r)
		}
	}
	// weakest first, in the order written
	for i := 1; i < len(hit); i++ {
		for j := i; j > 0 && (hit[j].spec < hit[j-1].spec || hit[j].spec == hit[j-1].spec && hit[j].order < hit[j-1].order); j-- {
			hit[j], hit[j-1] = hit[j-1], hit[j]
		}
	}
	var ds []cssDecl
	for _, r := range hit {
		ds = append(ds, r.decls...)
	}
	return append(ds, parseDecls(attr(n, "style"))...)
}

// lookOf is the look an element with these declarations has inside a parent with look up.
func lookOf(up *wLook, ds []cssDecl, pageBG string) *wLook {
	lk := wLook{}
	if up != nil {
		lk = *up
	}
	changed := false
	for _, d := range ds {
		v := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(d.val, "!important")))
		switch d.prop {
		case "color":
			if c := cssColour(v); c != "" {
				lk.fg, changed = c, true
			}
		case "background", "background-color":
			c := cssColour(v)
			if c == "" && d.prop == "background" {
				c = cssColour(strings.Fields(v + " x")[0])
			}
			if c != "" || v == "none" || v == "transparent" {
				lk.bg, changed = c, true
			}
		case "font-weight":
			switch {
			case v == "bold" || v == "bolder":
				lk.bold, changed = 1, true
			case v == "normal" || v == "lighter":
				lk.bold, changed = -1, true
			default:
				if k, err := strconv.Atoi(v); err == nil {
					lk.bold, changed = map[bool]int8{true: 1, false: -1}[k >= 600], true
				}
			}
		case "font-style":
			if v == "italic" || v == "oblique" {
				lk.ital, changed = 1, true
			} else if v == "normal" {
				lk.ital, changed = -1, true
			}
		case "text-align":
			switch v {
			case "left", "start", "justify":
				lk.align, changed = "left", true
			case "right", "end":
				lk.align, changed = "right", true
			case "center":
				lk.align, changed = "center", true
			}
		}
	}
	if !changed {
		return up
	}
	// a colour hard to read on its background is left out
	bg := lk.bg
	if bg == "" {
		bg = pageBG
	}
	if lk.fg != "" && contrast(lk.fg, bg) < 3 {
		lk.fg = ""
	}
	if lk.bg != "" && lk.fg == "" && contrast(cStatusText, lk.bg) < 3 {
		lk.fg = "#161616"
		if contrast(lk.fg, lk.bg) < 3 {
			lk.bg = ""
		}
	}
	if lk == (wLook{}) {
		return nil
	}
	return &lk
}

// ---- colours -------------------------------------------------------------------------------

var cssNamed = map[string]string{
	"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#008000", "lime": "#00ff00",
	"blue": "#0000ff", "yellow": "#ffff00", "orange": "#ffa500", "purple": "#800080", "pink": "#ffc0cb",
	"gray": "#808080", "grey": "#808080", "silver": "#c0c0c0", "gold": "#ffd700", "navy": "#000080",
	"teal": "#008080", "maroon": "#800000", "olive": "#808000", "aqua": "#00ffff", "cyan": "#00ffff",
	"magenta": "#ff00ff", "fuchsia": "#ff00ff", "brown": "#a52a2a", "coral": "#ff7f50", "crimson": "#dc143c",
	"tomato": "#ff6347", "salmon": "#fa8072", "khaki": "#f0e68c", "violet": "#ee82ee", "indigo": "#4b0082",
	"beige": "#f5f5dc", "ivory": "#fffff0", "tan": "#d2b48c", "skyblue": "#87ceeb", "orchid": "#da70d6",
	"lightgray": "#d3d3d3", "lightgrey": "#d3d3d3", "darkgray": "#a9a9a9", "darkgrey": "#a9a9a9",
}

// cssColour reads a CSS colour as "#rrggbb" ("" when it is not one sy can show).
func cssColour(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if c, ok := cssNamed[v]; ok {
		return c
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 || len(h) == 4 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 8 {
			h = h[:6]
		}
		if len(h) == 6 {
			if _, err := strconv.ParseUint(h, 16, 32); err == nil {
				return "#" + h
			}
		}
		return ""
	}
	if strings.HasPrefix(v, "rgb(") || strings.HasPrefix(v, "rgba(") {
		in := v[strings.IndexByte(v, '(')+1:]
		in = strings.TrimSuffix(in, ")")
		parts := strings.FieldsFunc(in, func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return ""
		}
		var rgb [3]int
		for i := 0; i < 3; i++ {
			f, err := strconv.ParseFloat(strings.TrimSuffix(parts[i], "%"), 64)
			if err != nil {
				return ""
			}
			if strings.HasSuffix(parts[i], "%") {
				f = f * 255 / 100
			}
			rgb[i] = max(0, min(255, int(f+0.5)))
		}
		return "#" + hex2(rgb[0]) + hex2(rgb[1]) + hex2(rgb[2])
	}
	return ""
}

func hex2(n int) string {
	s := strconv.FormatInt(int64(n), 16)
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

func luminance(c string) float64 {
	c = cssColour(c)
	if c == "" {
		return 0
	}
	v, _ := strconv.ParseUint(c[1:], 16, 32)
	ch := func(x uint64) float64 {
		f := float64(x) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(v>>16&255) + 0.7152*ch(v>>8&255) + 0.0722*ch(v&255)
}

// contrast is how far apart two colours are to read (1 the same … 21 black on white).
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
