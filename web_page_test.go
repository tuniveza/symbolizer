package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ---- the markup's elements and changes to them ---------------------------------------------

func TestSrcTreeFindsElements(t *testing.T) {
	src := "<h1>Hi</h1>\n<p>one <b>two</b>\n<p>three\n<ul>\n  <li>a\n  <li>b</li>\n</ul>\n<img src=x.png alt=pic>"
	_, all := srcTree(src)
	p1 := findSrc(all, elRef{"p", 1})
	if p1 == nil || strings.TrimSpace(src[p1.open:p1.close]) != "three" || p1.ends {
		t.Fatalf("the second <p> (no end tag) should hold “three”: %+v", p1)
	}
	li0 := findSrc(all, elRef{"li", 0})
	if li0 == nil || strings.TrimSpace(src[li0.open:li0.close]) != "a" {
		t.Fatalf("the first <li> should end where the second starts")
	}
	img := findSrc(all, elRef{"img", 0})
	if img == nil || !img.void || img.attr("src") != "x.png" {
		t.Fatalf("the picture should be found: %+v", img)
	}
	// the parsed page numbers elements the same way
	refs := nodeRefs(parseMarkup(src))
	seen := map[elRef]bool{}
	for _, r := range refs {
		seen[r] = true
	}
	for _, r := range []elRef{{"h1", 0}, {"p", 0}, {"p", 1}, {"li", 1}, {"img", 0}} {
		if !seen[r] {
			t.Fatalf("the parsed page should have %v", r)
		}
	}
}

func TestWordsRoundTrip(t *testing.T) {
	src := `<p>Go <strong>now</strong>, <em>please</em>: <a href="about">about us</a><br>and <code>x &lt; 2</code> 3 * 4</p>`
	_, all := srcTree(src)
	e := findSrc(all, elRef{"p", 0})
	words, ok := wordsOf(src, e)
	if !ok {
		t.Fatalf("simple words should be editable")
	}
	want := "Go **now**, *please*: [about us](about)\nand `x < 2` 3 \\* 4"
	if words != want {
		t.Fatalf("words:\n got %q\nwant %q", words, want)
	}
	back := markupOfWords(words)
	if back != `Go <strong>now</strong>, <em>please</em>: <a href="about">about us</a><br>and <code>x &lt; 2</code> 3 * 4` {
		t.Fatalf("back to markup: %s", back)
	}
	// more than words: not editable as words
	src2 := `<div><img src=a.png><p>x</p></div>`
	_, all2 := srcTree(src2)
	if _, ok := wordsOf(src2, findSrc(all2, elRef{"div", 0})); ok {
		t.Fatalf("a box with a picture and a paragraph is not plain words")
	}
}

func TestSrcChanges(t *testing.T) {
	src := "<h2>A</h2>\n<p>B</p>\n<p>C</p>\n"
	_, all := srcTree(src)
	b := findSrc(all, elRef{"p", 0})
	out, at, ok := srcMove(src, b, -1)
	if !ok || out != "<p>B</p>\n<h2>A</h2>\n<p>C</p>\n" || !strings.HasPrefix(out[at:], "<p>B") {
		t.Fatalf("move up:\n%s (at %d)", out, at)
	}
	out, at, ok = srcMove(src, b, 1)
	if !ok || out != "<h2>A</h2>\n<p>C</p>\n<p>B</p>\n" || !strings.HasPrefix(out[at:], "<p>B") {
		t.Fatalf("move down:\n%s (at %d)", out, at)
	}
	out, _ = srcDelete(src, b)
	if out != "<h2>A</h2>\n<p>C</p>\n" {
		t.Fatalf("delete:\n%s", out)
	}
	out, at = srcInsertAfter(src, b, "<p>New</p>")
	if out != "<h2>A</h2>\n<p>B</p>\n<p>New</p>\n<p>C</p>\n" || !strings.HasPrefix(out[at:], "<p>New") {
		t.Fatalf("insert:\n%s", out)
	}
	h := findSrc(all, elRef{"h2", 0})
	if out := srcRetag(src, "p", h); out != "<p>A</p>\n<p>B</p>\n<p>C</p>\n" {
		t.Fatalf("retag:\n%s", out)
	}
	if out := srcSetAttr(src, h, "style", "color: #ff6600"); !strings.HasPrefix(out, `<h2 style="color: #ff6600">A</h2>`) {
		t.Fatalf("style:\n%s", out)
	}
	// indented lines keep their indent
	src = "<ul>\n  <li>a</li>\n  <li>b</li>\n</ul>"
	_, all = srcTree(src)
	out, _ = srcInsertAfter(src, findSrc(all, elRef{"li", 0}), "<li>new</li>")
	if out != "<ul>\n  <li>a</li>\n  <li>new</li>\n  <li>b</li>\n</ul>" {
		t.Fatalf("insert in a list:\n%s", out)
	}
}

func TestCSSRules(t *testing.T) {
	css := "/* top */\nbody { margin: 0; }\n@media (max-width: 600px) { h2 { color: red; } }\nh2 {\n  color: #fff;\n}"
	out := setRuleDecl(css, "h2", "color", "#ff6600")
	if !strings.Contains(out, "h2 {\n  color: #ff6600;\n}") || !strings.Contains(out, "@media (max-width: 600px) { h2 { color: red; } }") {
		t.Fatalf("set in the top rule only:\n%s", out)
	}
	out = setRuleDecl(out, ".card", "border-radius", "14px")
	if !strings.HasSuffix(out, ".card {\n  border-radius: 14px;\n}") {
		t.Fatalf("a new rule goes at the end:\n%s", out)
	}
	out = setRuleDecl(out, ".card", "border-radius", "")
	if strings.Contains(out, ".card") {
		t.Fatalf("an empty rule goes:\n%s", out)
	}
	if got := declVal(ruleDecls(out, "body"), "margin"); got != "0" {
		t.Fatalf("body margin = %q", got)
	}
	if cssColour("#f60") != "#ff6600" || cssColour("rgb(255, 102, 0)") != "#ff6600" || cssColour("var(--x)") != "" {
		t.Fatalf("colours")
	}
}

func TestLayoutShowsChosenLook(t *testing.T) {
	L := layoutMarkupCSS(`<h2>Hi</h2><p style="color: #52b788; text-align: left">Words here</p><p class="x">More</p>`, ".x { font-weight: bold }", 60, true)
	if len(L.units) != 3 || L.units[1] != (elRef{"p", 0}) {
		t.Fatalf("units: %v", L.units)
	}
	r := L.unitRows[1]
	ln := L.lines[r[0]]
	if ln.align != "left" || ln.runs[0].lk == nil || ln.runs[0].lk.fg != "#52b788" {
		t.Fatalf("the paragraph should be green and on the left: %+v", ln)
	}
	if lk := L.lines[L.unitRows[2][0]].runs[0].lk; lk == nil || lk.bold != 1 {
		t.Fatalf(".x should be bold")
	}
	// a colour too dark to read on the page is left out
	L = layoutMarkupCSS(`<p style="color: #111">Dark</p>`, "", 60, true)
	if lk := L.lines[0].runs[0].lk; lk != nil && lk.fg != "" {
		t.Fatalf("an unreadable colour should be left out: %+v", lk)
	}
}

// ---- editing on the page, through the keys ----------------------------------------------------

func newPageEditTest(t *testing.T) *Model {
	t.Helper()
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.setMode(webMode)
	m.webNewSite("Garden")
	d := m.web.doc
	d.site.Pages = append(d.site.Pages, &sitePage{Name: "about", Title: "About", HTML: "<p>x</p>"})
	d.site.page(d.page).HTML = "<h1>Garden</h1>\n<p>Old words</p>\n<p>Second</p>"
	m.webSave("")
	return m
}

func TestWebPageEditing(t *testing.T) {
	m := newPageEditTest(t)
	d := m.web.doc
	page := func() string { return d.site.page(d.page).HTML }
	press(m, "w")
	if m.web.pe == nil {
		t.Fatalf("W should turn on page editing")
	}
	press(m, "down") // the first paragraph
	if ref, _ := m.webUnit(); ref != (elRef{"p", 0}) {
		t.Fatalf("↓ should choose the first paragraph, got %v", ref)
	}
	// change its words by typing
	press(m, "enter")
	press(m, "ctrl+a")
	typeStr(m, "New ")
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'b', Mod: tea.ModCtrl}))
	typeStr(m, "bold")
	press(m, "right")
	press(m, "right")
	typeStr(m, " words")
	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "✎ its words") || !strings.Contains(screen, "New **bold** words") {
		t.Fatalf("the field should show on the page:\n%s", screen)
	}
	press(m, "enter")
	if !strings.Contains(page(), "<p>New <strong>bold</strong> words</p>") {
		t.Fatalf("the words should be in the markup:\n%s", page())
	}
	ex := siteExportDir(d.path)
	if b, _ := os.ReadFile(filepath.Join(ex, "index.html")); !strings.Contains(string(b), "New <strong>bold</strong> words") {
		t.Fatalf("the web page should be written again")
	}
	// the look: words colour, just this one
	press(m, "alt+s")
	if m.web.pe.look == nil {
		t.Fatalf("Alt+S should open the look panel")
	}
	screen = ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "✦ Look") || !strings.Contains(screen, "Words colour") || !strings.Contains(screen, "just this one") {
		t.Fatalf("the look panel should show:\n%s", screen)
	}
	press(m, "right") // Words colour → Ember
	if !strings.Contains(page(), `<p style="color: #ff6600">New`) {
		t.Fatalf("the colour should be the paragraph's style:\n%s", page())
	}
	// every paragraph on every page
	press(m, "up")
	press(m, "right")
	press(m, "right")
	press(m, "down")
	press(m, "down") // Background
	press(m, "right")
	press(m, "right") // Ember
	if declVal(ruleDecls(d.site.CSS, "p"), "background") != "#ff6600" {
		t.Fatalf("the site's CSS should have the rule:\n%s", d.site.CSS)
	}
	press(m, "ctrl+z")
	press(m, "ctrl+z")
	if strings.Contains(d.site.CSS, "background: #ff6600") {
		t.Fatalf("Ctrl+Z should take it back:\n%s", d.site.CSS)
	}
	press(m, "esc")
	if m.web.pe.look != nil {
		t.Fatalf("Esc should close the look panel")
	}
	// add a heading under it, and type its words
	press(m, "ctrl+t")
	if m.picker == nil {
		t.Fatalf("Ctrl+T should list blocks to add")
	}
	for i, it := range m.picker.items {
		if strings.Contains(ansi.Strip(it.label), "Heading  ·") {
			m.picker.sel = i
		}
	}
	press(m, "enter")
	if m.web.pe.field == nil {
		t.Fatalf("a new heading's words should be ready to type")
	}
	typeStr(m, "Flowers")
	press(m, "enter")
	if !strings.Contains(page(), "</p>\n<h2>Flowers</h2>\n<p>Second</p>") {
		t.Fatalf("the heading should go under the paragraph:\n%s", page())
	}
	// move it up, change its kind, take it out
	press(m, "alt+up")
	if !strings.Contains(page(), "<h1>Garden</h1>\n<h2>Flowers</h2>\n<p style") {
		t.Fatalf("Alt+↑ should move it up:\n%s", page())
	}
	press(m, "alt+k")
	if m.picker == nil {
		t.Fatalf("Alt+K should list kinds")
	}
	m.picker.sel = 2 // small heading
	press(m, "enter")
	if !strings.Contains(page(), "<h3>Flowers</h3>") {
		t.Fatalf("it should be a small heading:\n%s", page())
	}
	press(m, "delete")
	press(m, "delete")
	if strings.Contains(page(), "Flowers") {
		t.Fatalf("Delete twice should take it out:\n%s", page())
	}
	press(m, "ctrl+z")
	if !strings.Contains(page(), "<h3>Flowers</h3>") {
		t.Fatalf("Ctrl+Z should put it back:\n%s", page())
	}
	press(m, "esc")
	if m.web.pe != nil {
		t.Fatalf("Esc should end page editing")
	}
}

// Typing on a chosen block starts changing its words; Esc leaves them as they were.
func TestWebPageTypeAndEsc(t *testing.T) {
	m := newPageEditTest(t)
	d := m.web.doc
	press(m, "w")
	press(m, "down")
	press(m, "down")
	typeStr(m, "!")
	if f := m.web.pe.field; f == nil || string(f.text) != "Second!" {
		t.Fatalf("typing should change the words, got %+v", m.web.pe.field)
	}
	press(m, "esc")
	if strings.Contains(d.site.page(d.page).HTML, "Second!") {
		t.Fatalf("Esc should leave the words as they were")
	}
	// a click on the chosen block opens its words; a click on another chooses it
	m.View()
	w := m.web
	L := m.webLayout()
	row := L.unitRows[0][0] - d.scroll + w.bodyY
	click := func(x, y int) {
		m.Update(tea.MouseClickMsg(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		m.Update(tea.MouseReleaseMsg(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
	}
	click(w.colX+w.colW/2, row)
	if ref, _ := m.webUnit(); ref != (elRef{"h1", 0}) {
		t.Fatalf("a click should choose the heading, got %v", ref)
	}
	click(w.colX+w.colW/2, row)
	if m.web.pe.field == nil {
		t.Fatalf("a click on the chosen block should open its words")
	}
}

func TestSrcMoveTo(t *testing.T) {
	src := "<h1>A</h1>\n<p>B</p>\n<ul>\n  <li>x</li>\n  <li>y</li>\n</ul>\n<p>C</p>"
	_, all := srcTree(src)
	c, h := findSrc(all, elRef{"p", 1}), findSrc(all, elRef{"h1", 0})
	out, at, why := srcMoveTo(src, c, h, false)
	if why != "" || out != "<p>C</p>\n<h1>A</h1>\n<p>B</p>\n<ul>\n  <li>x</li>\n  <li>y</li>\n</ul>\n" || !strings.HasPrefix(out[at:], "<p>C") {
		t.Fatalf("C above A:\n%q (at %d, %s)", out, at, why)
	}
	out, at, why = srcMoveTo(src, h, c, true)
	if why != "" || !strings.HasSuffix(out, "<p>C</p>\n<h1>A</h1>") || !strings.HasPrefix(out[at:], "<h1>A") {
		t.Fatalf("A under C (the last line):\n%q (at %d, %s)", out, at, why)
	}
	y, b := findSrc(all, elRef{"li", 1}), findSrc(all, elRef{"p", 0})
	out, _, why = srcMoveTo(src, b, y, false) // beside the list's items: no, beside the list (liftOut does that)
	if why != "" || !strings.Contains(out, "  <p>B</p>\n  <li>y</li>") {
		t.Fatalf("srcMoveTo itself puts it where asked:\n%s", out)
	}
	if _, _, why := srcMoveTo(src, b, b, true); why == "" {
		t.Fatalf("a block cannot go beside itself")
	}
}

// Drag a block to move it; drag a part from the tray onto the page; a click on a part adds it.
func TestWebPageDragAndDrop(t *testing.T) {
	m := newPageEditTest(t)
	d := m.web.doc
	page := func() string { return d.site.page(d.page).HTML }
	press(m, "w")
	m.View()
	w := m.web
	pe := w.pe
	L := m.webLayout()
	rowOf := func(u int) int { return L.unitRows[u][0] - d.scroll + w.bodyY }
	x := w.colX + w.colW/2
	drag := func(x0, y0, x1, y1 int) {
		m.Update(tea.MouseClickMsg(tea.Mouse{X: x0, Y: y0, Button: tea.MouseLeft}))
		m.View()
		m.Update(tea.MouseMotionMsg(tea.Mouse{X: x1, Y: y1, Button: tea.MouseLeft}))
		screen := ansi.Strip(m.View().Content)
		if !strings.Contains(screen, "here ✦") {
			t.Fatalf("a glowing line should show where it lands:\n%s", screen)
		}
		m.Update(tea.MouseReleaseMsg(tea.Mouse{X: x1, Y: y1, Button: tea.MouseLeft}))
		m.View()
		L = m.webLayout()
	}
	if pe.trayW == 0 {
		t.Fatalf("the parts tray should show beside the page")
	}
	// "Second" dragged up onto the big heading: it goes above it
	drag(x, rowOf(2), x, rowOf(0))
	if !strings.HasPrefix(page(), "<p>Second</p>\n<h1>Garden</h1>\n<p>Old words</p>") {
		t.Fatalf("Second should be at the top:\n%s", page())
	}
	if ref, _ := m.webUnit(); ref != (elRef{"p", 0}) {
		t.Fatalf("the moved block should stay chosen, got %v", ref)
	}
	press(m, "ctrl+z")
	L = m.webLayout()
	if !strings.HasPrefix(page(), "<h1>Garden</h1>") {
		t.Fatalf("Ctrl+Z should put it back:\n%s", page())
	}
	// a Heading from the tray dropped on the last paragraph: it goes under it
	m.View()
	heading := -1
	for i, pt := range webMarkupParts {
		if pt.name == "Heading" {
			heading = i
		}
	}
	tx := m.width - pe.trayW/2
	drag(tx, pe.trayY+heading, x, rowOf(2))
	if pe.field == nil {
		t.Fatalf("the dropped heading's words should be ready to type")
	}
	typeStr(m, "Flowers")
	press(m, "enter")
	if !strings.HasSuffix(strings.TrimSpace(page()), "<p>Second</p>\n<h2>Flowers</h2>") {
		t.Fatalf("the heading should go under the last paragraph:\n%s", page())
	}
	// a click on a part: under the chosen block
	press(m, "home")
	m.View()
	divider := -1
	for i, pt := range webMarkupParts {
		if pt.name == "Divider" {
			divider = i
		}
	}
	m.Update(tea.MouseClickMsg(tea.Mouse{X: tx, Y: pe.trayY + divider, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: tx, Y: pe.trayY + divider, Button: tea.MouseLeft}))
	if !strings.HasPrefix(page(), "<h1>Garden</h1>\n<hr>\n<p>Old words</p>") {
		t.Fatalf("a click on Divider should put it under the heading:\n%s", page())
	}
	// let go over the tray: nothing
	before := page()
	m.View()
	L = m.webLayout()
	m.Update(tea.MouseClickMsg(tea.Mouse{X: x, Y: rowOf(1), Button: tea.MouseLeft}))
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: tx, Y: rowOf(1) + 3, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: tx, Y: rowOf(1) + 3, Button: tea.MouseLeft}))
	if page() != before {
		t.Fatalf("letting go over the tray should change nothing:\n%s", page())
	}
}
