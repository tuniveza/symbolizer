package main

// ---- HTML in and out of .website files ------------------------------------------------------
//
// siteFromFolder makes a whole folder of HTML pages into one site: every
// page's markup, its own <style> and the stylesheets it links, and links
// between the pages made into page names, so following one in Web mode just
// switches page. siteFromWeb does the same for one page from the internet
// (its links stay addresses). prettyMarkup writes markup the way the HTML
// editor shows it: one block element a line, indented.

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const siteMaxPages = 600

func htmlFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

// folderHasHTML: is dir a website folder (an HTML page in it, or one level down)?
func folderHasHTML(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || strings.Count(strings.TrimPrefix(p, dir), string(filepath.Separator)) > 3) {
				return filepath.SkipDir
			}
			return nil
		}
		if htmlFile(p) {
			n++
		}
		if n >= siteMaxPages {
			return io.EOF
		}
		return nil
	})
	return n
}

// siteFromFolder reads every HTML page under dir into one site.
func siteFromFolder(dir string) (*site, error) {
	dir, _ = filepath.Abs(dir)
	var files []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if htmlFile(p) && len(files) < siteMaxPages {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, os.ErrNotExist
	}
	rel := func(p string) string { r, _ := filepath.Rel(dir, p); return filepath.ToSlash(r) }
	// index first, then by name
	sort.SliceStable(files, func(i, j int) bool {
		ri, rj := rel(files[i]), rel(files[j])
		ii, ij := strings.HasPrefix(strings.ToLower(ri), "index."), strings.HasPrefix(strings.ToLower(rj), "index.")
		if ii != ij {
			return ii
		}
		di, dj := strings.Count(ri, "/"), strings.Count(rj, "/")
		if di != dj {
			return di < dj
		}
		return ri < rj
	})
	names := map[string]string{} // a page's file (from dir) → its page name
	for _, f := range files {
		names[rel(f)] = siteName(rel(f))
	}
	s := &site{Title: filepath.Base(dir), Root: dir}
	sheets := map[string]bool{}
	var css []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		doc, err := html.Parse(bytes.NewReader(b))
		if err != nil {
			continue
		}
		pageDir := path.Dir(rel(f))
		local := func(ref string) (string, bool) { // a link inside the site: its file from dir
			u, err := url.Parse(strings.TrimSpace(ref))
			if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
				return "", false
			}
			p := u.Path
			if !strings.HasPrefix(p, "/") {
				p = path.Join(pageDir, p)
			}
			return strings.TrimPrefix(path.Clean("/"+p), "/"), true
		}
		pg := &sitePage{Name: names[rel(f)]}
		var own []string
		walkHTML(doc, func(n *html.Node) bool {
			switch n.DataAtom {
			case atom.Title:
				if pg.Title == "" {
					pg.Title = squash(textOf(n))
				}
			case atom.Style:
				own = append(own, trimBlankLines(textOf(n)))
				return false
			case atom.Link:
				if strings.EqualFold(attr(n, "rel"), "stylesheet") {
					if p, ok := local(attr(n, "href")); ok && !sheets[p] {
						sheets[p] = true
						if c, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
							css = append(css, "/* "+p+" */\n"+trimBlankLines(string(c)))
						}
					}
				}
			}
			return true
		})
		body := findAtom(doc, atom.Body)
		if body == nil {
			body = doc
		}
		cleanBody(body)
		walkHTML(body, func(n *html.Node) bool {
			if n.Type != html.ElementNode {
				return true
			}
			for i, a := range n.Attr {
				switch a.Key {
				case "href":
					u, err := url.Parse(a.Val)
					if err != nil || u.Scheme != "" || u.Host != "" {
						continue
					}
					if u.Path == "" {
						continue // #part
					}
					if p, ok := local(a.Val); ok {
						if name, ok := names[p]; ok {
							n.Attr[i].Val = name + fragOf(u)
						} else if name, ok := names[strings.TrimSuffix(p, "/")+"/index.html"]; ok {
							n.Attr[i].Val = name + fragOf(u)
						} else {
							n.Attr[i].Val = p // a file of the site: from its root
						}
					}
				case "src", "poster":
					if p, ok := local(a.Val); ok {
						n.Attr[i].Val = p
					}
				}
			}
			return true
		})
		if pg.Title == "" {
			if h := findAtom(body, atom.H1); h != nil {
				pg.Title = squash(textOf(h))
			}
		}
		if pg.Title == "" {
			pg.Title = pg.Name
		}
		pg.CSS = strings.Join(own, "\n\n")
		pg.HTML = prettyMarkup(body)
		s.Pages = append(s.Pages, pg)
	}
	s.CSS = strings.Join(css, "\n\n")
	if len(s.Pages) > 0 {
		s.Home = s.Pages[0].Name
		if t := s.Pages[0].Title; t != "" && t != "index" {
			s.Title = t
		}
	}
	s.uniqueNames()
	return s, nil
}

func fragOf(u *url.URL) string {
	if u.Fragment != "" {
		return "#" + u.Fragment
	}
	return ""
}

// siteFromWeb makes one page from the internet into a site of one page.
func siteFromWeb(u *url.URL, body []byte) *site {
	doc, err := html.Parse(bytes.NewReader(body))
	pg := &sitePage{Name: "page"}
	s := &site{Title: u.Host, Home: "page", Pages: []*sitePage{pg}}
	if err != nil {
		pg.HTML = "<pre>" + html.EscapeString(string(body)) + "</pre>"
		return s
	}
	var own, linked []string
	walkHTML(doc, func(n *html.Node) bool {
		switch n.DataAtom {
		case atom.Title:
			if pg.Title == "" {
				pg.Title = squash(textOf(n))
			}
		case atom.Style:
			own = append(own, trimBlankLines(textOf(n)))
			return false
		case atom.Link:
			if strings.EqualFold(attr(n, "rel"), "stylesheet") {
				if r, err := u.Parse(attr(n, "href")); err == nil {
					linked = append(linked, "/* linked: "+r.String()+" */")
				}
			}
		}
		return true
	})
	b := findAtom(doc, atom.Body)
	if b == nil {
		b = doc
	}
	cleanBody(b)
	walkHTML(b, func(n *html.Node) bool {
		for i, a := range n.Attr {
			if a.Key == "href" || a.Key == "src" || a.Key == "poster" {
				if strings.HasPrefix(a.Val, "#") {
					continue
				}
				if r, err := u.Parse(strings.TrimSpace(a.Val)); err == nil {
					n.Attr[i].Val = r.String()
				}
			}
		}
		return true
	})
	if pg.Title == "" {
		pg.Title = u.Host
	}
	s.Title = pg.Title
	s.CSS = strings.Join(linked, "\n")
	pg.CSS = strings.Join(own, "\n\n")
	pg.HTML = prettyMarkup(b)
	return s
}

// webClient fetches pages. Its name says only that it is a browser.
var webClient = &http.Client{Timeout: 20 * time.Second}

const webAgent = "Mozilla/5.0 (X11; Linux x86_64) sy-web/1.0"

// webFetch gets a page: its body, its address after redirects, and its type.
func webFetch(addr string) ([]byte, *url.URL, string, error) {
	req, err := http.NewRequest("GET", addr, nil)
	if err != nil {
		return nil, nil, "", err
	}
	req.Header.Set("User-Agent", webAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5")
	resp, err := webClient.Do(req)
	if err != nil {
		return nil, nil, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
	if err != nil {
		return nil, nil, "", err
	}
	if resp.StatusCode >= 400 {
		return b, resp.Request.URL, resp.Header.Get("Content-Type"), &webStatusErr{resp.Status}
	}
	return b, resp.Request.URL, resp.Header.Get("Content-Type"), nil
}

type webStatusErr struct{ status string }

func (e *webStatusErr) Error() string { return "the site answered " + e.status }

// ---- small HTML helpers ---------------------------------------------------------------------

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func walkHTML(n *html.Node, f func(*html.Node) bool) {
	if !f(n) {
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling // f may take c out
		walkHTML(c, f)
		c = next
	}
}

func findAtom(n *html.Node, a atom.Atom) *html.Node {
	var got *html.Node
	walkHTML(n, func(c *html.Node) bool {
		if got != nil {
			return false
		}
		if c.Type == html.ElementNode && c.DataAtom == a {
			got = c
			return false
		}
		return true
	})
	return got
}

func textOf(n *html.Node) string {
	var b strings.Builder
	walkHTML(n, func(c *html.Node) bool {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		return true
	})
	return b.String()
}

var spaces = regexp.MustCompile(`\s+`)

func squash(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

// cleanBody takes out what a text browser has no use for: scripts, comments,
// and <style> (that went to the page's style already).
func cleanBody(b *html.Node) {
	walkHTML(b, func(n *html.Node) bool {
		drop := n.Type == html.CommentNode
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Script, atom.Noscript, atom.Template, atom.Style, atom.Link, atom.Meta:
				drop = true
			}
		}
		if drop && n.Parent != nil {
			n.Parent.RemoveChild(n)
			return false
		}
		return true
	})
}

// ---- markup as the editor shows it ---------------------------------------------------------

var htmlBlock = map[atom.Atom]bool{
	atom.Address: true, atom.Article: true, atom.Aside: true, atom.Blockquote: true, atom.Body: true,
	atom.Details: true, atom.Dialog: true, atom.Dd: true, atom.Div: true, atom.Dl: true, atom.Dt: true,
	atom.Fieldset: true, atom.Figcaption: true, atom.Figure: true, atom.Footer: true, atom.Form: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Header: true, atom.Hgroup: true, atom.Hr: true, atom.Li: true, atom.Main: true, atom.Nav: true,
	atom.Ol: true, atom.P: true, atom.Pre: true, atom.Section: true, atom.Table: true, atom.Thead: true,
	atom.Tbody: true, atom.Tfoot: true, atom.Tr: true, atom.Td: true, atom.Th: true, atom.Ul: true,
	atom.Summary: true, atom.Iframe: true, atom.Video: true, atom.Audio: true, atom.Caption: true,
	atom.Picture: true, atom.Canvas: true, atom.Select: true, atom.Svg: true,
}

var htmlVoid = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

func isBlock(n *html.Node) bool { return n.Type == html.ElementNode && htmlBlock[n.DataAtom] }

func openTag(n *html.Node) string {
	var b strings.Builder
	b.WriteString("<" + n.Data)
	for _, a := range n.Attr {
		if a.Val == "" && (a.Key == "controls" || a.Key == "allowfullscreen" || a.Key == "hidden" || a.Key == "disabled" || a.Key == "checked" || a.Key == "autoplay" || a.Key == "muted" || a.Key == "loop") {
			b.WriteString(" " + a.Key)
			continue
		}
		b.WriteString(" " + a.Key + `="` + html.EscapeString(a.Val) + `"`)
	}
	b.WriteString(">")
	return b.String()
}

// inlineMarkup is n written on one line, its spaces folded.
func inlineMarkup(n *html.Node) string {
	switch n.Type {
	case html.TextNode:
		return spaces.ReplaceAllString(html.EscapeString(n.Data), " ")
	case html.ElementNode:
		s := openTag(n)
		if htmlVoid[n.Data] {
			return s
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			s += inlineMarkup(c)
		}
		return s + "</" + n.Data + ">"
	}
	return ""
}

// prettyMarkup writes the children of n as indented markup.
func prettyMarkup(n *html.Node) string {
	var out []string
	var put func(n *html.Node, depth int)
	ind := func(d int) string { return strings.Repeat("  ", d) }
	putKids := func(n *html.Node, depth int) {
		line := ""
		flush := func() {
			if t := strings.TrimSpace(line); t != "" {
				out = append(out, ind(depth)+t)
			}
			line = ""
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isBlock(c) {
				flush()
				put(c, depth)
				continue
			}
			if c.Type == html.ElementNode && c.Data == "br" {
				line += "<br>"
				flush()
				continue
			}
			line += inlineMarkup(c)
		}
		flush()
	}
	put = func(n *html.Node, depth int) {
		if n.DataAtom == atom.Pre {
			var b bytes.Buffer
			_ = html.Render(&b, n)
			out = append(out, ind(depth)+b.String())
			return
		}
		if htmlVoid[n.Data] {
			out = append(out, ind(depth)+openTag(n))
			return
		}
		allInline := true
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isBlock(c) {
				allInline = false
				break
			}
		}
		if allInline {
			in := ""
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				in += inlineMarkup(c)
			}
			one := openTag(n) + strings.TrimSpace(in) + "</" + n.Data + ">"
			if len(one)+2*depth <= 110 || !strings.Contains(in, "<br>") {
				out = append(out, ind(depth)+one)
				return
			}
		}
		out = append(out, ind(depth)+openTag(n))
		putKids(n, depth+1)
		out = append(out, ind(depth)+"</"+n.Data+">")
	}
	putKids(n, 0)
	return strings.Join(out, "\n")
}

// parseMarkup reads a page's markup as the inside of a <body>.
func parseMarkup(markup string) []*html.Node {
	ctx := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(markup), ctx)
	if err != nil {
		return nil
	}
	return nodes
}
