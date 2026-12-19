package main

// ---- Ctrl + T in Web mode's editor: common parts of a web page -----------------------------------
//
// The owner asked, 19 Dec 2026: "common webpage interactive elements … like
// buttons with page links, headers, tables". Ctrl + T in the markup editor
// lists them; Enter puts the chosen one in at the cursor, indented like
// the line it goes on, and the cursor goes to its first words to change.
// A button or link to a page asks which page (every page of the site).
// In the CSS editor Ctrl + T lists common rules instead.

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type webPart struct {
	name, what string
	text       string // its markup; ¦ is where the cursor goes
	page       bool   // asks for a page: {href} and {title} are filled in
}

var webMarkupParts = []webPart{
	{"Button to a page", "a button that opens another page of this site", `<a class="button" href="{href}">¦{title}</a>`, true},
	{"Button to an address", "a button that opens a page on the internet", `<a class="button" href="https://¦">Open</a>`, false},
	{"Link to a page", "words that open another page of this site", `<a href="{href}">¦{title}</a>`, true},
	{"Header", "the page's title, with a line under it", "<header>\n  <h1>¦Title</h1>\n  <p>A line under the title.</p>\n</header>", false},
	{"Navigation", "a bar of links to every page", "{nav}", false},
	{"Heading", "a heading inside the page", "<h2>¦Heading</h2>", false},
	{"Paragraph", "a paragraph of words", "<p>¦Words.</p>", false},
	{"Table", "a table: a header row and two rows", "<table>\n  <tr><th>¦Name</th><th>What</th><th>More</th></tr>\n  <tr><td>One</td><td>…</td><td>…</td></tr>\n  <tr><td>Two</td><td>…</td><td>…</td></tr>\n</table>", false},
	{"List", "a list with dots", "<ul>\n  <li>¦One</li>\n  <li>Two</li>\n  <li>Three</li>\n</ul>", false},
	{"Numbered list", "a list with numbers", "<ol>\n  <li>¦First</li>\n  <li>Second</li>\n  <li>Third</li>\n</ol>", false},
	{"Card", "a box with a heading, words and a button", "<article class=\"card\">\n  <h3>¦Title</h3>\n  <p>Words about it.</p>\n  <a class=\"button\" href=\"{home}\">Go</a>\n</article>", false},
	{"Picture", "a picture with a caption", "<figure>\n  <img src=\"¦picture.png\" alt=\"what it shows\">\n  <figcaption>A caption.</figcaption>\n</figure>", false},
	{"Video", "a YouTube video (Web mode plays it in its video window)", `<iframe src="https://www.youtube-nocookie.com/embed/¦VIDEO_ID" title="A video" allowfullscreen></iframe>`, false},
	{"Quote", "words someone said", "<blockquote>¦Words someone said.</blockquote>", false},
	{"Code", "a block of code, kept as it is", "<pre><code>¦code here</code></pre>", false},
	{"Divider", "a line between parts: ─── ✦ ───", "<hr>", false},
	{"Section", "a part of the page with its own heading", "<section>\n  <h2>¦Heading</h2>\n  <p>Words.</p>\n</section>", false},
	{"Fold-out", "words that open when their line is clicked", "<details>\n  <summary>¦Click to open</summary>\n  <p>The words inside.</p>\n</details>", false},
	{"Form", "a box to type in and a button", "<form>\n  <input type=\"text\" placeholder=\"¦Your name\">\n  <button>Send</button>\n</form>", false},
	{"Footer", "the words at the bottom of the page", "<footer>¦Made with Symbolizer</footer>", false},
}

var webCSSParts = []webPart{
	{"Button style", "how .button links look", ".button {\n  display: inline-block;\n  margin: 0.4rem;\n  padding: 0.45rem 1.4rem;\n  color: var(--glow, #fff0d6);\n  background: var(--deep, #24120b);\n  border: 1px solid var(--ember, #ff6600);\n  border-radius: 999px;\n}\n.button:hover { background: var(--ember, #ff6600); color: var(--bg, #161616); }¦", false},
	{"Card style", "how .card boxes look", ".card {\n  max-width: 30rem;\n  margin: 1rem auto;\n  padding: 1rem 1.6rem;\n  background: var(--deep, #24120b);\n  border: 1px solid var(--line, #2e150c);\n  border-radius: 14px;\n}¦", false},
	{"Centred column", "everything in a centred column", "body {\n  display: flex;\n  flex-direction: column;\n  align-items: center;\n  text-align: center;\n}¦", false},
	{"Navigation style", "how the nav bar looks", "nav {\n  display: flex;\n  flex-wrap: wrap;\n  justify-content: center;\n  gap: 0.4rem 1.4rem;\n}¦", false},
	{"Small screens", "rules for phones", "@media (max-width: 600px) {\n  body { font-size: 15px; }\n  ¦\n}", false},
	{"A rule", "a selector and its braces", "¦selector {\n  \n}", false},
}

// webPartsMenu is Ctrl + T in the editor.
func (m *Model) webPartsMenu() {
	e := m.web.edit
	parts, title := webMarkupParts, "Put in a part of the page"
	if e.lang == "css" {
		parts, title = webCSSParts, "Put in a CSS rule"
	}
	p := &picker{title: title, note: "It goes in at the cursor. Emmet works too: type an abbreviation and press Tab.", keys: "Up / Down chooses.  Enter puts it in.  Esc: nothing."}
	for _, pt := range parts {
		pt := pt
		p.items = append(p.items, pickItem{
			label: stHelpKey.Render("✦ ") + stHelpText.Render(pt.name) + stHelpNew.Render("  ·  "+pt.what),
			open: func(m *Model) tea.Cmd {
				if pt.page {
					m.webPagePicker(pt)
					return nil
				}
				m.webPutPart(pt, nil)
				return nil
			},
		})
	}
	m.picker = p
}

// webPagePicker asks which page a button or link goes to.
func (m *Model) webPagePicker(pt webPart) {
	d := m.web.doc
	p := &picker{title: pt.name + ": which page?", note: "Following it in Web mode switches to that page; on the web it opens it.", keys: "Up / Down chooses.  Enter puts it in.  Esc: nothing."}
	for _, pg := range d.site.Pages {
		pg := pg
		p.items = append(p.items, pickItem{
			label: stHelpText.Render(pg.Title) + stHelpNew.Render("  ·  "+pg.Name),
			open:  func(m *Model) tea.Cmd { m.webPutPart(pt, pg); return nil },
		})
	}
	m.picker = p
}

// webPutPart puts part pt in at the cursor (pg: the page it goes to).
func (m *Model) webPutPart(pt webPart, pg *sitePage) {
	if m.web == nil || m.web.edit == nil {
		return
	}
	d := m.web.doc
	text := pt.text
	if pg != nil {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "{href}", pg.Name), "{title}", htmlEscape(pg.Title))
	}
	if strings.Contains(text, "{nav}") {
		var nav []string
		for i, q := range d.site.Pages {
			a := `<a href="` + q.Name + `">` + htmlEscape(q.Title) + `</a>`
			if i == 0 {
				a = `<a href="` + q.Name + `">¦` + htmlEscape(q.Title) + `</a>`
			}
			nav = append(nav, "  "+a)
		}
		text = "<nav>\n" + strings.Join(nav, "\n") + "\n</nav>"
	}
	text = strings.ReplaceAll(text, "{home}", d.site.Home)
	b := m.buf
	b.BreakUndo()
	line := b.Lines[b.Cursor.Row]
	ind := string(line[:leadSpace(line)])
	block := strings.Contains(text, "\n") || strings.HasPrefix(text, "<") && !strings.HasPrefix(text, "<a ")
	if block && strings.TrimSpace(string(line)) != "" { // a block goes on a line of its own, under this one
		b.Cursor = Pos{b.Cursor.Row, len(line)}
		text = "\n" + text
	} else if block {
		b.Cursor = Pos{b.Cursor.Row, len(line)}
		ind = string(line)
	}
	text = strings.ReplaceAll(text, "\n", "\n"+ind)
	at := strings.Index(text, "¦")
	text = strings.Replace(text, "¦", "", 1)
	start := b.Cursor
	b.ClearSelect()
	b.Insert(text, "")
	if at >= 0 { // the cursor to its first words
		before := text[:at]
		row := start.Row + strings.Count(before, "\n")
		col := len([]rune(before[strings.LastIndex(before, "\n")+1:]))
		if !strings.Contains(before, "\n") {
			col += start.Col
		}
		b.Cursor = b.Clamp(Pos{row, col})
	}
	b.WantCol = -1
	m.say("Put in: " + strings.ToLower(pt.name) + ". Ctrl+Z takes it back.")
}

func leadSpace(l []rune) int {
	n := 0
	for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
		n++
	}
	return n
}
