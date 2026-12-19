package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A .website file keeps every page, its markup and CSS, and reads back the same.
func TestSiteRoundTrip(t *testing.T) {
	s := &site{Title: "Garden", Home: "index", CSS: "body { color: red; }", Pages: []*sitePage{
		{Name: "index", Title: "Home", HTML: "<h1>Hi</h1>\n✦ page  not-a-page\n<p>x</p>"},
		{Name: "about", Title: "About us", CSS: ".a { b: c; }", HTML: "<p>About</p>"},
	}}
	got := parseSite(s.text())
	if got.Title != "Garden" || got.Home != "index" || got.CSS != s.CSS || len(got.Pages) != 2 {
		t.Fatalf("read back %+v", got)
	}
	if got.Pages[0].HTML != s.Pages[0].HTML {
		t.Fatalf("a markup line starting with ✦ changed: %q", got.Pages[0].HTML)
	}
	if got.Pages[1].CSS != ".a { b: c; }" || got.Pages[1].Title != "About us" {
		t.Fatalf("page 2: %+v", got.Pages[1])
	}
	if p, _, ok := got.siteLink("about.html#team"); !ok || p == nil || p.Name != "about" {
		t.Fatalf("about.html should be the page about")
	}
	if _, _, ok := got.siteLink("https://example.com/about"); ok {
		t.Fatalf("an address is not a page of the site")
	}
}

// A folder of HTML pages becomes one site; links between its pages become page names.
func TestSiteFromFolder(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "blog"), 0o755)
	os.WriteFile(filepath.Join(dir, "style.css"), []byte("h1 { color: orange; }"), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html><head><title>My site</title><link rel="stylesheet" href="style.css"><style>.x{y:z}</style><script>alert(1)</script></head>
<body><h1>Welcome</h1><p>See <a href="blog/first.html">the first post</a> and <a href="https://youtube.com/watch?v=abc">a video</a>.</p></body></html>`), 0o644)
	os.WriteFile(filepath.Join(dir, "blog", "first.html"), []byte(`<html><head><title>First</title><link rel="stylesheet" href="../style.css"></head><body><p><a href="../index.html">home</a></p><img src="../pic.png" alt="a cat"></body></html>`), 0o644)
	s, err := siteFromFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pages) != 2 || s.Pages[0].Name != "index" || s.Pages[1].Name != "blog/first" {
		t.Fatalf("pages: %v %v", s.Pages[0].Name, s.Pages[len(s.Pages)-1].Name)
	}
	if !strings.Contains(s.Pages[0].HTML, `href="blog/first"`) || !strings.Contains(s.Pages[1].HTML, `href="index"`) {
		t.Fatalf("links not made page names:\n%s\n%s", s.Pages[0].HTML, s.Pages[1].HTML)
	}
	if strings.Contains(s.Pages[0].HTML, "alert") {
		t.Fatalf("the script was kept")
	}
	if !strings.Contains(s.CSS, "orange") || strings.Count(s.CSS, "orange") != 1 || s.Pages[0].CSS != ".x{y:z}" {
		t.Fatalf("css: site %q page %q", s.CSS, s.Pages[0].CSS)
	}
	if !strings.Contains(s.Pages[1].HTML, `src="pic.png"`) {
		t.Fatalf("a picture's path should be from the site's root: %s", s.Pages[1].HTML)
	}
	L := layoutMarkup(s.Pages[0].HTML, 60)
	if len(L.links) != 2 || !L.links[1].video {
		t.Fatalf("links: %+v", L.links)
	}
}

// Every line of a page is centred in its column.
func TestLayoutCentred(t *testing.T) {
	if h := runsText(layoutMarkup("<h1>My Home</h1>", 60).lines[0].runs); h != "M\u00a0Y\u00a0\u00a0\u00a0H\u00a0O\u00a0M\u00a0E" {
		t.Fatalf("a big heading should keep the gap between words: %q", h)
	}
	L := layoutMarkup("<h1>Hi</h1><p>one two</p><ul><li>a</li></ul><table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>", 40)
	for i := range L.lines {
		line := ansi.Strip(L.paint(i, 40, -1, "#000000"))
		if ansi.StringWidth(line) != 40 {
			t.Fatalf("line %d is %d wide", i, ansi.StringWidth(line))
		}
		tr := strings.TrimSpace(line)
		if tr == "" {
			continue
		}
		l := strings.Index(line, string([]rune(tr)[0]))
		r := len([]rune(line)) - len([]rune(strings.TrimRight(line, " "))) // spaces on the right
		lw := len([]rune(line[:l]))
		if d := lw - r; d < -1 || d > 1 {
			t.Fatalf("line %d %q is not centred (%d left, %d right)", i, line, lw, r)
		}
	}
}

// Stamper's pages become a site, written as web pages; Web mode opens and edits it.
func TestStampToWebsiteAndWebMode(t *testing.T) {
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	dir := t.TempDir()
	p := filepath.Join(dir, "garden.stamped")
	os.WriteFile(p, []byte("◆ title\nMy Garden\n\n¶ text\nRoses are red.\n- one\n- two\n\n▁ footer\nbye\n\n◆ title\nSecond page\n\n▁ footer\n"), 0o644)
	m.openPath(p)
	if m.mode != stampMode {
		t.Fatalf("a .stamped file should open in Stamper")
	}
	press(m, "alt+shift+w")
	site := filepath.Join(web, "my-garden.website")
	if !fileExists(site) {
		t.Fatalf("no website made: %s", m.msg)
	}
	ex := filepath.Join(web, "my-garden")
	idx, err := os.ReadFile(filepath.Join(ex, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(idx), "<h1>My Garden</h1>") || !strings.Contains(string(idx), "<h2>Second page</h2>") || !strings.Contains(string(idx), "<li>one</li>") || fileExists(filepath.Join(ex, "second-page.html")) {
		t.Fatalf("one page, with the second stamp page under the first and the list as a list:\n%s", idx)
	}
	css, _ := os.ReadFile(filepath.Join(ex, "style.css"))
	if !strings.Contains(string(css), "justify-content: center") || !strings.Contains(string(css), "#161616") {
		t.Fatalf("the style should be Emberistal and centred")
	}

	// Web mode lists it (its web pages folder is not listed again) and opens it
	m.setMode(webMode)
	if n := len(m.web.entries); n != 1 {
		t.Fatalf("%d entries in the list, want 1", n)
	}
	m.web.doc = nil
	press(m, "enter")
	if m.web.doc == nil || m.webPage().Title != "My Garden" {
		t.Fatalf("Enter should open the website")
	}
	press(m, "n") // a second page, made in Web mode
	typeStr(m, "Second page\n")
	if m.webPage().Name != "second-page" {
		t.Fatalf("N should make and show the second page, got %s", m.webPage().Name)
	}
	press(m, "backspace")
	if m.webPage().Name != "index" {
		t.Fatalf("Backspace should go back")
	}

	// E: the markup editor; typing and Esc keep it, and the web pages are written again
	press(m, "e")
	if m.web.edit == nil || m.web.edit.lang != "html" {
		t.Fatalf("E should open the markup editor")
	}
	if m.buf.Path == p {
		t.Fatalf("the editor should edit the page, not the file on screen")
	}
	press(m, "ctrl+end")
	m.Update(tea.PasteMsg{Content: "\n<p><a href=\"second-page\">next</a></p>"})
	press(m, "esc")
	if m.web.edit != nil {
		t.Fatalf("Esc should close the editor")
	}
	if m.buf.Path != p {
		t.Fatalf("closing the editor should bring back the file on screen, got %s", m.buf.Path)
	}
	idx, _ = os.ReadFile(filepath.Join(ex, "index.html"))
	if !strings.Contains(string(idx), `<a href="second-page.html">next</a>`) {
		t.Fatalf("the edit did not reach index.html:\n%s", idx)
	}
	press(m, "tab")
	press(m, "enter")
	if m.webPage().Name != "second-page" {
		t.Fatalf("following a link to a page should switch to it")
	}

	// S: the CSS, the site's and the page's own, as one text
	press(m, "s")
	if m.web.edit == nil || m.web.edit.lang != "css" {
		t.Fatalf("S should open the CSS editor")
	}
	press(m, "ctrl+end")
	m.Update(tea.PasteMsg{Content: "\n.only { color: gold; }"})
	press(m, "esc")
	if pg := m.webPage(); pg.CSS != ".only { color: gold; }" {
		t.Fatalf("page css = %q", pg.CSS)
	}
	if !strings.Contains(m.web.doc.site.CSS, "justify-content") {
		t.Fatalf("the site's CSS was lost")
	}
	sec, _ := os.ReadFile(filepath.Join(ex, "second-page.html"))
	if !strings.Contains(string(sec), ".only { color: gold; }") {
		t.Fatalf("the page's own CSS should be in its web page")
	}
	// Ctrl+Z in the editor
	press(m, "e")
	typeStr(m, "zzz")
	press(m, "ctrl+z")
	if strings.Contains(m.buf.Text(), "zzz") {
		t.Fatalf("Ctrl+Z should take the typing back")
	}
	press(m, "esc")

	// N: a new page; D twice deletes it
	press(m, "n")
	typeStr(m, "Third one\n")
	if m.webPage().Name != "third-one" || len(m.web.doc.site.Pages) != 3 {
		t.Fatalf("N should make a page and show it")
	}
	press(m, "d")
	press(m, "d")
	if len(m.web.doc.site.Pages) != 2 || fileExists(filepath.Join(ex, "third-one.html")) {
		t.Fatalf("D twice should delete the page and its web page")
	}
	// the drawing holds together
	out := m.View().Content
	if !strings.Contains(ansi.Strip(out), "My Garden") || !strings.Contains(ansi.Strip(out), "✦ CSS") {
		t.Fatalf("the page and its CSS should show")
	}
}

func TestSplitWebCSS(t *testing.T) {
	s := &site{CSS: "a{b:c}"}
	p := &sitePage{Name: "x", CSS: "d{e:f}"}
	a, b := splitWebCSS(webCSSOf(s, p))
	if a != "a{b:c}" || b != "d{e:f}" {
		t.Fatalf("got %q %q", a, b)
	}
}

func TestVideoHost(t *testing.T) {
	for _, u := range []string{"https://www.youtube.com/watch?v=x", "https://youtu.be/x", "https://vimeo.com/1", "clip.mp4"} {
		if !videoHost(u) {
			t.Fatalf("%s is a video", u)
		}
	}
	if videoHost("https://example.com/page") {
		t.Fatalf("not a video")
	}
	if got := videoAddr("//www.youtube.com/embed/abc?rel=0"); got != "https://www.youtube.com/watch?v=abc" {
		t.Fatalf("videoAddr = %s", got)
	}
}

// The editor is sy's own: Emmet expands on Tab, Ctrl+T puts in parts of a
// page (a button to a page asks which), its lines are centred, and keys
// that open files are kept out.
func TestWebEditorEmmetAndParts(t *testing.T) {
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.setMode(webMode)
	m.webNewSite("Tools")
	d := m.web.doc
	d.site.Pages = append(d.site.Pages, &sitePage{Name: "shed", Title: "The Shed", HTML: "<p>x</p>"})
	press(m, "e")
	press(m, "ctrl+end")
	press(m, "end")
	press(m, "enter")
	typeStr(m, "ul>li*2")
	press(m, "tab")
	if got := m.buf.Text(); !strings.Contains(got, "<ul>") || strings.Count(got, "<li>") != 2 {
		t.Fatalf("Tab should expand ul>li*2:\n%s", got)
	}
	press(m, "ctrl+end")
	press(m, "end")
	press(m, "enter")
	press(m, "ctrl+t")
	if m.picker == nil {
		t.Fatalf("Ctrl+T should list the parts")
	}
	press(m, "enter") // Button to a page
	if m.picker == nil {
		t.Fatalf("a button to a page should ask which page")
	}
	press(m, "down")
	press(m, "enter") // The Shed
	if got := m.buf.Text(); !strings.Contains(got, `<a class="button" href="shed">The Shed</a>`) {
		t.Fatalf("the button was not put in:\n%s", got)
	}
	press(m, "ctrl+o") // would open the file manager: kept out
	if m.showTree {
		t.Fatalf("Ctrl+O must not open files while a page is edited")
	}
	// centred: a short line sits in the middle of the box
	box := ansi.Strip(m.webEditBox())
	for _, row := range strings.Split(box, "\n") {
		if strings.Contains(row, "<ul>") {
			l := strings.Index(row, "<ul>")
			mid := len([]rune(row)) / 2
			if i := len([]rune(row[:l])); i < mid-20 || i > mid {
				t.Fatalf("<ul> should be near the middle of its row (at %d of %d):\n%s", i, len([]rune(row)), row)
			}
		}
	}
	press(m, "esc")
	if m.web.edit != nil {
		t.Fatalf("Esc should close the editor")
	}
	idx, _ := os.ReadFile(filepath.Join(web, "tools", "index.html"))
	if !strings.Contains(string(idx), `<a class="button" href="shed.html">The Shed</a>`) {
		t.Fatalf("the button should be in the web page:\n%s", idx)
	}
	L := layoutMarkup(m.webPage().HTML, 60)
	found := false
	for _, ln := range L.lines {
		for _, r := range ln.runs {
			if r.st == wsButton && strings.Contains(r.text, "The\u00a0Shed") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("the button should be drawn as a button in Web mode")
	}
	// CSS: Emmet's abbreviations there too
	press(m, "s")
	press(m, "ctrl+end")
	press(m, "end")
	press(m, "enter")
	typeStr(m, ".x{")
	press(m, "enter")
	typeStr(m, "m10")
	press(m, "tab")
	if got := m.buf.Text(); !strings.Contains(got, "margin: 10px;") {
		t.Fatalf("m10 + Tab should give margin: 10px;\n%s", got[max(0, len(got)-200):])
	}
	press(m, "esc")
}

// The address line edits like a text field.
func TestWebAddressLine(t *testing.T) {
	t.Setenv("SY_WEB_DIR", t.TempDir())
	m := newTest(t, "")
	m.setMode(webMode)
	press(m, "ctrl+l")
	typeStr(m, "exaple.com")
	for i := 0; i < 7; i++ {
		press(m, "left")
	}
	typeStr(m, "m")
	if got := string(m.web.input.text); got != "example.com" {
		t.Fatalf("got %q", got)
	}
	press(m, "esc")
}

// Alt+L links a button, a picture or a link to a page; chosen, it goes
// there; ← → switch pages; T renames a page and links follow.
func TestWebLinkMode(t *testing.T) {
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.setMode(webMode)
	m.webNewSite("Linky")
	d := m.web.doc
	home := m.webPage()
	home.HTML = "<p>Hello.</p>\n<button>Go on</button>\n<img src=\"x.png\" alt=\"A fox\">"
	d.site.Pages = append(d.site.Pages, &sitePage{Name: "shed", Title: "The Shed", HTML: "<p>In the shed.</p>"})
	m.webSave("")
	press(m, "right")
	if d.page != "shed" {
		t.Fatalf("→ should show the next page, on %q", d.page)
	}
	press(m, "left")
	if d.page != home.Name {
		t.Fatalf("← should show the page before, on %q", d.page)
	}
	press(m, "tab") // the button, not linked yet
	L := m.webLayout()
	if d.link != 0 || L.links[0].text != "Go on" || L.links[0].href != "" {
		t.Fatalf("Tab should choose the button: link %d %+v", d.link, L.links)
	}
	press(m, "enter")
	if d.page != home.Name {
		t.Fatalf("a button with no page goes nowhere")
	}
	press(m, "alt+l")
	if m.picker == nil {
		t.Fatalf("Alt+L should open link mode")
	}
	press(m, "down")
	press(m, "enter") // The Shed
	if !strings.Contains(home.HTML, `<button data-page="shed">Go on</button>`) || !strings.Contains(home.HTML, "<p>Hello.</p>\n") {
		t.Fatalf("the button should go to the shed, the rest as it was:\n%s", home.HTML)
	}
	press(m, "tab") // the picture
	press(m, "alt+l")
	press(m, "down")
	press(m, "enter")
	if !strings.Contains(home.HTML, `data-page="shed"`) || strings.Count(home.HTML, `data-page="shed"`) != 2 {
		t.Fatalf("the picture should go to the shed too:\n%s", home.HTML)
	}
	press(m, "shift+tab") // back on the button
	press(m, "enter")
	if d.page != "shed" {
		t.Fatalf("the linked button should open the shed, on %q", d.page)
	}
	idx, _ := os.ReadFile(filepath.Join(web, "linky", "index.html"))
	if !strings.Contains(string(idx), `onclick="location.href=&#39;shed.html&#39;"`) {
		t.Fatalf("on the web the button should open shed.html:\n%s", idx)
	}
	// rename: links follow
	press(m, "t")
	press(m, "ctrl+u")
	typeStr(m, "Tool Shed")
	press(m, "enter")
	if d.page != "tool-shed" || !strings.Contains(home.HTML, `data-page="tool-shed"`) || strings.Contains(home.HTML, `"shed"`) {
		t.Fatalf("renaming should follow in links: page %q\n%s", d.page, home.HTML)
	}
	// take a link off
	press(m, "left")
	press(m, "tab")
	press(m, "alt+l")
	press(m, "down") // from "goes here now" (the shed) to "No page"
	press(m, "enter")
	if strings.Count(home.HTML, "data-page") != 1 {
		t.Fatalf("No page should take the button's link off:\n%s", home.HTML)
	}
}

func TestSetPageLinkKeepsMarkup(t *testing.T) {
	in := "<nav>\n  <a href=\"x\">X</a>   <a>Y</a>\n</nav>\n<input type=\"submit\" value=\"Send\">"
	out, ok := setPageLink(in, 1, "about")
	if !ok || out != "<nav>\n  <a href=\"x\">X</a>   <a href=\"about\">Y</a>\n</nav>\n<input type=\"submit\" value=\"Send\">" {
		t.Fatalf("got %q", out)
	}
	out, _ = setPageLink(in, 2, "about")
	if !strings.Contains(out, `<input type="submit" value="Send" data-page="about"/>`) && !strings.Contains(out, `<input type="submit" value="Send" data-page="about">`) {
		t.Fatalf("got %q", out)
	}
}

// Alt+Shift+W in Text mode makes any file a one-page website, read for
// what its words are.
func TestTextToWebsite(t *testing.T) {
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	p := filepath.Join(dir, "garden-notes.txt")
	os.WriteFile(p, []byte("Garden Notes\n\nA year in the garden.\n\nTHE BEDS\n\nThe south bed gets the most sun. Tomatoes went in on the 3rd of May and the\nfirst fruit came at the end of July, which was later than the year before.\n\nWhat to plant:\n- Tomatoes\n- Beans\n\nCrop      Rows   Kilos\nTomatoes  2      14\nBeans     1      6\n\nShed: by the gate\nWater: the blue butt\n\n> Quiet words.\n\n    +----+\n    |shed|\n    +----+\n\nRoses are red,\nviolets are blue.\n\n---\n\nSee https://example.org and **this**.\n"), 0o644)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m, _ := NewModel(p, 0)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m, "alt+shift+w")
	site, err := loadSite(filepath.Join(web, "garden-notes.website"))
	if err != nil {
		t.Fatalf("no website made: %v (%s)", err, m.msg)
	}
	h := site.Pages[0].HTML
	for _, want := range []string{"<h1>Garden Notes</h1>", "<p>A year in the garden.</p>\n</header>", "<h2>THE BEDS</h2>", "the end of July", "<h3>What to plant</h3>", "<li>Tomatoes</li>",
		"<th>Crop</th>", "<td>14</td>", "<strong>Shed</strong>", "<blockquote>Quiet words.</blockquote>", "<pre>+----+", "Roses are red,<br>violets are blue.", "<hr>",
		`<a href="https://example.org">`, "<strong>this</strong>"} {
		if !strings.Contains(h, want) {
			t.Fatalf("missing %q in:\n%s", want, h)
		}
	}
	if len(site.Pages) != 1 {
		t.Fatalf("one page, got %d", len(site.Pages))
	}
	if _, err := os.Stat(filepath.Join(web, "garden-notes", "index.html")); err != nil {
		t.Fatalf("the web page should be written: %v", err)
	}
	press(m, "alt+shift+w") // again: the same website, made again
	if !strings.HasPrefix(m.msg, "Updated") {
		t.Fatalf("a second time should update it: %s", m.msg)
	}
	// a program's code: a page of its code
	g := filepath.Join(dir, "main.go")
	os.WriteFile(g, []byte("package main\n\nfunc main() {}\n"), 0o644)
	m2, _ := NewModel(g, 0)
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m2, "alt+shift+w")
	cs, err := loadSite(filepath.Join(web, "main-go.website"))
	if err != nil {
		matches, _ := filepath.Glob(filepath.Join(web, "*.website"))
		t.Fatalf("no code website: %v %v (%s)", err, matches, m2.msg)
	}
	if !strings.Contains(cs.Pages[0].HTML, "<pre>package main") {
		t.Fatalf("code should be kept as it is:\n%s", cs.Pages[0].HTML)
	}
}

// Alt+O opens the page showing now in the web browser, its web pages written first.
func TestWebAltOBrowser(t *testing.T) {
	web := t.TempDir()
	t.Setenv("SY_WEB_DIR", web)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var opened []string
	old := webBrowserOpen
	webBrowserOpen = func(target string) error { opened = append(opened, target); return nil }
	defer func() { webBrowserOpen = old }()
	m := newTest(t, "")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.setMode(webMode)
	m.webNewSite("Shown")
	d := m.web.doc
	d.site.Pages = append(d.site.Pages, &sitePage{Name: "more", Title: "More", HTML: "<p>more</p>"})
	press(m, "right")
	press(m, "alt+o")
	want := filepath.Join(web, "shown", "more.html")
	if len(opened) != 1 || opened[0] != want || !fileExists(want) {
		t.Fatalf("Alt+O should open %s (written), opened %v (%s)", want, opened, m.msg)
	}
	press(m, "esc") // the list: the chosen website's home page
	press(m, "alt+o")
	if len(opened) != 2 || opened[1] != filepath.Join(web, "shown", "index.html") {
		t.Fatalf("Alt+O in the list should open the home page, opened %v (%s)", opened, m.msg)
	}
}
