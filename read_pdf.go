package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
	"golang.org/x/sys/unix"
)

// read_pdf.go — how a PDF page is shown, three ways (Tab changes):
//
//	Picture  the page itself in full colour, as a kitty picture held by
//	         Unicode placeholder cells (like Codex's real fonts), so the
//	         screen still sees ordinary cells. Needs kitty.
//	Colour   the page drawn with text: each cell is ▀ with the top half's
//	         colour as its letter colour and the bottom half's as its
//	         background. Works in any true-colour terminal.
//	Words    the page's words (pdftotext -layout), coloured: headings,
//	         code and plain text.
//
// poppler's pdftoppm and pdftotext do the work, in the background.

const (
	readPicture = iota
	readColour
	readWords
)

var readViewNames = []string{"Picture", "Colour", "Words"}

// readJob is one page to draw at one size.
type readJob struct {
	path         string
	page         int
	view         int
	w, h         int  // the cells it has
	fitPage      bool // the whole page in h rows (else as wide as w, scrolled)
	cellW, cellH int  // a cell's size in pixels
}

func (j readJob) key() string {
	return fmt.Sprintf("%s|%d|%d|%dx%d|%v|%dx%d", j.path, j.page, j.view, j.w, j.h, j.fitPage, j.cellW, j.cellH)
}

// readOut is a drawn page.
type readOut struct {
	key        string
	err        string
	png        []byte   // Picture: the page
	cols, rows int      // Picture: the cells it fills
	lines      []string // Colour and Words: ready-coloured rows
	centre     bool     // Colour: the rows sit in the middle
}

type readOutMsg struct{ out readOut }

// readKitty: Picture view is possible (kitty; SY_READ_PICTURES=0 turns it off).
var readKitty = os.Getenv("KITTY_WINDOW_ID") != "" && os.Getenv("SY_READ_PICTURES") != "0"

// readCell is a cell's size in pixels (10 × 20 when the terminal does not say).
func readCell() (int, int) {
	if ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 && ws.Xpixel > 0 {
		return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
	}
	return 10, 20
}

// recently drawn pages, so turning back is at once
var readMemo = struct {
	sync.Mutex
	outs map[string]readOut
	keys []string
}{outs: map[string]readOut{}}

func readRender(j readJob) readOut {
	k := j.key()
	readMemo.Lock()
	if o, ok := readMemo.outs[k]; ok {
		readMemo.Unlock()
		return o
	}
	readMemo.Unlock()
	var o readOut
	switch j.view {
	case readPicture:
		o = readRenderPicture(j)
	case readColour:
		o = readRenderColour(j)
	default:
		o = readRenderWords(j)
	}
	o.key = k
	if o.err == "" {
		readMemo.Lock()
		readMemo.outs[k] = o
		readMemo.keys = append(readMemo.keys, k)
		if len(readMemo.keys) > 16 {
			delete(readMemo.outs, readMemo.keys[0])
			readMemo.keys = readMemo.keys[1:]
		}
		readMemo.Unlock()
	}
	return o
}

var readSizeRe = regexp.MustCompile(`Page\s+\d+\s+size:\s+([\d.]+)\s+x\s+([\d.]+)`)

// readPageSize is the page's size in points (A4 when pdfinfo does not say).
func readPageSize(path string, page int) (float64, float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "pdfinfo", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), path).Output()
	if m := readSizeRe.FindStringSubmatch(string(out)); m != nil {
		w, _ := strconv.ParseFloat(m[1], 64)
		h, _ := strconv.ParseFloat(m[2], 64)
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return 595, 842
}

// readPNG draws the page as a PNG exactly pxW × pxH.
func readPNG(path string, page, pxW, pxH int) ([]byte, error) {
	dir, err := os.MkdirTemp("", "sy-read-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out := filepath.Join(dir, "page")
	p := strconv.Itoa(page)
	c := exec.CommandContext(ctx, "pdftoppm", "-png", "-singlefile", "-f", p, "-l", p,
		"-scale-to-x", strconv.Itoa(pxW), "-scale-to-y", strconv.Itoa(pxH), path, out)
	if msg, err := c.CombinedOutput(); err != nil {
		why := strings.TrimSpace(string(msg))
		if why == "" {
			why = err.Error()
		}
		return nil, fmt.Errorf("%s", why)
	}
	return os.ReadFile(out + ".png")
}

// readFit is the page's size in pixels: as wide as boxW (or, fitting the
// page, also no taller than boxH), keeping its shape.
func readFit(pw, ph float64, boxW, boxH int, fitPage bool) (int, int) {
	s := float64(boxW) / pw
	if fitPage {
		s = math.Min(s, float64(boxH)/ph)
	}
	return max(1, int(math.Round(pw*s))), max(1, int(math.Round(ph*s)))
}

func readRenderPicture(j readJob) readOut {
	pw, ph := readPageSize(j.path, j.page)
	maxCells := len(codexDiacritics) // a placeholder can name this many rows and columns
	boxW, boxH := min(j.w, maxCells)*j.cellW, j.h*j.cellH
	pxW, pxH := readFit(pw, ph, boxW, boxH, j.fitPage)
	if rows := (pxH + j.cellH - 1) / j.cellH; rows > maxCells { // too tall to name every row: smaller
		pxW, pxH = readFit(pw, ph, boxW, maxCells*j.cellH, true)
	}
	b, err := readPNG(j.path, j.page, pxW, pxH)
	if err != nil {
		return readOut{err: err.Error()}
	}
	return readOut{png: b, cols: (pxW + j.cellW - 1) / j.cellW, rows: (pxH + j.cellH - 1) / j.cellH}
}

func readRenderColour(j readJob) readOut {
	pw, ph := readPageSize(j.path, j.page)
	pxW, pxH := readFit(pw, ph, j.w, j.h*2, j.fitPage) // a cell is two square pixels, one above the other
	pxH += pxH % 2
	b, err := readPNG(j.path, j.page, pxW, pxH)
	if err != nil {
		return readOut{err: err.Error()}
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return readOut{err: err.Error()}
	}
	return readOut{lines: readHalfBlocks(img), centre: true}
}

// readHalfBlocks draws a picture as rows of ▀.
func readHalfBlocks(img image.Image) []string {
	bd := img.Bounds()
	at := func(x, y int) [3]uint8 {
		if y >= bd.Max.Y {
			return [3]uint8{255, 255, 255}
		}
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	}
	var lines []string
	for y := bd.Min.Y; y < bd.Max.Y; y += 2 {
		var sb strings.Builder
		var lastT, lastB [3]uint8
		for x := bd.Min.X; x < bd.Max.X; x++ {
			t, b := at(x, y), at(x, y+1)
			if x == bd.Min.X || t != lastT {
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", t[0], t[1], t[2])
			}
			if x == bd.Min.X || b != lastB {
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm", b[0], b[1], b[2])
			}
			lastT, lastB = t, b
			sb.WriteString("▀")
		}
		sb.WriteString(ansiReset)
		lines = append(lines, sb.String())
	}
	return lines
}

func readRenderWords(j readJob) readOut {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p := strconv.Itoa(j.page)
	b, err := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-f", p, "-l", p, j.path, "-").Output()
	if err != nil {
		return readOut{err: "pdftotext could not read it: " + err.Error()}
	}
	text := strings.ReplaceAll(string(b), "\f", "")
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n "), "\n") {
		lines = append(lines, readWrap(strings.TrimRight(strings.ReplaceAll(l, "\t", "    "), " "), max(j.w, 10))...)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return readOut{lines: []string{sgr(cDim, cBG, false, true, false) + "This page has no words to read (it may be a picture: Tab shows it)." + ansiReset}}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		fg, bold := readWordsColour(l)
		out[i] = sgr(fg, cBG, bold, false, false) + l + ansiReset
	}
	return readOut{lines: out}
}

// readWrap cuts a line into pieces at most w wide, the later ones indented like the first.
func readWrap(l string, w int) []string {
	if runewidth.StringWidth(l) <= w {
		return []string{l}
	}
	indent := len(l) - len(strings.TrimLeft(l, " "))
	if indent > w/2 {
		indent = 0
	}
	var out []string
	rest := l
	first := true
	for rest != "" {
		room := w
		if !first {
			room = w - indent
		}
		piece := runewidth.Truncate(rest, room, "")
		if piece == "" {
			break
		}
		if !first {
			piece = strings.Repeat(" ", indent) + piece
			rest = strings.TrimPrefix(rest, strings.TrimLeft(piece, " "))
		} else {
			rest = strings.TrimPrefix(rest, piece)
		}
		out = append(out, piece)
		rest = strings.TrimLeft(rest, " ")
		first = false
	}
	return out
}

var readCodeRe = regexp.MustCompile(`[{};]\s*$|^\s*(#include|#define|//|/\*|int |void |float |return |for \(|if \(|while \(|def |class |func |glBegin|gl[A-Z]\w*\()`)
var readHeadRe = regexp.MustCompile(`^\s*((Chapter|CHAPTER|Part|PART|Section|Appendix)\s+\w+|\d+(\.\d+)*\.?\s+[A-Z])`)

// readWordsColour: headings in ember and bold, code in the accent colour, the rest as text.
func readWordsColour(l string) (string, bool) {
	t := strings.TrimSpace(l)
	switch {
	case t == "":
		return cText, false
	case readCodeRe.MatchString(l):
		return cAccent, false
	case len([]rune(t)) <= 60 && !strings.HasSuffix(t, ".") && (readHeadRe.MatchString(l) || readAllCaps(t)):
		return cEmber, true
	}
	return cText, false
}

func readAllCaps(t string) bool {
	letters := 0
	for _, r := range t {
		if unicode.IsLetter(r) {
			if unicode.IsLower(r) {
				return false
			}
			letters++
		}
	}
	return letters >= 4
}

// ---- pictures in kitty -----------------------------------------------------------------------

var readNextID = 1

// readSend is the escape codes that give kitty the page as picture id,
// for placeholders cols × rows.
func readSend(id int, b []byte, cols, rows int) string {
	b64 := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for i := 0; i < len(b64); i += 4096 {
		end := min(i+4096, len(b64))
		more := 1
		if end == len(b64) {
			more = 0
		}
		if i == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,U=1,f=100,i=%d,c=%d,r=%d,q=2,m=%d;%s\x1b\\", id, cols, rows, more, b64[i:end])
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, b64[i:end])
		}
	}
	return sb.String()
}

func readForget(id int) string { return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id) }

// readPlaceRow is row r of picture id, cols cells wide.
func readPlaceRow(id, r, cols int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", id>>16&0xff, id>>8&0xff, id&0xff)
	for c := 0; c < cols; c++ {
		sb.WriteRune(0x10EEEE)
		sb.WriteRune(codexDiacritics[r])
		sb.WriteRune(codexDiacritics[c])
	}
	sb.WriteString(ansiReset)
	return sb.String()
}

// readRenderCmd draws a page in the background.
func readRenderCmd(j readJob) tea.Cmd {
	return func() tea.Msg { return readOutMsg{out: readRender(j)} }
}
