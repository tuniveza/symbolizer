package main

// ---- finding a block of a page in its markup, and changing only it ------------------------------
//
// Editing on the page (web_page.go, the owner asked, 19 Dec 2026) changes the
// markup for you: a block's words, its kind, its place, its look. Each change
// rewrites only that element; every other line stays exactly as it was
// typed.
//
// An element is found by its tag and its number among the elements with that
// tag, in the order they are written (elRef). The page's text view (made from
// the parsed page) and the markup's own tags (read here, with where each one
// starts and ends) count the same way.
//
// A block's words are edited as plain text with a few marks, so no tags need
// typing: **bold**, *slanted*, `code`, [words](page or address) for a link,
// and a new line for a line break.

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// nodeRefs numbers the parsed page's elements as elRef does.
func nodeRefs(nodes []*html.Node) map[*html.Node]elRef {
	refs := map[*html.Node]elRef{}
	count := map[string]int{}
	for _, n := range nodes {
		walkHTML(n, func(c *html.Node) bool {
			if c.Type == html.ElementNode {
				refs[c] = elRef{c.Data, count[c.Data]}
				count[c.Data]++
			}
			return true
		})
	}
	return refs
}

// editBlock says whether an element is a block that can be chosen on the page.
func editBlock(n *html.Node) bool {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.P, atom.Li, atom.Blockquote, atom.Pre,
		atom.Hr, atom.Table, atom.Img, atom.Iframe, atom.Video, atom.Audio, atom.Figure, atom.Figcaption,
		atom.Summary, atom.Details, atom.Div, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Nav,
		atom.Main, atom.Aside, atom.Dt, atom.Dd, atom.Button, atom.Form, atom.Address:
		return true
	case atom.A:
		return hasClass(n, "button")
	}
	return false
}

// ---- the markup's elements, with where they are -------------------------------------------

type srcEl struct {
	ref        elRef
	start      int // its "<"
	open       int // after its start tag
	close      int // its end tag's "<" (no end tag: where it ends)
	end        int // after its end tag
	parent     *srcEl
	kids       []*srcEl
	attrs      []html.Attribute
	void, ends bool // ends: it has its own end tag
}

var srcVoid = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}

// tags a new one of which ends the open one
var autoEnds = map[string]bool{"p": true, "li": true, "dt": true, "dd": true, "tr": true, "td": true, "th": true, "option": true}

// tags that end an open <p>
var endsP = map[string]bool{"address": true, "article": true, "aside": true, "blockquote": true, "details": true, "div": true, "dl": true, "fieldset": true, "figure": true, "footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "header": true, "hr": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true, "table": true, "ul": true}

// srcTree reads the markup's tags: every element, with where it is.
func srcTree(markup string) (root *srcEl, all []*srcEl) {
	root = &srcEl{start: 0, open: 0, close: len(markup), end: len(markup)}
	stack := []*srcEl{root}
	count := map[string]int{}
	z := html.NewTokenizer(strings.NewReader(markup))
	at := 0
	shut := func(e *srcEl, close, end int) {
		e.close, e.end = close, end
	}
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := len(z.Raw())
		from := at
		at += raw
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			name := t.Data
			top := stack[len(stack)-1]
			if top != root && (autoEnds[name] && top.ref.tag == name || top.ref.tag == "p" && endsP[name]) {
				shut(top, from, from)
				stack = stack[:len(stack)-1]
			}
			parent := stack[len(stack)-1]
			e := &srcEl{ref: elRef{name, count[name]}, start: from, open: at, parent: parent, attrs: t.Attr}
			count[name]++
			parent.kids = append(parent.kids, e)
			all = append(all, e)
			if srcVoid[name] || tt == html.SelfClosingTagToken {
				e.void = true
				shut(e, at, at)
				continue
			}
			stack = append(stack, e)
		case html.EndTagToken:
			name, _ := z.TagName()
			k := len(stack) - 1
			for k > 0 && stack[k].ref.tag != string(name) {
				k--
			}
			if k == 0 {
				continue // an end tag with no start
			}
			for j := len(stack) - 1; j > k; j-- {
				shut(stack[j], from, from)
			}
			shut(stack[k], from, at)
			stack[k].ends = true
			stack = stack[:k]
		}
	}
	for j := len(stack) - 1; j > 0; j-- {
		shut(stack[j], len(markup), len(markup))
	}
	return root, all
}

func findSrc(all []*srcEl, ref elRef) *srcEl {
	for _, e := range all {
		if e.ref == ref {
			return e
		}
	}
	return nil
}

func srcAt(all []*srcEl, start int) *srcEl {
	for _, e := range all {
		if e.start == start {
			return e
		}
	}
	return nil
}

func (e *srcEl) attr(k string) string {
	for _, a := range e.attrs {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}

// ownLine: the element starts a line (spaces before it) and ends one; from,
// to are then its whole lines, with the line break after them.
func ownLines(markup string, e *srcEl) (from, to int, ok bool) {
	from = strings.LastIndexByte(markup[:e.start], '\n') + 1
	if strings.TrimSpace(markup[from:e.start]) != "" {
		return e.start, e.end, false
	}
	to = e.end
	rest := markup[to:]
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 {
		if strings.TrimSpace(rest) != "" {
			return e.start, e.end, false
		}
		return from, len(markup), true
	}
	if strings.TrimSpace(rest[:nl]) != "" {
		return e.start, e.end, false
	}
	return from, to + nl + 1, true
}

func indentAt(markup string, at int) string {
	from := strings.LastIndexByte(markup[:at], '\n') + 1
	line := markup[from:]
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return line[:n]
}

// ---- changes ------------------------------------------------------------------------------

// srcDelete takes the element out; at is where what came after it now starts.
func srcDelete(markup string, e *srcEl) (string, int) {
	from, to, _ := ownLines(markup, e)
	if from == e.start && to == e.end { // inside a line: one space beside it goes too
		if to < len(markup) && markup[to] == ' ' {
			to++
		} else if from > 0 && markup[from-1] == ' ' {
			from--
		}
	}
	return markup[:from] + markup[to:], from
}

// srcSibling is the element next to e among its parent's (step -1 or 1), or nil.
func srcSibling(e *srcEl, step int) *srcEl {
	if e.parent == nil {
		return nil
	}
	for i, k := range e.parent.kids {
		if k == e {
			j := i + step
			if j >= 0 && j < len(e.parent.kids) {
				return e.parent.kids[j]
			}
			return nil
		}
	}
	return nil
}

// srcMove swaps e with the element beside it (step -1 up, 1 down); at is
// where e now starts. ok: there was one to swap with.
func srcMove(markup string, e *srcEl, step int) (string, int, bool) {
	o := srcSibling(e, step)
	if o == nil {
		return markup, e.start, false
	}
	a, b := e, o
	if step < 0 {
		a, b = o, e
	}
	as, ae, aok := ownLines(markup, a)
	bs, be, bok := ownLines(markup, b)
	if !aok || !bok || ae > bs {
		as, ae, bs, be = a.start, a.end, b.start, b.end
	}
	out := markup[:as] + markup[bs:be] + markup[ae:bs] + markup[as:ae] + markup[be:]
	es := as
	if e == b {
		es = bs
	}
	off := e.start - es // where e starts inside its piece
	if step < 0 {
		return out, as + off, true
	}
	return out, as + (be - bs) + (bs - ae) + off, true
}

// srcInsertAfter puts text (markup, maybe many lines) after e, as the next
// element beside it; at is where it starts. e nil: at the end of the markup.
func srcInsertAfter(markup string, e *srcEl, text string) (string, int) {
	if e == nil {
		ind := ""
		pre := strings.TrimRight(markup, " \t\n")
		if pre != "" {
			pre += "\n"
		}
		return pre + text + "\n", len(pre) + len(ind)
	}
	if _, to, ok := ownLines(markup, e); ok {
		ind := indentAt(markup, e.start)
		piece := ind + strings.ReplaceAll(text, "\n", "\n"+ind) + "\n"
		if to > 0 && markup[to-1] != '\n' { // the last line, with no line break
			piece = "\n" + piece
			return markup[:to] + piece, to + 1 + len(ind)
		}
		return markup[:to] + piece + markup[to:], to + len(ind)
	}
	text = strings.ReplaceAll(text, "\n", " ")
	return markup[:e.end] + " " + text + markup[e.end:], e.end + 1
}

// srcSetInner puts inner in place of what is inside e, keeping the spaces
// and line breaks it had round it.
func srcSetInner(markup string, e *srcEl, inner string) string {
	old := markup[e.open:e.close]
	lead := old[:len(old)-len(strings.TrimLeft(old, " \t\n\r"))]
	trail := old[len(strings.TrimRight(old, " \t\n\r")):]
	if strings.TrimSpace(old) == "" {
		lead, trail = "", ""
	}
	if strings.Contains(lead, "\n") && strings.Contains(inner, "\n") {
		ind := lead[strings.LastIndexByte(lead, '\n')+1:]
		inner = strings.ReplaceAll(inner, "\n", "\n"+ind)
	}
	close := e.close
	out := markup[:e.open] + lead + inner + trail
	if !e.ends && !e.void { // it had no end tag: it gets one now
		out += "</" + e.ref.tag + ">"
	}
	return out + markup[close:]
}

// srcRetag gives e another tag (h2 → p); its attributes and words stay.
func srcRetag(markup, tag string, e *srcEl) string {
	end := ""
	if e.ends {
		end = "</" + tag + ">"
	} else if !e.void {
		end = "</" + tag + ">"
	}
	startTag := markup[e.start:e.open]
	newStart := "<" + tag + startTag[1+len(e.ref.tag):]
	if !strings.EqualFold(startTag[1:1+len(e.ref.tag)], e.ref.tag) {
		return markup
	}
	return markup[:e.start] + newStart + markup[e.open:e.close] + end + markup[e.end:]
}

// srcSetAttr sets an attribute of e ("" takes it out); only its start tag is written again.
func srcSetAttr(markup string, e *srcEl, key, val string) string {
	z := html.NewTokenizer(strings.NewReader(markup[e.start:e.open]))
	tt := z.Next()
	if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
		return markup
	}
	t := z.Token()
	setAttr(&t, key, val)
	return markup[:e.start] + t.String() + markup[e.open:]
}

// ---- a block's words as plain text with marks -----------------------------------------------

// wordsOf is what is inside e as plain text with marks; ok false when it
// holds more than words, links and bold, slanted or code words (then its
// markup is edited instead).
func wordsOf(markup string, e *srcEl) (string, bool) {
	inner := markup[e.open:e.close]
	ctx := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	if e.ref.tag == "pre" {
		ctx = &html.Node{Type: html.ElementNode, Data: "pre", DataAtom: atom.Pre}
	}
	nodes, err := html.ParseFragment(strings.NewReader(inner), ctx)
	if err != nil {
		return "", false
	}
	if e.ref.tag == "pre" { // code keeps its spaces; only its words
		var b strings.Builder
		for _, n := range nodes {
			ok := true
			walkHTML(n, func(c *html.Node) bool {
				if c.Type == html.ElementNode && c.DataAtom != atom.Code && c.DataAtom != atom.Span {
					ok = false
				}
				if c.Type == html.TextNode {
					b.WriteString(c.Data)
				}
				return true
			})
			if !ok {
				return "", false
			}
		}
		return strings.Trim(b.String(), "\n"), true
	}
	var b strings.Builder
	ok := true
	var put func(n *html.Node)
	put = func(n *html.Node) {
		if !ok {
			return
		}
		kids := func() {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				put(c)
			}
		}
		switch n.Type {
		case html.TextNode:
			b.WriteString(markEscape(spaces.ReplaceAllString(n.Data, " ")))
			return
		case html.CommentNode:
			return
		case html.ElementNode:
		default:
			ok = false
			return
		}
		plain := len(n.Attr) == 0
		switch {
		case (n.DataAtom == atom.Strong || n.DataAtom == atom.B) && plain:
			b.WriteString("**")
			kids()
			b.WriteString("**")
		case (n.DataAtom == atom.Em || n.DataAtom == atom.I) && plain:
			b.WriteString("*")
			kids()
			b.WriteString("*")
		case n.DataAtom == atom.Code && plain:
			b.WriteString("`" + strings.ReplaceAll(textOf(n), "`", "'") + "`")
		case n.DataAtom == atom.Br:
			b.WriteString("\n")
		case n.DataAtom == atom.A && len(n.Attr) == 1 && n.Attr[0].Key == "href":
			b.WriteString("[")
			kids()
			b.WriteString("](" + n.Attr[0].Val + ")")
		default:
			ok = false
		}
	}
	for _, n := range nodes {
		put(n)
	}
	if !ok {
		return "", false
	}
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n"), true
}

func markEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `*`, `\*`, "`", "\\`", `[`, `\[`)
	return r.Replace(s)
}

// markupOfWords writes plain text with marks back as markup.
func markupOfWords(s string) string {
	rs := []rune(s)
	var b strings.Builder
	var walk func(from, to int)
	esc := func(r rune) {
		switch r {
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			b.WriteString("&amp;")
		case '\n':
			b.WriteString("<br>")
		default:
			b.WriteRune(r)
		}
	}
	find := func(from, to int, mark string) int { // the closing mark, not escaped
		mr := []rune(mark)
		for i := from; i+len(mr) <= to; i++ {
			if rs[i] == '\\' {
				i++
				continue
			}
			if string(rs[i:i+len(mr)]) == mark && i > from {
				return i
			}
		}
		return -1
	}
	walk = func(from, to int) {
		for i := from; i < to; i++ {
			r := rs[i]
			switch {
			case r == '\\' && i+1 < to:
				i++
				esc(rs[i])
			case r == '*' && i+1 < to && rs[i+1] == '*':
				if j := find(i+2, to, "**"); j >= 0 {
					b.WriteString("<strong>")
					walk(i+2, j)
					b.WriteString("</strong>")
					i = j + 1
					continue
				}
				esc(r)
			case r == '*':
				if j := find(i+1, to, "*"); j >= 0 {
					b.WriteString("<em>")
					walk(i+1, j)
					b.WriteString("</em>")
					i = j
					continue
				}
				esc(r)
			case r == '`':
				if j := find(i+1, to, "`"); j >= 0 {
					b.WriteString("<code>")
					for _, c := range rs[i+1 : j] {
						esc(c)
					}
					b.WriteString("</code>")
					i = j
					continue
				}
				esc(r)
			case r == '[':
				if j := find(i+1, to, "]"); j >= 0 && j+1 < to && rs[j+1] == '(' {
					if k := find(j+2, to, ")"); k >= 0 {
						href := strings.TrimSpace(string(rs[j+2 : k]))
						b.WriteString(`<a href="` + strings.ReplaceAll(htmlEscape(href), `"`, "&quot;") + `">`)
						walk(i+1, j)
						b.WriteString("</a>")
						i = k
						continue
					}
				}
				esc(r)
			default:
				esc(r)
			}
		}
	}
	walk(0, len(rs))
	return b.String()
}

// srcInsertBefore puts text (markup, maybe many lines) just above e, as the
// element before it; at is where it starts.
func srcInsertBefore(markup string, e *srcEl, text string) (string, int) {
	if from, _, ok := ownLines(markup, e); ok {
		ind := indentAt(markup, e.start)
		piece := ind + strings.ReplaceAll(text, "\n", "\n"+ind) + "\n"
		return markup[:from] + piece + markup[from:], from + len(ind)
	}
	text = strings.ReplaceAll(text, "\n", " ")
	return markup[:e.start] + text + " " + markup[e.start:], e.start
}

// srcMoveTo moves e to just above t (after: just under it); at is where e
// now starts. why says why it did not move ("" when it did).
func srcMoveTo(markup string, e, t *srcEl, after bool) (out string, at int, why string) {
	if t == e || t.start >= e.start && t.end <= e.end {
		return markup, e.start, "it cannot go inside itself"
	}
	cs, ce, eOwn := ownLines(markup, e)
	if !eOwn { // inside a line: one space beside it goes too
		if ce < len(markup) && markup[ce] == ' ' {
			ce++
		} else if cs > 0 && markup[cs-1] == ' ' {
			cs--
		}
	}
	ts, te, tOwn := ownLines(markup, t)
	ip := ts
	if after {
		ip = te
	}
	if ip >= cs && ip <= ce {
		return markup, e.start, "it is there already"
	}
	raw := markup[e.start:e.end]
	var piece string
	off := 0 // where e starts in the piece
	switch {
	case tOwn:
		ind := indentAt(markup, t.start)
		old := indentAt(markup, e.start)
		lines := strings.Split(raw, "\n")
		for i := 1; i < len(lines); i++ { // its own lines keep their place under it
			lines[i] = ind + strings.TrimPrefix(lines[i], old)
		}
		piece = ind + strings.Join(lines, "\n") + "\n"
		off = len(ind)
		if after && te > 0 && markup[te-1] != '\n' { // the last line, with no line break
			piece = "\n" + strings.TrimSuffix(piece, "\n")
			off++
		}
	case after:
		piece, off = " "+raw, 1
	default:
		piece = raw + " "
	}
	if ip < cs {
		return markup[:ip] + piece + markup[ip:cs] + markup[ce:], ip + off, ""
	}
	return markup[:cs] + markup[ce:ip] + piece + markup[ip:], ip - (ce - cs) + off, ""
}
