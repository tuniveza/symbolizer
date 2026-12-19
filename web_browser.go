package main

// ---- Alt + O in Web mode: the website in the computer's web browser -------------------------------
//
// The owner asked, 19 Dec 2026. A website in ~/web: its web pages are
// written again (so they hold every change) and the page showing now opens
// in the browser (xdg-open: the browser the computer is set to use). A page
// from the internet: its address opens. In the list: the chosen website's
// home page.

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// webBrowserOpen opens target in the web browser (a variable: tests open nothing).
var webBrowserOpen = func(target string) error {
	if !have("xdg-open") {
		return errNoXdgOpen
	}
	c := exec.Command("xdg-open", target)
	c.Stdout, c.Stderr = nil, nil
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

type webErr string

func (e webErr) Error() string { return string(e) }

const errNoXdgOpen = webErr("there is no xdg-open on this computer to start the browser")

// webOpenBrowser is Alt + O.
func (m *Model) webOpenBrowser() {
	w := m.web
	var s *site
	path, page := "", ""
	switch {
	case w.doc != nil && w.doc.addr != "":
		if err := webBrowserOpen(w.doc.addr); err != nil {
			m.sayErr("Could not open the browser: " + err.Error())
			return
		}
		m.say("Opened " + w.doc.addr + " in the web browser.")
		return
	case w.doc != nil && w.doc.path != "":
		s, path, page = w.doc.site, w.doc.path, w.doc.page
	case w.doc == nil && w.sel >= 0 && w.sel < len(w.entries):
		e := w.entries[w.sel]
		if e.folder {
			target := filepath.Join(e.path, "index.html")
			if !fileExists(target) {
				m.say("That folder has no index.html. Enter makes it a .website file first.")
				return
			}
			if err := webBrowserOpen(target); err != nil {
				m.sayErr("Could not open the browser: " + err.Error())
				return
			}
			m.say("Opened " + shortPath(target) + " in the web browser.")
			return
		}
		var err error
		if s, err = loadSite(e.path); err != nil {
			m.sayErr("Could not read " + shortPath(e.path) + ": " + err.Error())
			return
		}
		path, page = e.path, s.Home
	default:
		m.say("Nothing to open: choose a website first.")
		return
	}
	ex := siteExportDir(path)
	if _, err := exportSite(s, ex); err != nil { // the web pages hold every change
		m.sayErr("Could not write the web pages: " + err.Error())
		return
	}
	file := siteFiles(s)[page]
	if file == "" {
		file = "index.html"
	}
	target := filepath.Join(ex, filepath.FromSlash(file))
	if err := webBrowserOpen(target); err != nil {
		m.sayErr("Could not open the browser: " + err.Error())
		return
	}
	m.say("Opened “" + strings.TrimSpace(s.Title) + "” in the web browser: " + shortPath(target))
}
