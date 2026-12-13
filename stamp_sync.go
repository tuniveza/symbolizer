package main

// ---- Stamper and plain text files: the .stamped twin -------------------------------------
//
// In Stamper mode every text file is worked on as a .stamped file (the owner
// asked, 12 Dec 2026: "in stamper mode all text files are considered .stamped
// and the original .text file stays in sync"; ".text are never overwritten
// to a stamp file, they are copied and extension changed").
//
//	notes.txt   the original: never gets a stamp line
//	notes.stamped  its twin: a copy with the extension changed, where the stamps go
//
// Opening a text file in Stamper (or going to Stamper with one open) puts its
// twin in the tab instead: made by copying the first time, kept afterwards.
// Every save of the twin writes the same text, without its stamp lines, to
// the original, so the two stay in sync. If the original was changed outside
// Stamper meanwhile, the twin takes its text and keeps each stamp above the
// line it stood above (a stamp whose line is gone moves to the next line
// that is still there). Leaving Stamper puts the original back in the tab.
//
// The pairs are kept in ~/.local/share/symbolizer/stamp-twins.json, so a twin
// opened by itself later still keeps its original in sync, and a .stamped
// file made by hand never writes over a text file that only shares its name.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// stampTextExts are the plain text files Stamper works on through a twin.
var stampTextExts = map[string]bool{".txt": true, ".text": true, ".md": true, ".markdown": true}

// stampTextFile: is path a plain text file Stamper puts a twin in place of.
func stampTextFile(path string) bool {
	return path != "" && stampTextExts[strings.ToLower(filepath.Ext(path))]
}

// stampTwinPath is the original's twin: the same name, ending in .stamped.
func stampTwinPath(src string) string {
	return strings.TrimSuffix(src, filepath.Ext(src)) + ".stamped"
}

// ---- the pairs, on disk -------------------------------------------------------------------

var (
	twinMu     sync.Mutex
	twinPairs  map[string]string // twin -> original
	twinLoaded bool
)

func twinsFile() string { return filepath.Join(dataDirOf(), "stamp-twins.json") }

func loadTwinsLocked() {
	if twinLoaded {
		return
	}
	twinLoaded = true
	twinPairs = map[string]string{}
	if data, err := os.ReadFile(twinsFile()); err == nil {
		json.Unmarshal(data, &twinPairs)
	}
}

// stampTwinSource is the original a twin keeps in sync ("" if none).
func stampTwinSource(twin string) string {
	twinMu.Lock()
	defer twinMu.Unlock()
	loadTwinsLocked()
	return twinPairs[twin]
}

func rememberTwin(twin, src string) {
	twinMu.Lock()
	defer twinMu.Unlock()
	loadTwinsLocked()
	if twinPairs[twin] == src {
		return
	}
	twinPairs[twin] = src
	if data, err := json.MarshalIndent(twinPairs, "", "  "); err == nil {
		os.MkdirAll(filepath.Dir(twinsFile()), 0o755)
		writeAtomic(twinsFile(), data)
	}
}

// ---- the text ---------------------------------------------------------------------------------

// unstamped is text with its stamp lines taken out (line endings kept).
func unstamped(data []byte) []byte {
	lines := bytes.SplitAfter(data, []byte("\n"))
	var out bytes.Buffer
	for _, l := range lines {
		if _, ok := stampMarker([]rune(strings.TrimRight(string(l), "\r\n"))); ok {
			continue
		}
		out.Write(l)
	}
	return out.Bytes()
}

// restamp is the original's lines with the twin's stamps put back: each
// stamp above the line it stood above in the twin. A stamp whose line is
// gone goes above the next line that is still there (at the end: last).
func restamp(src, twin []string) []string {
	out := make([]string, 0, len(src)+8)
	var pending []string
	si := 0
	for _, t := range twin {
		if _, ok := stampMarker([]rune(t)); ok {
			pending = append(pending, t)
			continue
		}
		j := -1
		for k := si; k < len(src); k++ {
			if src[k] == t {
				j = k
				break
			}
		}
		if j < 0 {
			continue // this line was taken out of the original
		}
		out = append(out, src[si:j]...)
		out = append(out, pending...)
		out = append(out, src[j])
		pending, si = nil, j+1
	}
	out = append(out, src[si:]...)
	return append(out, pending...)
}

// splitLines splits text into lines without their endings, and tells what
// ending it used and whether it ended with one.
func splitLines(data []byte) (lines []string, nl string, final bool) {
	s := string(data)
	nl = "\n"
	if strings.Contains(s, "\r\n") {
		nl = "\r\n"
	}
	final = strings.HasSuffix(s, "\n")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	if s == "" && !final {
		return nil, nl, false
	}
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), nl, final
}

func joinLines(lines []string, nl string, final bool) []byte {
	s := strings.Join(lines, nl)
	if final && len(lines) > 0 {
		s += nl
	}
	return []byte(s)
}

// stampTwinReady makes or updates src's twin so it has src's text, and
// remembers the pair. It says whether the twin is there.
func stampTwinReady(src string) (string, error) {
	twin := stampTwinPath(src)
	orig, err := os.ReadFile(src)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	old, terr := os.ReadFile(twin)
	switch {
	case terr != nil: // the first time: a copy
		if _, err := writeAtomic(twin, orig); err != nil {
			return "", err
		}
	case !bytes.Equal(unstamped(old), orig): // the original changed outside Stamper
		sl, nl, final := splitLines(orig)
		tl, _, _ := splitLines(old)
		if _, err := writeAtomic(twin, joinLines(restamp(sl, tl), nl, final)); err != nil {
			return "", err
		}
	}
	rememberTwin(twin, src)
	return twin, nil
}

// stampSyncSource is told a .stamped file was written: its original gets the
// same text without the stamp lines. Safe to run in the background.
func stampSyncSource(twin string, data []byte) {
	src := stampTwinSource(twin)
	if src == "" {
		return
	}
	want := unstamped(data)
	if cur, err := os.ReadFile(src); err == nil && bytes.Equal(cur, want) {
		return
	}
	writeAtomic(src, want)
}

// ---- the tabs -------------------------------------------------------------------------------

// stampTwinIn: in Stamper, a text file on screen is swapped for its twin.
func (m *Model) stampTwinIn() tea.Cmd {
	b := m.buf
	if !m.inStamp() || b.Binary || b.Draft || !stampTextFile(b.Path) {
		return nil
	}
	if !m.saveNow() {
		m.sayErr("Stamper works on a copy ending in .stamped, but " + filepath.Base(b.Path) + " could not be saved first, so it stays as it is.")
		return nil
	}
	src := b.Path
	twin, err := stampTwinReady(src)
	if err != nil {
		m.sayErr("Could not make " + filepath.Base(stampTwinPath(src)) + ": " + err.Error())
		return nil
	}
	if i := m.findTab(twin); i >= 0 { // the twin is open already: one tab for both
		m.tabs = append(m.tabs[:m.cur], m.tabs[m.cur+1:]...)
		if i > m.cur {
			i--
		}
		m.showTab(i)
	} else {
		nb := NewBuffer()
		if err := nb.Load(twin); err != nil {
			m.sayErr("Could not open " + filepath.Base(twin) + ": " + err.Error())
			return nil
		}
		nb.Cursor = Pos{twinRow(nb.Lines, b.Cursor.Row), 0}
		m.swapBuf(nb)
	}
	m.say(modes[stampMode].Icon() + "  Stamping " + filepath.Base(twin) + ", a copy of " + filepath.Base(src) +
		". " + filepath.Base(src) + " never gets stamps: it keeps the same text, in sync.")
	return nil
}

// stampTwinsOut: leaving Stamper, every twin in a tab goes back to its original.
func (m *Model) stampTwinsOut() {
	m.saveNow()
	cur := m.cur
	for i := range m.tabs {
		b := m.tabBuf(i)
		src := stampTwinSource(b.Path)
		if src == "" || !fileExists(src) || m.findTab(src) >= 0 {
			continue
		}
		nb := NewBuffer()
		if nb.Load(src) != nil {
			continue
		}
		nb.Cursor = Pos{min(srcRow(b.Lines, b.Cursor.Row), len(nb.Lines)-1), 0}
		m.storeTab()
		m.showTab(i)
		m.swapBuf(nb)
	}
	m.storeTab()
	m.showTab(cur)
}

// swapBuf puts nb in the tab on screen in place of what is there.
func (m *Model) swapBuf(nb *Buffer) {
	m.buf = nb
	m.left, m.savePaused, m.saveErr = 0, false, ""
	m.resetHighlighter()
	m.storeTab()
	m.ensureVisible()
}

// twinRow is the twin's row for the original's row r (stamp lines skipped).
func twinRow(lines [][]rune, r int) int {
	n := 0
	for i, l := range lines {
		if _, ok := stampMarker(l); ok {
			continue
		}
		if n == r {
			return i
		}
		n++
	}
	return max(len(lines)-1, 0)
}

// srcRow is the original's row for the twin's row r.
func srcRow(lines [][]rune, r int) int {
	n := 0
	for i := 0; i < r && i < len(lines); i++ {
		if _, ok := stampMarker(lines[i]); !ok {
			n++
		}
	}
	return n
}
