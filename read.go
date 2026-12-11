package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Read mode (owner asked, 9 Dec 2026): every PDF on the computer, on
// shelves (Coding, Graphics, PlayStation dev …), and a reader that shows a
// page in full colour (a kitty picture), drawn with coloured text, or as
// its words. The same reader opens beside the code in Text mode: AltGr+R
// (read_panel.go).
//
//	Library   ↑↓ choose · ←→ shelf · type to search · Enter read it · F5 look again
//	Reader    PgDn / → next page · PgUp / ← back · Space read on · ↑↓ scroll
//	          Tab Picture / Colour / Words · Z whole page or full width
//	          digits + Enter go to a page · Home / End first / last page
//	          C centred in the middle of sy · F the whole sy window · I go to a page
//	          Esc or Backspace back to the shelves

const readMode = 9 // its place in modes

type readDoc struct {
	pdf     readPDF
	page    int // from 1
	view    int
	fitPage bool
	scroll  int
	jump    string // digits typed: the page to go to
	asking  bool   // I was pressed: digits and Enter go to a page

	want   string  // the drawing asked for (its key)
	out    readOut // the last drawing that came
	outKey string
	imgID  int // the kitty picture showing it
}

type readState struct {
	lib      *readLib
	scanning bool
	shelf    int // the chosen shelf (in readShelvesFound)
	sel, top int
	query    string
	doc      *readDoc

	panel, focus bool   // Text mode: the reader panel is open / has the keys (read_panel.go)
	big          string // "" · "centre" (C: in the middle of sy) · "full" (F: the whole sy window)

	ox, oy    int        // where the reader was drawn last, on the screen
	body      readBodyAt // where its page was drawn, for a click on a contents line (read_index.go)
	hits      []readHit  // what the mouse can click there (read_mouse.go)
	lastClick time.Time  // for a double click on a PDF
}

func (m *Model) inRead() bool { return m.mode == readMode }

// readEnsure makes Read mode's state, with the last scan, and the PDF read last open again.
func (m *Model) readEnsure() {
	if m.read != nil {
		return
	}
	m.read = &readState{lib: readLoad()}
	if p := readPagesLoad()[""]; p.Path != "" {
		if _, err := os.Stat(p.Path); err == nil {
			m.read.doc = m.readOpenDoc(readPDF{Path: p.Path, Title: p.Title, Pages: p.Pages})
		}
	}
}

func (m *Model) enterRead() tea.Cmd {
	m.readEnsure()
	m.showTree, m.treeFocus = false, false
	n := 0
	if m.read.lib != nil {
		n = len(m.read.lib.PDFs)
	}
	m.say(fmt.Sprintf("%s  Read mode. %d PDFs on your shelves. Enter reads one · Tab changes how a page shows.", modes[readMode].Icon(), n))
	return m.readScanCmd()
}

// readShelvesFound are the shelves with something on them, and how many.
func (r *readState) shelvesFound() ([]string, map[string]int) {
	count := map[string]int{}
	if r.lib != nil {
		for _, p := range r.lib.PDFs {
			count[p.Shelf]++
		}
	}
	var out []string
	for _, s := range readShelves {
		if count[s] > 0 {
			out = append(out, s)
		}
	}
	return out, count
}

// rows is the chosen shelf, or what the search finds on every shelf.
func (r *readState) rows() []readPDF {
	if r.lib == nil {
		return nil
	}
	var out []readPDF
	if q := strings.ToLower(strings.TrimSpace(r.query)); q != "" {
		for _, s := range readShelves {
			for _, p := range r.lib.PDFs {
				if p.Shelf == s && mgMatch(strings.ToLower(p.Title+" "+p.Path+" "+p.Shelf), q) {
					out = append(out, p)
				}
			}
		}
		return out
	}
	shelves, _ := r.shelvesFound()
	if len(shelves) == 0 {
		return nil
	}
	r.shelf = max(0, min(r.shelf, len(shelves)-1))
	for _, p := range r.lib.PDFs {
		if p.Shelf == shelves[r.shelf] {
			out = append(out, p)
		}
	}
	return out
}

// ---- pages read, remembered ---------------------------------------------------------------

type readPlace struct {
	Path  string `json:"path,omitempty"`
	Title string `json:"title,omitempty"`
	Pages int    `json:"pages,omitempty"`
	Page  int    `json:"page"`
}

func readPagesPath() string {
	if p := readCachePath(); p != "" {
		return filepath.Join(filepath.Dir(p), "read-pages.json")
	}
	return ""
}

// readPagesLoad: the page each PDF was left on; "" is the PDF read last.
func readPagesLoad() map[string]readPlace {
	out := map[string]readPlace{}
	if b, err := os.ReadFile(readPagesPath()); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

func readPagesSave(d *readDoc) {
	p := readPagesPath()
	if p == "" || d == nil {
		return
	}
	all := readPagesLoad()
	all[d.pdf.Path] = readPlace{Page: d.page}
	all[""] = readPlace{Path: d.pdf.Path, Title: d.pdf.Title, Pages: d.pdf.Pages, Page: d.page}
	os.MkdirAll(filepath.Dir(p), 0o755)
	if b, err := json.Marshal(all); err == nil {
		os.WriteFile(p, b, 0o644)
	}
}

// readOpenDoc opens a PDF on the page it was left on, in the view used last.
func (m *Model) readOpenDoc(p readPDF) *readDoc {
	d := &readDoc{pdf: p, page: 1, view: readPicture}
	if pl, ok := readPagesLoad()[p.Path]; ok && pl.Page > 0 {
		d.page = pl.Page
	}
	if p.Pages > 0 {
		d.page = min(d.page, p.Pages)
	}
	if v, err := strconv.Atoi(loadSettings()["read-view"]); err == nil && v >= 0 && v < len(readViewNames) {
		d.view = v
	}
	if !readKitty && d.view == readPicture {
		d.view = readColour
	}
	d.fitPage = loadSettings()["read-fit"] == "page"
	return d
}

// ---- keys -----------------------------------------------------------------------------------

func (m *Model) readKey(k tea.Key) tea.Cmd {
	r := m.read
	if r == nil {
		m.readEnsure()
		r = m.read
	}
	if r.doc != nil {
		return m.readDocKey(keyName(k), k.Text)
	}
	return m.readLibKey(keyName(k), k)
}

// readLibKey is a key on the shelves. It says whether it used the key, for the panel.
func (m *Model) readLibKey(name string, k tea.Key) tea.Cmd {
	r := m.read
	rows := r.rows()
	shelves, _ := r.shelvesFound()
	switch name {
	case "up":
		r.sel--
	case "down":
		r.sel++
	case "pgup":
		r.sel -= 10
	case "pgdown":
		r.sel += 10
	case "home":
		r.sel = 0
	case "end":
		r.sel = len(rows) - 1
	case "left", "shift+tab":
		if r.query == "" && len(shelves) > 0 {
			r.shelf = (r.shelf + len(shelves) - 1) % len(shelves)
			r.sel, r.top = 0, 0
		}
	case "right", "tab":
		if r.query == "" && len(shelves) > 0 {
			r.shelf = (r.shelf + 1) % len(shelves)
			r.sel, r.top = 0, 0
		}
	case "enter":
		if r.sel >= 0 && r.sel < len(rows) {
			r.doc = m.readOpenDoc(rows[r.sel])
			readPagesSave(r.doc)
			m.say("Reading " + r.doc.pdf.Title + ". PgDn next page · Tab: Picture, Colour or Words · Esc back to the shelves.")
		}
		return nil
	case "backspace":
		if rs := []rune(r.query); len(rs) > 0 {
			r.query = string(rs[:len(rs)-1])
			r.sel, r.top = 0, 0
		}
	case "esc":
		r.query = ""
		r.sel, r.top = 0, 0
	case "f5":
		m.say("Looking for PDFs again…")
		return m.readScanCmd()
	default:
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) && (t != " " || r.query != "") {
			r.query += t
			r.sel, r.top = 0, 0
		}
	}
	r.sel = max(0, min(r.sel, len(r.rows())-1))
	return nil
}

// readDocKey is a key in the reader.
func (m *Model) readDocKey(name, text string) tea.Cmd {
	r := m.read
	d := r.doc
	last := d.pdf.Pages
	turn := func(n int) {
		p := d.page + n
		if last > 0 {
			p = min(p, last)
		}
		p = max(p, 1)
		if p != d.page {
			d.page, d.scroll = p, 0
			readPagesSave(d)
		}
	}
	if d.asking || d.jump != "" {
		switch {
		case name == "enter":
			if n, err := strconv.Atoi(d.jump); err == nil {
				turn(n - d.page)
			}
			d.jump, d.asking = "", false
		case name == "esc":
			d.jump, d.asking = "", false
		case name == "backspace":
			if d.jump != "" {
				d.jump = d.jump[:len(d.jump)-1]
			} else {
				d.asking = false
			}
		case len(text) == 1 && text[0] >= '0' && text[0] <= '9':
			if len(d.jump) < 6 {
				d.jump += text
			}
		case d.asking:
			// typing a page number: other keys wait
		default:
			d.jump = ""
			return m.readDocKey(name, text)
		}
		return nil
	}
	switch name {
	case "c", "C", "shift+c":
		r.big = map[bool]string{true: "", false: "centre"}[r.big == "centre"]
		d.scroll = 0
		m.say(map[bool]string{true: "The page is in the middle of sy. C again or Esc: back.", false: "The page is back in its place."}[r.big == "centre"])
		return nil
	case "f", "F", "shift+f":
		r.big = map[bool]string{true: "", false: "full"}[r.big == "full"]
		d.scroll = 0
		m.say(map[bool]string{true: "The page fills sy. F again or Esc: back.", false: "The page is back in its place."}[r.big == "full"])
		return nil
	case "i", "I", "shift+i":
		d.asking, d.jump = true, ""
		m.say("Go to page: type its number, then Enter. Esc: never mind.")
		return nil
	}
	switch name {
	case "pgdown", "right", "n":
		turn(1)
	case "pgup", "left", "p":
		turn(-1)
	case "space":
		if d.scroll < m.readMaxScroll(d) {
			d.scroll += max(1, m.readBodyH()-2)
		} else {
			turn(1)
		}
	case "shift+space":
		if d.scroll > 0 {
			d.scroll = max(0, d.scroll-max(1, m.readBodyH()-2))
		} else {
			turn(-1)
		}
	case "down":
		d.scroll += 3
	case "up":
		d.scroll = max(0, d.scroll-3)
	case "home":
		turn(-d.page)
	case "end":
		if last > 0 {
			turn(last - d.page)
		}
	case "tab", "shift+tab":
		step := 1
		if name == "shift+tab" {
			step = len(readViewNames) - 1
		}
		d.view = (d.view + step) % len(readViewNames)
		if !readKitty && d.view == readPicture {
			d.view = (d.view + step) % len(readViewNames)
		}
		d.scroll = 0
		saveSetting("read-view", strconv.Itoa(d.view))
		m.say(readViewNames[d.view] + ": " + readViewWhat[d.view])
	case "z", "Z", "shift+z":
		d.fitPage = !d.fitPage
		d.scroll = 0
		fit := "width"
		if d.fitPage {
			fit = "page"
		}
		saveSetting("read-fit", fit)
	case "enter":
		if n, err := strconv.Atoi(d.jump); err == nil {
			turn(n - d.page)
		}
		d.jump = ""
	case "esc", "backspace":
		if r.big != "" && name == "esc" {
			r.big = "" // out of the middle or the whole window first
			return nil
		}
		r.big = ""
		r.doc = nil
	default:
		if len(text) == 1 && text[0] >= '0' && text[0] <= '9' && len(d.jump) < 6 {
			d.jump += text
		}
	}
	return nil
}

var readViewWhat = []string{
	"the page itself, in full colour.",
	"the page drawn with coloured text (half blocks), in any terminal.",
	"the page's words: headings, code and text in their own colours.",
}

// ---- the reader, drawn ----------------------------------------------------------------------------

// readBodyH is how many rows the page has in the reader on screen now.
func (m *Model) readBodyH() int {
	if m.readBig() == "full" {
		return max(1, m.height-2)
	}
	return max(1, m.textHeight()-2)
}

// readBig is how the open page is shown big now: "centre", "full" or "".
// Only while it has the keys: in Read mode, or the reader beside the code.
func (m *Model) readBig() string {
	r := m.read
	if r == nil || r.doc == nil || r.big == "" || m.help || m.picker != nil {
		return ""
	}
	if m.inRead() || m.mode == 0 && r.panel && r.focus {
		return r.big
	}
	return ""
}

// readCentreW is the width of the page's column in the middle of sy (C).
func (m *Model) readCentreW() int {
	return max(min(m.width, 40), min(m.width-4, max(70, m.width*3/5)))
}

// readBigView draws the page big: in a column in the middle of sy, between
// its bars (C), or over the whole sy window (F).
func (m *Model) readBigView(sb *strings.Builder) {
	r := m.read
	blank := func(w int) string { return sgr(cText, cBG, false, false, false) + strings.Repeat(" ", w) + ansiReset }
	if r.big == "full" {
		r.ox, r.oy = 0, 0
		lines := m.readViewer(r.doc, m.width, m.height, true)
		for len(lines) < m.height {
			lines = append(lines, blank(m.width))
		}
		sb.WriteString(strings.Join(lines[:m.height], "\n"))
		return
	}
	sb.WriteString(paintRow(m.topPanel(), 0, m.width))
	sb.WriteByte('\n')
	sb.WriteString(paintRow(m.tabBar(), 1, m.width))
	sb.WriteByte('\n')
	h := m.textHeight()
	cw := m.readCentreW()
	left := (m.width - cw) / 2
	r.ox, r.oy = left, textTop
	lines := m.readViewer(r.doc, cw, h, true)
	for i := 0; i < h; i++ {
		l := blank(cw)
		if i < len(lines) {
			l = lines[i]
		}
		sb.WriteString(blank(left) + l + blank(m.width-left-cw))
		sb.WriteByte('\n')
	}
	sb.WriteString(paintRow(m.infoLine(), m.height-3, m.width))
	sb.WriteByte('\n')
	status := m.statusBar()
	if m.inRead() {
		status = m.readStatus()
	}
	sb.WriteString(paintRow(status, m.height-2, m.width))
	sb.WriteByte('\n')
	sb.WriteString(m.bottomLine())
}

// readMaxScroll is how far the page shown can scroll.
func (m *Model) readMaxScroll(d *readDoc) int {
	n := d.out.rows
	if d.out.lines != nil {
		n = len(d.out.lines)
	}
	return max(0, n-m.readBodyH())
}

// readViewer draws the reader in w × h cells: a title line, the page, a hint line.
func (m *Model) readViewer(d *readDoc, w, h int, focus bool) []string {
	m.read.hits = m.read.hits[:0]
	bodyH := max(1, h-2)
	view := d.view
	if !readKitty && view == readPicture {
		view = readColour
	}
	cw, ch := readCell()
	j := readJob{path: d.pdf.Path, page: d.page, view: view, w: max(w-2, 4), h: bodyH, fitPage: d.fitPage, cellW: cw, cellH: ch}
	m.readAsk(d, j)

	bar := cBarBG
	of := ""
	if d.pdf.Pages > 0 {
		of = " of " + strconv.Itoa(d.pdf.Pages)
	}
	pageText := "page " + strconv.Itoa(d.page) + of
	if d.jump != "" || d.asking {
		pageText = "go to page " + d.jump + "▏ (Enter)"
	}
	fit := "full width"
	if d.fitPage {
		fit = "whole page"
	}
	right := pageText + " · " + readViewNames[view] + " · " + fit + " "
	titleW := max(w-runewidthOf(right)-4, 4)
	head := mgRender(seg{text: " " + modes[readMode].Icon() + " ", fg: cEmber, bg: bar, bold: true},
		seg{text: d.pdf.Title, fg: cStatusText, bg: bar, bold: focus, w: titleW},
		seg{text: right, fg: cDim, bg: bar, w: max(w-titleW-4, 0), right: true})
	out := []string{mgPad(mgFit2(head, w), w, bar)}

	m.read.body = readBodyAt{x: m.read.ox, y: m.read.oy + 1, w: w, h: bodyH}
	body := m.readBody(d, w, bodyH)
	out = append(out, body...)

	out = append(out, m.readDocBar(d, w, len(out), focus))
	return out[:min(len(out), h)]
}

func runewidthOf(s string) int { return ansi.StringWidth(s) }

// readBody is the page itself, bodyH rows each w wide.
func (m *Model) readBody(d *readDoc, w, bodyH int) []string {
	blank := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", w) + ansiReset
	out := make([]string, 0, bodyH)
	say := func(s, fg string) {
		for len(out) < bodyH/2-1 {
			out = append(out, blank)
		}
		out = append(out, mgPad(lipgloss.PlaceHorizontal(w, lipgloss.Center, mgRender(seg{text: s, fg: fg, bg: cBG, italic: true}),
			lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(hex(cBG)))), w, cBG))
	}
	o := d.out
	switch {
	case d.outKey == "" && o.err == "":
		say("Drawing page "+strconv.Itoa(d.page)+"…", cDim)
	case o.err != "":
		say("This page could not be drawn: "+mgFit(o.err, w-32), cError)
	case o.png != nil:
		if d.imgID == 0 {
			say("Drawing page "+strconv.Itoa(d.page)+"…", cDim)
			break
		}
		d.scroll = max(0, min(d.scroll, o.rows-bodyH))
		pad := max(0, (w-o.cols)/2)
		left := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", pad) + ansiReset
		rightW := max(0, w-pad-o.cols)
		right := sgr(cText, cBG, false, false, false) + strings.Repeat(" ", rightW) + ansiReset
		for r := d.scroll; r < min(o.rows, d.scroll+bodyH); r++ {
			out = append(out, left+readPlaceRow(d.imgID, r, min(o.cols, w))+right)
		}
	default:
		d.scroll = max(0, min(d.scroll, len(o.lines)-bodyH))
		for i := d.scroll; i < min(len(o.lines), d.scroll+bodyH); i++ {
			l := o.lines[i]
			lw := ansi.StringWidth(l)
			if lw > w {
				l, lw = ansi.Truncate(l, w, ""), w
			}
			pad := 0
			if o.centre {
				pad = max(0, (w-lw)/2) // a drawn page sits in the middle
			}
			out = append(out, sgr(cText, cBG, false, false, false)+strings.Repeat(" ", pad)+ansiReset+l+
				sgr(cText, cBG, false, false, false)+strings.Repeat(" ", max(0, w-pad-lw))+ansiReset)
		}
	}
	for len(out) < bodyH {
		out = append(out, blank)
	}
	return out
}

// readAsk asks for the page to be drawn for job j, unless it is drawn or on its way.
func (m *Model) readAsk(d *readDoc, j readJob) {
	k := j.key()
	if d.outKey == k || d.want == k {
		return
	}
	d.want = k
	if syProgram == nil { // tests: draw it now
		m.readGot(readRender(j))
		return
	}
	go func() { syProgram.Send(readOutMsg{out: readRender(j)}) }()
}

// readGot takes a drawn page. A picture goes to kitty, and the one before is forgotten.
func (m *Model) readGot(o readOut) tea.Cmd {
	if m.read == nil || m.read.doc == nil || m.read.doc.want != o.key {
		return nil // a page no longer wanted
	}
	d := m.read.doc
	d.out, d.outKey = o, o.key
	if o.png == nil || !readKitty {
		return nil
	}
	old := d.imgID
	d.imgID = 0x5d0000 + readNextID
	readNextID = readNextID%0xffff + 1
	raw := readSend(d.imgID, o.png, o.cols, o.rows)
	if old != 0 {
		raw += readForget(old)
	}
	return tea.Raw(raw)
}

// ---- the shelves, drawn ---------------------------------------------------------------------------

// readRows draws Read mode in the text area.
func (m *Model) readRows(sb *strings.Builder) {
	m.readEnsure()
	m.read.ox, m.read.oy = 0, textTop
	h := m.textHeight()
	var lines []string
	if m.read.doc != nil {
		lines = m.readViewer(m.read.doc, m.width, h, true)
	} else {
		lines = m.readLibrary(m.width, h, true)
	}
	for len(lines) < h {
		lines = append(lines, sgr(cText, cBG, false, false, false)+strings.Repeat(" ", m.width)+ansiReset)
	}
	for _, l := range lines[:h] {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
}

// readLibrary draws the shelves in w × h: wide, the shelves on the left and
// the PDFs on the right; narrow (the panel), one list under headings.
func (m *Model) readLibrary(w, h int, focus bool) []string {
	r := m.read
	r.hits = r.hits[:0]
	shelves, count := r.shelvesFound()
	rows := r.rows()
	var out []string
	add := func(s string) { out = append(out, mgPad(mgFit2(s, w), w, cBG)) }

	search := "⌕ type to search"
	sfg := cDim
	if r.query != "" {
		search, sfg = "⌕ "+r.query+"▏", cEmber
	}
	total := 0
	if r.lib != nil {
		total = len(r.lib.PDFs)
	}
	state := strconv.Itoa(total) + " PDFs"
	if r.scanning {
		state += " · looking…"
	}
	add(mgRender(seg{text: " " + modes[readMode].Icon() + "  Your PDFs", fg: cEmber, bg: cBG, bold: true},
		seg{text: "  " + state, fg: cDim, bg: cBG}))
	add(mgRender(seg{text: " " + search, fg: sfg, bg: cBG, w: w - 1}))
	add("")
	listTop := len(out)
	listH := max(1, h-listTop-1)

	shelfW := 0
	if w >= 70 && r.query == "" {
		shelfW = 24
	}
	if r.lib == nil || total == 0 {
		msg := "Looking for PDFs on your computer…"
		if !r.scanning && r.lib != nil {
			msg = "No PDFs found. F5 looks again."
		}
		add(mgRender(seg{text: "  " + msg, fg: cDim, bg: cBG, italic: true}))
	} else {
		// the shelves, on the left
		var left []string
		for i, s := range shelves {
			bg, fg, mark := cBG, cText, "  "
			if i == r.shelf {
				bg, fg, mark = cSelection, cSelectedText, "▸ "
			}
			left = append(left, mgRender(seg{text: mark, fg: cEmber, bg: bg, bold: true},
				seg{text: s, fg: fg, bg: bg, w: shelfW - 8, bold: i == r.shelf},
				seg{text: strconv.Itoa(count[s]) + " ", fg: cDim, bg: bg, w: 6, right: true}))
		}
		// the PDFs
		narrowHead := shelfW == 0 && r.query == "" && len(shelves) > 0 // the shelf's name above the list
		pdfH := listH
		if narrowHead {
			pdfH = max(1, listH-1)
		}
		r.top = max(0, min(r.top, r.sel))
		if r.sel >= r.top+pdfH {
			r.top = r.sel - pdfH + 1
		}
		listW := w - shelfW - 1
		var right []string
		for i := r.top; i < min(len(rows), r.top+pdfH); i++ {
			p := rows[i]
			bg, fg, mark := cBG, cText, "  "
			if i == r.sel {
				bg, fg, mark = cSelection, cSelectedText, "▸ "
			}
			pages := ""
			if p.Pages > 0 {
				pages = strconv.Itoa(p.Pages) + " p "
			}
			where := shortPath(filepath.Dir(p.Path))
			if shelfW == 0 && r.query == "" {
				where = ""
			}
			if r.query != "" {
				where = p.Shelf + " · " + where
			}
			titleW := max(listW-2-8, 8)
			if where != "" && listW > 60 {
				titleW = listW * 55 / 100
			}
			line := mgRender(seg{text: mark, fg: cEmber, bg: bg, bold: true},
				seg{text: p.Title, fg: fg, bg: bg, w: titleW, bold: i == r.sel},
				seg{text: pages, fg: cAccent, bg: bg, w: 8, right: true})
			if where != "" && listW > 60 {
				line += mgRender(seg{text: "  " + where, fg: cDim, bg: bg, w: max(listW-titleW-10, 0)})
			}
			right = append(right, mgPad(line, listW, bg))
		}
		if narrowHead {
			right = append([]string{mgRender(seg{text: " ◂ " + shelves[r.shelf] + " ▸  " + strconv.Itoa(count[shelves[r.shelf]]), fg: cEmber, bg: cBG, bold: true, w: listW})}, right...)
			if len(right) > listH {
				right = right[:listH]
			}
		}
		for i := 0; i < listH; i++ {
			l, rt := "", ""
			if i < len(left) && shelfW > 0 {
				l = left[i]
			}
			if i < len(right) {
				rt = right[i]
			}
			row := ""
			if shelfW > 0 {
				row = mgPad(l, shelfW, cBG) + mgRender(seg{text: "│", fg: cGutterLine, bg: cBG})
			}
			y := len(out)
			if i < len(left) && shelfW > 0 {
				r.addHit(0, shelfW, y, "shelf", i)
			}
			switch {
			case narrowHead && i == 0:
				r.addHit(0, w/2, y, "shelf-", 0)
				r.addHit(w/2, w, y, "shelf+", 0)
			case i < len(right):
				k := r.top + i
				if narrowHead {
					k--
				}
				if k < len(rows) {
					x0 := 0
					if shelfW > 0 {
						x0 = shelfW + 1
					}
					r.addHit(x0, w, y, "pdf", k)
				}
			}
			add(row + rt)
		}
	}
	for len(out) < h-1 {
		add("")
	}
	out = append(out, m.readLibBar(w, len(out), focus))
	return out[:min(len(out), h)]
}

func (m *Model) readStatus() string {
	left := m.syBlock(cStatusBG) + stStatus.Render(" ") + stStatus.Bold(true).Render("Read")
	where := ""
	if m.read != nil && m.read.doc != nil {
		where = shortPath(m.read.doc.pdf.Path)
	} else if m.read != nil {
		if rows := m.read.rows(); m.read.sel < len(rows) {
			where = shortPath(rows[m.read.sel].Path)
		}
	}
	right := stStatusDim.Render("Alt+M modes · F1 keys ") + m.syBlock(cStatusBG)
	room := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	mid := stStatus.Render("  " + mgFit(where, max(room, 0)))
	return mgPad(left+mid, m.width-lipgloss.Width(right), cStatusBG) + right
}
