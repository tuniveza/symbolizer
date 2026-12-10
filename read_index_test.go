package main

import (
	"os"
	"testing"
)

func TestReadSplitEntry(t *testing.T) {
	cases := []struct{ in, title, num string }{
		{"1. Introduction to OpenGL............................1", "1. Introduction to OpenGL", "1"},
		{"     Buffer Objects .......................91", "Buffer Objects", "91"},
		{"Figures ........ xxi", "Figures", "xxi"},
		{"Texture Assembly    13", "Texture Assembly", "13"},
		{"Just words here", "Just words here", ""},
	}
	for _, c := range cases {
		title, num := readSplitEntry(c.in)
		if title != c.title || num != c.num {
			t.Errorf("readSplitEntry(%q) = %q, %q; want %q, %q", c.in, title, num, c.title, c.num)
		}
	}
	wrapped := []string{"Vertex-Array Objects ........", "..........104", "Attribute Groups ......110"}
	for i, want := range []string{"Vertex-Array Objects ........ ..........104", "Vertex-Array Objects ........ ..........104", "Attribute Groups ......110"} {
		if got := readWordsEntry(wrapped, i); got != want {
			t.Errorf("readWordsEntry(%d) = %q, want %q", i, got, want)
		}
	}
	if title, num := readSplitEntry(readWordsEntry(wrapped, 1)); title != "Vertex-Array Objects" || num != "104" {
		t.Errorf("wrapped entry splits as %q, %q", title, num)
	}
	if readRoman("xxi") != 21 || readRoman("iv") != 4 || readRoman("map") != 0 {
		t.Error("readRoman")
	}
	if got := readTitleCore("3.2 Buffer Objects"); got != "buffer objects" {
		t.Errorf("readTitleCore = %q", got)
	}
}

// SY_TEST_PDF=<a book with a contents page>: the real lookups.
func TestReadFindTargetBook(t *testing.T) {
	path := os.Getenv("SY_TEST_PDF")
	if path == "" {
		t.Skip("SY_TEST_PDF not set")
	}
	t.Setenv("PATH", "/usr/bin:/bin") // poppler's pdftotext (TestMain empties PATH)
	lines := readPageLines(path, 10)
	if len(lines) == 0 {
		t.Fatal("no lines on page 10")
	}
	for _, l := range lines[:min(len(lines), 6)] {
		msg := readFindTarget(path, 10, 1019, l.text, lines)
		t.Logf("%q -> page %d: %s", l.text, msg.page, msg.say)
	}
	for _, s := range []string{"Figures ........ xxi", "1. Introduction to OpenGL.........1"} {
		msg := readFindTarget(path, 8, 1019, s, readPageLines(path, 8))
		t.Logf("%q -> page %d: %s", s, msg.page, msg.say)
	}
	l := lines[3]
	if got := readLineAt(lines, (l.x0+l.x1)/2, (l.y0+l.y1)/2, 60); got != l.text {
		t.Errorf("readLineAt = %q, want %q", got, l.text)
	}
}
