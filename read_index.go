package main

import (
	"bytes"
	"encoding/xml"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// read_index.go — click a line of a book's contents or index page to go
// where it points (owner asked, 10 Dec 2026), in Read mode and in the reader
// beside the code, in every view (Picture, Colour, Words).
//
// The line clicked is found with pdftotext -bbox-layout (the words and where
// they are on the page). Its page number is the number at its end, as
// contents lines have ("Buffer Objects ........ 91", "Figures ... xxi"). The
// number printed in a book is rarely the PDF's own page (the front pages come
// first), so the PDF page is looked for: the page that has the line's title
// and that number in its top or bottom lines. A line with no number, on a
// page whose other lines have them, goes to the first page after this one
// that starts a line with its title.

type readJumpMsg struct {
	path string
	from int // the page clicked on
	page int // where to go; 0: nowhere
	say  string
}

// readBodyAt is where the page body was drawn last (readViewer), for clicks.
type readBodyAt struct{ x, y, w, h int }

// readIndexClick: a click at screen x, y on the page. It returns false when
// the click is not on the page.
func (m *Model) readIndexClick(x, y int) (tea.Cmd, bool) {
	r := m.read
	d := r.doc
	b := r.body
	if d == nil || b.w == 0 || x < b.x || x >= b.x+b.w || y < b.y || y >= b.y+b.h {
		return nil, false
	}
	row, col := y-b.y, x-b.x
	o := d.out
	path, page := d.pdf.Path, d.page
	var fx, fy float64 // where on the page, 0–1 across and down
	var text string    // Words view: the line itself
	switch {
	case o.png != nil:
		pad := max(0, (b.w-o.cols)/2)
		if col < pad || col >= pad+o.cols || o.rows == 0 {
			return nil, true
		}
		fx, fy = (float64(col-pad)+0.5)/float64(o.cols), (float64(d.scroll+row)+0.5)/float64(o.rows)
	case o.lines != nil && o.centre:
		i := d.scroll + row
		if i >= len(o.lines) || len(o.lines) == 0 {
			return nil, true
		}
		lw := ansi.StringWidth(o.lines[i])
		pad := max(0, (b.w-lw)/2)
		if col < pad || col >= pad+lw {
			return nil, true
		}
		fx, fy = (float64(col-pad)+0.5)/float64(lw), (float64(i)+0.5)/float64(len(o.lines))
	case o.lines != nil:
		i := d.scroll + row
		if i >= len(o.lines) {
			return nil, true
		}
		text = readWordsEntry(o.lines, i)
		if text == "" {
			return nil, true
		}
	default:
		return nil, true
	}
	pages := d.pdf.Pages
	rowsOnPage := max(len(o.lines), o.rows)
	return func() tea.Msg {
		lines := readPageLines(path, page)
		if text == "" {
			text = readLineAt(lines, fx, fy, rowsOnPage)
		}
		return readFindTarget(path, page, pages, text, lines)
	}, true
}

// readWordsEntry is the contents line at row i of the Words view, put back
// together where a narrow reader wrapped it: "Vertex-Array Objects ....." on
// one row and "........104" on the next.
func readWordsEntry(lines []string, i int) string {
	row := func(j int) string {
		if j < 0 || j >= len(lines) {
			return ""
		}
		return strings.TrimSpace(ansi.Strip(lines[j]))
	}
	tail := func(t string) bool { // a wrapped end: dots, then the number
		return t != "" && (strings.HasPrefix(t, "..") || strings.HasPrefix(t, "…")) && strings.Trim(t, " .…·0123456789ivxlcdmIVXLCDM") == ""
	}
	text := row(i)
	if text == "" {
		return ""
	}
	if tail(text) {
		if prev := row(i - 1); prev != "" {
			return prev + " " + text
		}
		return text
	}
	if _, num := readSplitEntry(text); num == "" && tail(row(i+1)) {
		return text + " " + row(i+1)
	}
	return text
}

// readJumped goes to the page a click found.
func (m *Model) readJumped(msg readJumpMsg) tea.Cmd {
	if m.read == nil || m.read.doc == nil || m.read.doc.pdf.Path != msg.path || m.read.doc.page != msg.from {
		return nil // the reader moved on meanwhile
	}
	if msg.page == 0 {
		if msg.say != "" {
			m.say(msg.say)
		}
		return nil
	}
	d := m.read.doc
	d.page, d.scroll = msg.page, 0
	readPagesSave(d)
	m.say(msg.say + " Page " + strconv.Itoa(msg.from) + " was the contents.")
	return nil
}

// ---- the page's lines -------------------------------------------------------------------

type readLine struct {
	x0, y0, x1, y1 float64 // 0–1 of the page
	text           string
}

type bboxDoc struct {
	Pages []struct {
		W     float64 `xml:"width,attr"`
		H     float64 `xml:"height,attr"`
		Lines []struct {
			X0    float64  `xml:"xMin,attr"`
			Y0    float64  `xml:"yMin,attr"`
			X1    float64  `xml:"xMax,attr"`
			Y1    float64  `xml:"yMax,attr"`
			Words []string `xml:"word"`
		} `xml:"flow>block>line"`
	} `xml:"body>doc>page"`
}

// readPageLines is every line of a page with where it is.
func readPageLines(path string, page int) []readLine {
	p := strconv.Itoa(page)
	out, err := exec.Command("pdftotext", "-f", p, "-l", p, "-bbox-layout", path, "-").Output()
	if err != nil {
		return nil
	}
	var doc bboxDoc
	dec := xml.NewDecoder(bytes.NewReader(out))
	dec.Strict = false // pdftotext writes XHTML; a stray & in a word must not stop it
	if dec.Decode(&doc) != nil || len(doc.Pages) == 0 {
		return nil
	}
	pg := doc.Pages[0]
	if pg.W <= 0 || pg.H <= 0 {
		return nil
	}
	var lines []readLine
	for _, l := range pg.Lines {
		lines = append(lines, readLine{l.X0 / pg.W, l.Y0 / pg.H, l.X1 / pg.W, l.Y1 / pg.H, strings.Join(l.Words, " ")})
	}
	return lines
}

// readLineAt is the line under fx, fy: on it, or the nearest within a row.
func readLineAt(lines []readLine, fx, fy float64, rows int) string {
	slack := 0.5 / float64(max(rows, 1)) // half a drawn row, in page heights
	best, bestD := "", 1.0
	for _, l := range lines {
		if fx < l.x0-0.02 || fx > l.x1+0.02 {
			continue
		}
		mid := (l.y0 + l.y1) / 2
		dist := fy - mid
		if dist < 0 {
			dist = -dist
		}
		if fy >= l.y0-slack && fy <= l.y1+slack && dist < bestD {
			best, bestD = l.text, dist
		}
	}
	return best
}

// ---- where a line points ------------------------------------------------------------------

var readEndNumRe = regexp.MustCompile(`(?i)^(.*?)[\s.·…_-]*?(?:^|[\s.·…_-])([0-9]{1,4}|[ivxlcdm]{1,8})\s*$`)

// readSplitEntry: "3.2 Buffer Objects ....... 91" -> "3.2 Buffer Objects", "91".
func readSplitEntry(s string) (title, num string) {
	s = strings.TrimSpace(s)
	mm := readEndNumRe.FindStringSubmatch(s)
	if mm == nil {
		return strings.Trim(s, " .·…_-"), ""
	}
	return strings.Trim(mm[1], " .·…_-"), mm[2]
}

// readRoman: "xxi" -> 21; 0 when it is not one.
func readRoman(s string) int {
	val := map[rune]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}
	s = strings.ToLower(s)
	total, prev := 0, 0
	for i := len(s) - 1; i >= 0; i-- {
		v := val[rune(s[i])]
		if v == 0 {
			return 0
		}
		if v < prev {
			total -= v
		} else {
			total += v
			prev = v
		}
	}
	return total
}

// readNorm keeps letters and digits, lower-cased, one space between words.
func readNorm(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}

// readTitleCore drops a section number in front: "3.2 Buffer Objects" -> "buffer objects".
func readTitleCore(title string) string {
	t := readNorm(title)
	for {
		i := strings.IndexByte(t, ' ')
		if i < 0 || strings.IndexFunc(t[:i], func(r rune) bool { return !unicode.IsDigit(r) }) >= 0 {
			return t
		}
		t = t[i+1:]
	}
}

// readPagesText is the text of pages from..to, one string a page.
func readPagesText(path string, from, to int) []string {
	out, err := exec.Command("pdftotext", "-f", strconv.Itoa(from), "-l", strconv.Itoa(to), "-layout", path, "-").Output()
	if err != nil {
		return nil
	}
	return strings.Split(string(out), "\f")
}

// readEdgeHas: the number starts or ends one of the page's first or last lines
// (where a book prints its page numbers).
func readEdgeHas(page, num string) bool {
	var lines []string
	for _, l := range strings.Split(page, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.ToLower(l))
		}
	}
	if len(lines) > 6 {
		lines = append(lines[:3], lines[len(lines)-3:]...)
	}
	// at the start or the end of the line, as page numbers are printed
	q := regexp.QuoteMeta(strings.ToLower(num))
	re := regexp.MustCompile(`^\s*` + q + `(\s|$)|(^|\s)` + q + `\s*$`)
	for _, l := range lines {
		if re.MatchString(l) {
			return true
		}
	}
	return false
}

// readFindTarget works out the PDF page a contents line points to.
func readFindTarget(path string, from, pages int, line string, onPage []readLine) readJumpMsg {
	msg := readJumpMsg{path: path, from: from}
	if line == "" {
		return msg
	}
	title, num := readSplitEntry(line)
	core := readTitleCore(title)
	shown := title
	if shown == "" {
		shown = line
	}
	if num == "" {
		numbered := 0
		for _, l := range onPage {
			if _, n := readSplitEntry(l.text); n != "" {
				numbered++
			}
		}
		if numbered < 3 || len(core) < 3 {
			return msg // not a contents page: a click on the page does nothing
		}
		to := pages
		if to <= 0 || to > from+600 {
			to = from + 600
		}
		for i, t := range readPagesText(path, from+1, to) {
			for _, l := range strings.Split(t, "\n") {
				if n := readNorm(l); n != "" && strings.HasPrefix(n, core) {
					msg.page = from + 1 + i
					msg.say = "“" + shown + "” starts on page " + strconv.Itoa(msg.page) + "."
					return msg
				}
			}
		}
		msg.say = "“" + shown + "” was not found after this page."
		return msg
	}
	want, roman := 0, false
	if n, err := strconv.Atoi(num); err == nil {
		want = n
	} else if want = readRoman(num); want > 0 {
		roman = true
	}
	if want <= 0 {
		return msg
	}
	lo, hi := max(1, want-3), want+80
	if roman {
		lo, hi = 1, want+60
	}
	if pages > 0 {
		hi = min(hi, pages)
	}
	if lo > hi {
		msg.say = "“" + shown + "” points to page " + num + ", past the end of this PDF."
		return msg
	}
	best, bestScore := 0, 0
	for i, t := range readPagesText(path, lo, hi) {
		p := lo + i
		if p == from {
			continue // the contents page itself
		}
		score := 0
		if len(core) >= 3 && strings.Contains(readNorm(t), core) {
			score += 2
		}
		if readEdgeHas(t, num) {
			score++
		}
		if score > bestScore {
			best, bestScore = p, score
		}
	}
	switch {
	case bestScore >= 2:
		msg.page = best
	case !roman && (pages == 0 || want <= pages):
		msg.page = want // nothing better: the PDF's own page of that number
	default:
		msg.say = "“" + shown + "” (page " + num + ") was not found."
		return msg
	}
	msg.say = "“" + shown + "”: printed page " + num + " is page " + strconv.Itoa(msg.page) + " of the PDF."
	if msg.page == want && !roman {
		msg.say = "“" + shown + "”: page " + num + "."
	}
	return msg
}
