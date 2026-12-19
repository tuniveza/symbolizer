package main

// ---- linking parts of a page to pages, in Web mode ------------------------------------------------
//
// The owner asked, 19 Dec 2026: Alt + L on any element that can be clicked
// as a link goes into link mode, to choose the page it goes to; chosen
// (Enter or a click) it goes to that page. Elements that can be a link: a
// link (<a>, <area>), a button (<button>, <input type=button|submit|reset|
// image>), a picture (<img>), and any element already given a page.
//
// A link keeps its page in href="name"; any other element in
// data-page="name". On the web pages written out, an element with
// data-page opens its page when clicked (onclick, and Enter on it).
//
// An element is found again in the markup by its number among these
// elements, in the order they are written; only its own tag is rewritten,
// so the rest of the markup stays exactly as it was typed.

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// linkCandidate says whether an element with this tag and these attributes can be a link.
func linkCandidate(a atom.Atom, attrs []html.Attribute) bool {
	get := func(k string) string {
		for _, x := range attrs {
			if x.Key == k {
				return x.Val
			}
		}
		return ""
	}
	if get("data-page") != "" {
		return true
	}
	switch a {
	case atom.A, atom.Area, atom.Button, atom.Img:
		return true
	case atom.Input:
		switch strings.ToLower(get("type")) {
		case "button", "submit", "reset", "image":
			return true
		}
	}
	return false
}

// linkOrder numbers the elements that can be links, in the order they are written.
func linkOrder(nodes []*html.Node) map[*html.Node]int {
	order := map[*html.Node]int{}
	for _, n := range nodes {
		walkHTML(n, func(c *html.Node) bool {
			if c.Type == html.ElementNode && linkCandidate(c.DataAtom, c.Attr) {
				order[c] = len(order)
			}
			return true
		})
	}
	return order
}

// linkTarget is where an element that can be a link goes: its href (a
// link) or data-page; "" when it goes nowhere yet.
func linkTarget(n *html.Node) string {
	if n.DataAtom == atom.A || n.DataAtom == atom.Area {
		if h := attr(n, "href"); h != "" {
			return h
		}
	}
	return attr(n, "data-page")
}

// rewriteLinkTags calls fix on the start tag of every element that can be a
// link, with its number; fix changes its attributes and says whether it did.
// Only the changed tags are written again.
func rewriteLinkTags(markup string, fix func(k int, t *html.Token) bool) (string, bool) {
	z := html.NewTokenizer(strings.NewReader(markup))
	var b strings.Builder
	k, changed := 0, false
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			t := z.Token()
			if linkCandidate(t.DataAtom, t.Attr) {
				if fix(k, &t) {
					changed = true
					raw = t.String()
				}
				k++
			}
		}
		b.WriteString(raw)
	}
	return b.String(), changed
}

func setAttr(t *html.Token, key, val string) {
	for i, a := range t.Attr {
		if a.Key == key {
			if val == "" {
				t.Attr = append(t.Attr[:i], t.Attr[i+1:]...)
			} else {
				t.Attr[i].Val = val
			}
			return
		}
	}
	if val != "" {
		t.Attr = append(t.Attr, html.Attribute{Key: key, Val: val})
	}
}

// setPageLink makes element k of the markup go to page name ("": nowhere).
func setPageLink(markup string, k int, name string) (string, bool) {
	return rewriteLinkTags(markup, func(i int, t *html.Token) bool {
		if i != k {
			return false
		}
		if t.DataAtom == atom.A || t.DataAtom == atom.Area {
			setAttr(t, "href", name)
			setAttr(t, "data-page", "")
		} else {
			setAttr(t, "data-page", name)
		}
		return true
	})
}

// renamePageLinks makes every link to page old go to page new.
func renamePageLinks(markup, old, new string) string {
	out, _ := rewriteLinkTags(markup, func(_ int, t *html.Token) bool {
		did := false
		for i, a := range t.Attr {
			if a.Key != "href" && a.Key != "data-page" || strings.Contains(a.Val, "://") {
				continue
			}
			path, frag, _ := strings.Cut(a.Val, "#")
			if path != "" && siteName(path) == old {
				t.Attr[i].Val = new
				if frag != "" {
					t.Attr[i].Val += "#" + frag
				}
				did = true
			}
		}
		return did
	})
	return out
}

// renamePage gives page p a new title, and a name made from it; every link
// to it, on every page, follows.
func (s *site) renamePage(p *sitePage, title string) {
	old := p.Name
	p.Title = title
	if old == s.Home && old == "index" {
		return // the home page keeps index: it is index.html on the web
	}
	p.Name = ""
	p.Name = s.newPageName(title)
	if p.Name == old {
		return
	}
	for _, q := range s.Pages {
		q.HTML = renamePageLinks(q.HTML, old, p.Name)
	}
	if s.Home == old {
		s.Home = p.Name
	}
}
