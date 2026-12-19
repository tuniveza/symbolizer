package main

// ---- .website files: a whole website as one text file ------------------------------------
//
// A .website file holds every page of a website, its HTML markup and its CSS,
// in plain text that reads top to bottom (the owner asked, 19 Dec 2026). Web
// mode (web_mode.go) shows it as a textual web browser and edits all of it;
// Stamper makes one from a stamped file (site_out.go); a folder of HTML pages
// becomes one too (site_html.go).
//
//	✦ website  My site          the site's name
//	✦ home  index               the page it opens on
//	✦ root  /path/to/folder     (made from a folder: where its pictures are)
//	✦ style                     the CSS every page shares
//	body { … }
//	✦ page  index  Home         a page: its name (links use it) and its title
//	✦ style                     (this page's own CSS, if it has any)
//	.hero { … }
//	✦ markup                    the page's HTML: what goes in its <body>
//	<h1>Welcome</h1>
//
// A line of CSS or HTML that itself starts with "✦ " is written with a "\"
// in front, so it is never read as one of these lines.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type site struct {
	Title string
	Home  string // the page it opens on ("" = the first)
	Root  string // the folder it was made from: pictures are copied from there
	CSS   string // every page's style
	Pages []*sitePage
}

type sitePage struct {
	Name  string // links use it: "index", "about", "blog/first"
	Title string
	CSS   string // its own style
	HTML  string // its markup: what goes in <body>
}

const siteMark = "✦ "

func sitePath(p string) bool { return strings.EqualFold(filepath.Ext(p), ".website") }

// parseSite reads a .website file. It never fails: a file with no pages
// gets one, with all its words as the markup.
func parseSite(text string) *site {
	s := &site{}
	var cur *sitePage
	var sec *string // the section lines go into now
	var buf []string
	flush := func() {
		if sec != nil {
			*sec = trimBlankLines(strings.Join(buf, "\n"))
		}
		buf, sec = nil, nil
	}
	loose := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if word, rest, ok := siteLine(l); ok {
			switch word {
			case "website":
				flush()
				s.Title = rest
				continue
			case "home":
				flush()
				s.Home = rest
				continue
			case "root":
				flush()
				s.Root = rest
				continue
			case "page":
				flush()
				name, title, _ := strings.Cut(rest, " ")
				cur = &sitePage{Name: siteName(name), Title: strings.TrimSpace(title)}
				if cur.Title == "" {
					cur.Title = cur.Name
				}
				s.Pages = append(s.Pages, cur)
				continue
			case "style":
				flush()
				if cur == nil {
					sec = &s.CSS
				} else {
					sec = &cur.CSS
				}
				continue
			case "markup":
				flush()
				if cur == nil {
					cur = &sitePage{Name: "index", Title: s.Title}
					s.Pages = append(s.Pages, cur)
				}
				sec = &cur.HTML
				continue
			}
		}
		if strings.HasPrefix(l, `\`+siteMark) {
			l = l[1:]
		}
		if sec == nil {
			loose = append(loose, l)
			continue
		}
		buf = append(buf, l)
	}
	flush()
	if len(s.Pages) == 0 {
		s.Pages = []*sitePage{{Name: "index", Title: s.Title, HTML: trimBlankLines(strings.Join(loose, "\n"))}}
	}
	if s.Title == "" {
		s.Title = s.Pages[0].Title
	}
	if s.Home == "" || s.page(s.Home) == nil {
		s.Home = s.Pages[0].Name
	}
	s.uniqueNames()
	return s
}

// siteLine: is l one of the ✦ lines, which, and what follows it.
func siteLine(l string) (word, rest string, ok bool) {
	if !strings.HasPrefix(l, siteMark) {
		return "", "", false
	}
	t := strings.TrimSpace(l[len(siteMark):])
	word, rest, _ = strings.Cut(t, " ")
	switch word {
	case "website", "home", "root", "page", "style", "markup":
		return word, strings.TrimSpace(rest), true
	}
	return "", "", false
}

func trimBlankLines(s string) string {
	ls := strings.Split(s, "\n")
	for len(ls) > 0 && strings.TrimSpace(ls[0]) == "" {
		ls = ls[1:]
	}
	for len(ls) > 0 && strings.TrimSpace(ls[len(ls)-1]) == "" {
		ls = ls[:len(ls)-1]
	}
	for i := range ls {
		ls[i] = strings.TrimRight(ls[i], " \t")
	}
	return strings.Join(ls, "\n")
}

// text is the .website file's words.
func (s *site) text() string {
	var b strings.Builder
	esc := func(body string) {
		for _, l := range strings.Split(body, "\n") {
			if strings.HasPrefix(l, siteMark) || strings.HasPrefix(l, `\`+siteMark) {
				l = `\` + l
			}
			b.WriteString(l + "\n")
		}
	}
	fmt.Fprintf(&b, "%swebsite  %s\n", siteMark, s.Title)
	fmt.Fprintf(&b, "%shome  %s\n", siteMark, s.Home)
	if s.Root != "" {
		fmt.Fprintf(&b, "%sroot  %s\n", siteMark, s.Root)
	}
	b.WriteString(siteMark + "style\n")
	if s.CSS != "" {
		esc(s.CSS)
	}
	for _, p := range s.Pages {
		fmt.Fprintf(&b, "\n%spage  %s  %s\n", siteMark, p.Name, p.Title)
		if p.CSS != "" {
			b.WriteString(siteMark + "style\n")
			esc(p.CSS)
		}
		b.WriteString(siteMark + "markup\n")
		if p.HTML != "" {
			esc(p.HTML)
		}
	}
	return b.String()
}

func loadSite(path string) (*site, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseSite(string(b)), nil
}

func saveSite(path string, s *site) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(s.text()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// page finds a page by its name, or by a link to it ("about.html", "./about", "/blog/").
func (s *site) page(name string) *sitePage {
	if name == "" {
		name = s.Home
	}
	want := siteName(name)
	for _, p := range s.Pages {
		if p.Name == want {
			return p
		}
	}
	for _, p := range s.Pages { // "blog" for "blog/index"
		if p.Name == want+"/index" {
			return p
		}
	}
	return nil
}

func (s *site) pageAt(name string) int {
	for i, p := range s.Pages {
		if p.Name == name {
			return i
		}
	}
	return -1
}

var siteNameBad = regexp.MustCompile(`[^a-z0-9/_.-]+`)

// siteName makes a link or a title into a page name: "About us.html" → "about-us".
func siteName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "./")
	s = strings.Trim(s, "/")
	for _, ext := range []string{".html", ".htm", ".xhtml", ".php"} {
		s = strings.TrimSuffix(s, ext)
	}
	s = siteNameBad.ReplaceAllString(strings.ReplaceAll(s, " ", "-"), "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "index"
	}
	return s
}

// uniqueNames: no two pages share a name (a second "about" is "about-2").
func (s *site) uniqueNames() {
	seen := map[string]bool{}
	for _, p := range s.Pages {
		base, n := p.Name, 2
		for seen[p.Name] {
			p.Name = fmt.Sprintf("%s-%d", base, n)
			n++
		}
		seen[p.Name] = true
	}
}

// newPageName is a free page name made from a title.
func (s *site) newPageName(title string) string {
	base := siteName(title)
	name, n := base, 2
	for s.pageAt(name) >= 0 {
		name = fmt.Sprintf("%s-%d", base, n)
		n++
	}
	return name
}

// siteLink: is href a link to one of the site's own pages, and which (and the #part).
func (s *site) siteLink(href string) (*sitePage, string, bool) {
	h := strings.TrimSpace(href)
	if h == "" {
		return nil, "", false
	}
	if strings.Contains(h, "://") || strings.HasPrefix(h, "mailto:") || strings.HasPrefix(h, "javascript:") || strings.HasPrefix(h, "//") || strings.HasPrefix(h, "tel:") {
		return nil, "", false
	}
	frag := ""
	if i := strings.Index(h, "#"); i >= 0 {
		h, frag = h[:i], h[i+1:]
	}
	if h == "" {
		return nil, frag, true // #part of this page
	}
	if p := s.page(h); p != nil {
		return p, frag, true
	}
	return nil, "", false
}

// ---- where websites live ------------------------------------------------------------------

// webDir is the web folder: Stamper puts its websites there and Web mode
// lists them. SY_WEB_DIR chooses another.
func webDir() string {
	if d := os.Getenv("SY_WEB_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "web")
}

// siteExportMark is the file in a folder of web pages sy made, so it never
// writes over a folder of someone's own pages.
const siteExportMark = ".sy-website"

// siteExportDir is the folder a .website file's web pages go in: beside it,
// with its name ("~/web/garden.website" → "~/web/garden/"). A folder of that
// name sy did not make is left alone: "garden-web" then.
func siteExportDir(path string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for n := 0; ; n++ {
		d := base
		switch {
		case n == 1:
			d = base + "-web"
		case n > 1:
			d = fmt.Sprintf("%s-web-%d", base, n)
		}
		st, err := os.Stat(d)
		if err != nil {
			return d // free
		}
		if !st.IsDir() {
			continue
		}
		if fileExists(filepath.Join(d, siteExportMark)) {
			return d
		}
		if ents, _ := os.ReadDir(d); len(ents) == 0 {
			return d
		}
	}
}

// freeSitePath is dir/name.website, or name-2.website … when that is taken.
func freeSitePath(dir, name string) string {
	p := filepath.Join(dir, name+".website")
	for n := 2; fileExists(p); n++ {
		p = filepath.Join(dir, fmt.Sprintf("%s-%d.website", name, n))
	}
	return p
}
