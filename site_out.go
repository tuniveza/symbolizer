package main

// ---- .website files out as web pages, and Stamper's "make a web page" -------------------------
//
// exportSite writes a site as a folder of real web pages: one .html file a
// page and style.css, beside the .website file in the web folder
// (~/web/garden.website → ~/web/garden/). Web mode writes it again after
// every change, so the pages always match the .website file.
//
// Stamper's Alt+Shift+W (W in its Ctrl+T menu) makes the stamped pages into a
// site: each stamped page a web page, in the Emberistal style below, where
// everything is centred: the column, every line of words, headings, lists,
// tables, pictures and code blocks, and a short page sits in the middle of
// the window top to bottom too (the owner asked, 19 Dec 2026).

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	tea "charm.land/bubbletea/v2"
)

// emberistalCSS is the style of a site Stamper makes: embers on charcoal,
// a monospace face, and everything centred.
const emberistalCSS = `/* Emberistal: embers on charcoal. Everything is centred. Made with Symbolizer. */
:root {
  --bg: #161616;
  --deep: #24120b;
  --bar: #1b1614;
  --line: #2e150c;
  --text: #ffa66b;
  --flame: #ff4518;
  --ember: #ff6600;
  --gold: #ffb400;
  --glow: #fff0d6;
  --dim: #8e3c1a;
  --code: #ff8a1a;
  --soft: #ffb870;
  --sel: #5a2214;
  --font: "Agave Nerd Font", "Agave", "JetBrains Mono", "Iosevka", "Fira Code", ui-monospace, monospace;
}

* { box-sizing: border-box; }

html { background: var(--bg); }

body {
  margin: 0;
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  background: radial-gradient(ellipse at 50% 0%, var(--deep) 0%, var(--bg) 62%) fixed;
  color: var(--text);
  font-family: var(--font);
  font-size: 17px;
  line-height: 1.8;
  letter-spacing: 0.01em;
  -webkit-font-smoothing: antialiased;
}

::selection { background: var(--sel); color: var(--glow); }

.site {
  width: min(46rem, 100% - 3rem);
  margin: 0 auto;
  padding: 3.5rem 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.4rem;
}

nav.pages {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.3rem 1.6rem;
  font-size: 0.82rem;
  letter-spacing: 0.22em;
  text-transform: lowercase;
}
nav.pages a { color: var(--dim); border: 0; }
nav.pages a:hover, nav.pages a[aria-current="page"] { color: var(--gold); }
nav.pages a[aria-current="page"]::before { content: "◆ "; }

main, header, section, article {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
}

h1, h2, h3, h4, h5, h6 { font-weight: 700; margin: 0.6rem auto; text-align: center; }

h1 {
  font-size: clamp(1.7rem, 5vw, 2.7rem);
  letter-spacing: 0.32em;
  text-transform: uppercase;
  background: linear-gradient(90deg, #ff3704, var(--ember), var(--gold));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
  filter: drop-shadow(0 0 18px rgba(255, 102, 0, 0.28));
}
h1::after {
  content: "───── ✦ ─────";
  display: block;
  font-size: 0.85rem;
  letter-spacing: 0.08em;
  -webkit-text-fill-color: var(--dim);
  margin-top: 0.5rem;
}

h2 { color: var(--gold); font-size: 1.3rem; letter-spacing: 0.12em; }
h2::before { content: "◆  "; color: var(--dim); }
h2::after { content: "  ◆"; color: var(--dim); }

h3, h4, h5, h6 { color: var(--ember); font-size: 1.05rem; letter-spacing: 0.08em; }

p { max-width: 38rem; margin: 0.5rem auto; }

a { color: var(--gold); text-decoration: none; border-bottom: 1px dotted rgba(255, 180, 0, 0.55); transition: color 0.2s, border-color 0.2s; }
a:hover { color: var(--glow); border-bottom-color: var(--glow); }

strong, b { color: #ff9a3c; }
em, i { color: var(--soft); }

ul, ol { list-style-position: inside; padding: 0; margin: 0.6rem auto; }
li { margin: 0.15rem 0; }
li::marker { color: var(--ember); }

blockquote { margin: 1rem auto; max-width: 34rem; font-style: italic; color: var(--soft); }
blockquote::before { content: "❝ "; color: var(--dim); }
blockquote::after { content: " ❞"; color: var(--dim); }

code { color: var(--code); background: var(--deep); padding: 0.1em 0.4em; border-radius: 4px; }

pre {
  display: inline-block;
  max-width: 100%;
  overflow: auto;
  margin: 1rem auto;
  padding: 1rem 1.5rem;
  text-align: left;
  color: var(--code);
  background: var(--deep);
  border: 1px solid var(--line);
  border-radius: 10px;
  line-height: 1.4;
}
pre code { background: none; padding: 0; }

hr { border: 0; width: 100%; margin: 1.6rem auto; text-align: center; overflow: visible; }
hr::after { content: "─────── ✦ ───────"; color: var(--dim); }

table {
  margin: 1.2rem auto;
  border-collapse: separate;
  border-spacing: 0;
  border: 1px solid var(--line);
  border-radius: 10px;
  overflow: hidden;
}
th, td { padding: 0.5rem 1.2rem; text-align: center; vertical-align: middle; border-bottom: 1px solid var(--line); }
th { color: var(--gold); background: var(--bar); letter-spacing: 0.08em; }
tr:last-child td { border-bottom: 0; }

img, video, iframe, figure {
  display: block;
  margin: 1.2rem auto;
  max-width: 100%;
  border-radius: 10px;
}
img, video, iframe { border: 1px solid var(--line); }
iframe { width: min(100%, 40rem); aspect-ratio: 16 / 9; height: auto; }
figcaption { color: var(--dim); font-size: 0.85rem; }

section.diagram pre { color: var(--soft); }

.button, button {
  display: inline-block;
  margin: 0.4rem;
  padding: 0.45rem 1.5rem;
  font: inherit;
  letter-spacing: 0.08em;
  color: var(--glow);
  background: var(--deep);
  border: 1px solid var(--ember);
  border-radius: 999px;
  cursor: pointer;
  transition: background 0.2s, color 0.2s, box-shadow 0.2s;
}
.button:hover, button:hover { color: var(--bg); background: var(--ember); border-color: var(--ember); box-shadow: 0 0 18px rgba(255, 102, 0, 0.35); }

main nav, section nav { display: flex; flex-wrap: wrap; justify-content: center; gap: 0.4rem 1.4rem; margin: 0.8rem auto; }

.card {
  max-width: 30rem;
  margin: 1rem auto;
  padding: 1rem 1.6rem;
  background: var(--deep);
  border: 1px solid var(--line);
  border-radius: 14px;
}

details { margin: 0.8rem auto; max-width: 34rem; }
summary { color: var(--gold); cursor: pointer; list-style: none; }
summary::before { content: "▸ "; color: var(--ember); }
details[open] summary::before { content: "▾ "; }

form { display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: 0.5rem; margin: 1rem auto; }
input, textarea, select {
  font: inherit;
  text-align: center;
  color: var(--glow);
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 0.4rem 0.9rem;
}
input:focus, textarea:focus { outline: none; border-color: var(--ember); }

[data-page] { cursor: pointer; }

footer {
  width: 100%;
  margin-top: 1.6rem;
  color: var(--dim);
  font-size: 0.85rem;
  letter-spacing: 0.12em;
  text-align: center;
}
footer::before { content: "✦"; display: block; margin-bottom: 0.4rem; color: var(--line); }
`

// siteFiles: the file each page is written to.
func siteFiles(s *site) map[string]string {
	out := map[string]string{}
	taken := map[string]bool{}
	for _, p := range s.Pages {
		f := p.Name + ".html"
		if p.Name == s.Home {
			f = "index.html"
		}
		for taken[f] {
			f = strings.TrimSuffix(f, ".html") + "-2.html"
		}
		taken[f] = true
		out[p.Name] = f
	}
	return out
}

func relTo(fromFile, to string) string {
	r, err := filepath.Rel(path.Dir(fromFile), to)
	if err != nil {
		return to
	}
	return filepath.ToSlash(r)
}

// exportSite writes the site's web pages into dir. It says how many pages.
func exportSite(s *site, dir string) (int, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	files := siteFiles(s)
	var made []string
	write := func(rel string, data []byte) error {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		made = append(made, rel)
		return os.WriteFile(full, data, 0o644)
	}
	copyIn := func(src, rel string) bool {
		in, err := os.Open(src)
		if err != nil {
			return false
		}
		defer in.Close()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if os.MkdirAll(filepath.Dir(full), 0o755) != nil {
			return false
		}
		out, err := os.Create(full)
		if err != nil {
			return false
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		made = append(made, rel)
		return err == nil
	}
	if err := write("style.css", []byte(s.CSS+"\n")); err != nil {
		return 0, err
	}
	for _, p := range s.Pages {
		me := files[p.Name]
		nodes := parseMarkup(p.HTML)
		for _, n := range nodes {
			walkHTML(n, func(c *xhtml.Node) bool {
				if c.Type != xhtml.ElementNode {
					return true
				}
				for _, a := range c.Attr {
					if a.Key == "data-page" && c.DataAtom != atom.A && c.DataAtom != atom.Area {
						if tp, frag, ok := s.siteLink(a.Val); ok && tp != nil { // an element linked to a page (site_links.go): a click opens it
							v := relTo(me, files[tp.Name])
							if frag != "" {
								v += "#" + frag
							}
							js := "location.href='" + strings.ReplaceAll(v, "'", "%27") + "'"
							c.Attr = append(c.Attr, xhtml.Attribute{Key: "onclick", Val: js}, xhtml.Attribute{Key: "onkeydown", Val: "if(event.key==='Enter'){" + js + "}"}, xhtml.Attribute{Key: "role", Val: "link"})
							if c.DataAtom != atom.Button && c.DataAtom != atom.Input {
								c.Attr = append(c.Attr, xhtml.Attribute{Key: "tabindex", Val: "0"})
							}
						}
						break
					}
				}
				for i, a := range c.Attr {
					switch a.Key {
					case "href":
						if tp, frag, ok := s.siteLink(a.Val); ok {
							if tp == nil {
								continue
							}
							v := relTo(me, files[tp.Name])
							if frag != "" {
								v += "#" + frag
							}
							c.Attr[i].Val = v
						} else if local := siteLocal(a.Val); local != "" && s.Root != "" {
							if copyIn(filepath.Join(s.Root, filepath.FromSlash(local)), local) {
								c.Attr[i].Val = relTo(me, local)
							}
						}
					case "src", "poster":
						v := a.Val
						switch {
						case filepath.IsAbs(v) && fileExists(v):
							rel := "files/" + filepath.Base(v)
							if copyIn(v, rel) {
								c.Attr[i].Val = relTo(me, rel)
							}
						case siteLocal(v) != "" && s.Root != "":
							local := siteLocal(v)
							if copyIn(filepath.Join(s.Root, filepath.FromSlash(local)), local) {
								c.Attr[i].Val = relTo(me, local)
							}
						}
					}
				}
				return true
			})
		}
		var body bytes.Buffer
		for _, n := range nodes {
			_ = xhtml.Render(&body, n)
		}
		var b strings.Builder
		b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
		b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
		title := p.Title
		if s.Title != "" && s.Title != p.Title {
			title += " · " + s.Title
		}
		b.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
		b.WriteString("<link rel=\"stylesheet\" href=\"" + relTo(me, "style.css") + "\">\n")
		if strings.TrimSpace(p.CSS) != "" {
			b.WriteString("<style>\n" + p.CSS + "\n</style>\n")
		}
		b.WriteString("</head>\n<body>\n<div class=\"site\">\n")
		if len(s.Pages) > 1 {
			b.WriteString("<nav class=\"pages\">")
			for _, q := range s.Pages {
				cur := ""
				if q == p {
					cur = ` aria-current="page"`
				}
				b.WriteString("<a href=\"" + html.EscapeString(relTo(me, files[q.Name])) + "\"" + cur + ">" + html.EscapeString(q.Title) + "</a>")
			}
			b.WriteString("</nav>\n")
		}
		b.WriteString("<main>\n" + body.String() + "\n</main>\n</div>\n</body>\n</html>\n")
		if err := write(me, []byte(b.String())); err != nil {
			return 0, err
		}
	}
	// the pages an earlier export wrote that are gone now
	if old, err := os.ReadFile(filepath.Join(dir, siteExportMark)); err == nil {
		keep := map[string]bool{}
		for _, f := range made {
			keep[f] = true
		}
		for _, f := range strings.Split(string(old), "\n") {
			f = strings.TrimSpace(f)
			if f == "" || keep[f] || strings.Contains(f, "..") || filepath.IsAbs(f) {
				continue
			}
			_ = os.Remove(filepath.Join(dir, filepath.FromSlash(f)))
		}
	}
	_ = os.WriteFile(filepath.Join(dir, siteExportMark), []byte(strings.Join(made, "\n")+"\n"), 0o644)
	return len(s.Pages), nil
}

// siteLocal: is v a file of the site (from its root), and which.
func siteLocal(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.HasPrefix(v, "#") || strings.Contains(v, ":") || strings.HasPrefix(v, "//") || filepath.IsAbs(v) {
		return ""
	}
	if i := strings.IndexAny(v, "?#"); i >= 0 {
		v = v[:i]
	}
	v = path.Clean(v)
	if strings.HasPrefix(v, "..") {
		return ""
	}
	return v
}

// ---- Stamper: the stamped pages as a website -------------------------------------------------

var urlRe = regexp.MustCompile(`https?://[^\s<>"]+[^\s<>".,;:!?)\]]`)

// inlineHTML is a line of words as markup: escaped, its addresses links.
func inlineHTML(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range urlRe.FindAllStringIndex(s, -1) {
		b.WriteString(html.EscapeString(s[last:m[0]]))
		u := s[m[0]:m[1]]
		b.WriteString(`<a href="` + html.EscapeString(u) + `">` + html.EscapeString(u) + `</a>`)
		last = m[1]
	}
	b.WriteString(html.EscapeString(s[last:]))
	return b.String()
}

var olRe = regexp.MustCompile(`^\d+[.)]\s+`)

// wordsMarkup is a text block's words as paragraphs and lists, indented by ind.
func wordsMarkup(words, ind string) []string {
	var out []string
	for _, para := range strings.Split(words, "\n\n") {
		lines := strings.Split(strings.TrimSpace(para), "\n")
		if len(lines) == 0 || lines[0] == "" {
			continue
		}
		ul, ol := true, true
		for _, l := range lines {
			t := strings.TrimSpace(l)
			ul = ul && (strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "• "))
			ol = ol && olRe.MatchString(t)
		}
		switch {
		case ul || ol:
			tag := "ul"
			if ol && !ul {
				tag = "ol"
			}
			out = append(out, ind+"<"+tag+">")
			for _, l := range lines {
				t := strings.TrimSpace(l)
				if tag == "ul" {
					_, t, _ = strings.Cut(t, " ")
				} else {
					t = olRe.ReplaceAllString(t, "")
				}
				out = append(out, ind+"  <li>"+inlineHTML(strings.TrimSpace(t))+"</li>")
			}
			out = append(out, ind+"</"+tag+">")
		default:
			var parts []string
			for _, l := range lines {
				parts = append(parts, inlineHTML(strings.TrimSpace(l)))
			}
			out = append(out, ind+"<p>"+strings.Join(parts, "<br>")+"</p>")
		}
	}
	return out
}

// stampSite makes the stamped pages into a site. dir is the stamped file's folder.
func stampSite(lines [][]rune, pages []stampPage, dir string) *site {
	s := &site{Title: stampCodexTitle(lines, pages), CSS: emberistalCSS, Root: dir}
	for i, pg := range pages {
		var mk []string
		title := ""
		for _, a := range pg.areas {
			from, to := a.own(lines)
			switch a.kind {
			case skTitle:
				w := stampWords(lines, from, to)
				if title == "" {
					title = strings.Join(strings.Fields(w), " ")
				}
				mk = append(mk, "<header>")
				var parts []string
				for _, l := range strings.Split(w, "\n") {
					if strings.TrimSpace(l) != "" {
						parts = append(parts, inlineHTML(strings.TrimSpace(l)))
					}
				}
				mk = append(mk, "  <h1>"+strings.Join(parts, "<br>")+"</h1>", "</header>")
			case skText:
				mk = append(mk, `<section class="text">`)
				mk = append(mk, wordsMarkup(stampWords(lines, from, to), "  ")...)
				mk = append(mk, "</section>")
			case skDiagram:
				var rows []string
				for r := from; r < to; r++ {
					rows = append(rows, html.EscapeString(strings.TrimRight(string(lines[r]), " \t")))
				}
				mk = append(mk, `<section class="diagram">`, "  <pre>"+strings.Join(rows, "\n")+"</pre>", "</section>")
			case skTable:
				var rows []string
				for r := from; r < to; r++ {
					rows = append(rows, string(lines[r]))
				}
				g := parseStampGrid(rows)
				cell := func(c string) string {
					return stampPicRe.ReplaceAllStringFunc(html.EscapeString(c), func(p string) string {
						sm := stampPicRe.FindStringSubmatch(p)
						src := html.UnescapeString(sm[2])
						if !filepath.IsAbs(src) {
							src = filepath.ToSlash(src)
						}
						return `<img src="` + html.EscapeString(src) + `" alt="` + sm[1] + `">`
					})
				}
				mk = append(mk, `<section class="table">`, "  <table>")
				for ri, r := range g.cells {
					tag := "td"
					if ri == 0 && g.head {
						tag = "th"
					}
					var cs []string
					for _, c := range r {
						cs = append(cs, "<"+tag+">"+cell(strings.TrimSpace(c))+"</"+tag+">")
					}
					mk = append(mk, "    <tr>"+strings.Join(cs, "")+"</tr>")
				}
				mk = append(mk, "  </table>", "</section>")
			case skFooter:
				if w := stampWords(lines, from, to); w != "" {
					var parts []string
					for _, l := range strings.Split(w, "\n") {
						parts = append(parts, inlineHTML(strings.TrimSpace(l)))
					}
					mk = append(mk, "<footer>"+strings.Join(parts, "<br>")+"</footer>")
				}
			}
		}
		if title == "" {
			title = fmt.Sprintf("Page %d", i+1)
		}
		name := "index"
		if i > 0 {
			name = s.newPageName(title)
		}
		s.Pages = append(s.Pages, &sitePage{Name: name, Title: title, HTML: strings.Join(mk, "\n")})
	}
	s.Home = s.Pages[0].Name
	return s
}

func stampSiteKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return "stamped-website " + strings.ReplaceAll(path, "=", "%3D")
}

// stampToWebsite: Alt+Shift+W, or W in the menu. The stamped pages become a
// .website file in the web folder and its web pages beside it. Doing it again
// writes the same website again.
func (m *Model) stampToWebsite() tea.Cmd {
	if !m.stampFileOK() {
		m.stampNotHere()
		return nil
	}
	pages, problem, at := stampPages(m.buf.Lines)
	if problem != "" {
		m.buf.Cursor = m.buf.Clamp(Pos{at, 0})
		m.ensureVisible()
		m.sayErr(problem)
		return nil
	}
	m.saveNow()
	dir, _ := filepath.Abs(filepath.Dir(m.buf.Path))
	s := stampSite(m.buf.Lines, pages, dir)
	key := stampSiteKey(m.buf.Path)
	out := loadSettings()[key]
	again := out != "" && fileExists(out)
	if !again {
		out = freeSitePath(webDir(), siteName(s.Title))
	}
	if err := saveSite(out, s); err != nil {
		m.sayErr("Could not write the website: " + err.Error())
		return nil
	}
	saveSetting(key, out)
	ex := siteExportDir(out)
	n, err := exportSite(s, ex)
	if err != nil {
		m.sayErr("Wrote " + shortPath(out) + ", but its web pages could not be written: " + err.Error())
		return nil
	}
	did := "Made"
	if again {
		did = "Updated"
	}
	m.say(fmt.Sprintf("%s %s (%s) and its web pages in %s. Alt+M, then Web, opens it.", did, shortPath(out), plural(n, "page"), shortPath(ex)+"/"))
	return nil
}
