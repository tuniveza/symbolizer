package main

// fontsize.go — sy's own window keeps its text size (20 Nov 2026, owner
// asked: "keep the current size when it closes and/or is opened"). The size
// kitty's Ctrl+Shift+= / Ctrl+Shift+− give is saved in
// ~/.local/share/symbolizer/font-size whenever it changes, and put back when
// sy opens again in its own window (class symbolizer: the launcher, Left
// Alt + AltGr). sy run inside an ordinary terminal leaves that terminal's
// size alone.
//
// Each file keeps its own size (23 Nov 2026, owner: "consistent for the txt
// file that is opened, and the same until closed"). In Text mode the size
// belongs to the file on screen: switching tabs or opening sy on a file puts
// that file's size back, and Ctrl+Shift+= / − changes only that file's size
// (saved by path in font-sizes.json). A file never seen gets the last size
// chosen (font-size). Other modes leave the size as it is; a change made
// there only becomes that default.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// fontSizeKeep: off in tests (TestMain).
var fontSizeKeep = true

const fontSizeQuery = "kitty-query-font_size"

type fontSizeOwnMsg struct{ own bool }

// fontSizeSetMsg: kitty has been told a size (a moment ago).
type fontSizeSetMsg struct{}

// fontSizeState is the window's size bookkeeping (sy's own window only).
type fontSizeState struct {
	key     string              // what the size on screen belongs to: a tab, or "other"
	now     float64             // the size kitty has now, as far as sy knows
	setting bool                // a size was sent to kitty and has not landed yet
	tabs    map[*Buffer]float64 // sizes of the files open in this run
}

func fontSizesFile() string { return filepath.Join(dataDirOf(), "font-sizes.json") }

// fontSizesMax: the most files remembered; the oldest go first.
const fontSizesMax = 500

type fontSizeEntry struct {
	Path string  `json:"path"`
	Pt   float64 `json:"pt"`
}

func fontSizesLoad() []fontSizeEntry {
	var es []fontSizeEntry
	if b, err := os.ReadFile(fontSizesFile()); err == nil {
		json.Unmarshal(b, &es)
	}
	return es
}

// fontSizeOf is the saved size of the file at path (0: none).
func fontSizeOf(path string) float64 {
	for _, e := range fontSizesLoad() {
		if e.Path == path {
			return e.Pt
		}
	}
	return 0
}

// fontSizeSave keeps pt as the size of the file at path (newest last).
func fontSizeSave(path string, pt float64) {
	es := fontSizesLoad()
	out := make([]fontSizeEntry, 0, len(es)+1)
	for _, e := range es {
		if e.Path == path {
			if e.Pt == pt {
				return
			}
			continue
		}
		out = append(out, e)
	}
	out = append(out, fontSizeEntry{path, pt})
	if len(out) > fontSizesMax {
		out = out[len(out)-fontSizesMax:]
	}
	b, _ := json.MarshalIndent(out, "", " ")
	os.MkdirAll(dataDirOf(), 0o755)
	tmp := fontSizesFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, fontSizesFile())
	}
}

// fontSizeDefault is the last size chosen anywhere (0: none yet).
func fontSizeDefault() float64 {
	b, err := os.ReadFile(fontSizeFile())
	if err != nil {
		return 0
	}
	pt, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil || pt < 4 || pt > 100 {
		return 0
	}
	return pt
}

func fontSizeSaveDefault(pt float64) {
	s := strconv.FormatFloat(pt, 'f', -1, 64) + "\n"
	if b, err := os.ReadFile(fontSizeFile()); err == nil && string(b) == s {
		return
	}
	os.MkdirAll(dataDirOf(), 0o755)
	os.WriteFile(fontSizeFile(), []byte(s), 0o644)
}

func fontPath(b *Buffer) string {
	if b.Path == "" || b.Draft {
		return ""
	}
	if a, err := filepath.Abs(b.Path); err == nil {
		return a
	}
	return b.Path
}

func fontSizeFile() string { return filepath.Join(dataDirOf(), "font-size") }

// dataDirOf is ~/.local/share/symbolizer (XDG_DATA_HOME respected).
func dataDirOf() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "symbolizer")
}

// fontSizeStart finds out whether sy runs in its own window (class
// symbolizer). The size itself is put back by fontSizeSync.
func fontSizeStart() tea.Cmd {
	if !fontSizeKeep || os.Getenv("KITTY_WINDOW_ID") == "" || os.Getenv("KITTY_LISTEN_ON") == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "kitten", "@", "ls", "--match", "id:"+os.Getenv("KITTY_WINDOW_ID")).Output()
		if err != nil {
			return fontSizeOwnMsg{}
		}
		var oses []struct {
			WMClass string `json:"wm_class"`
		}
		if json.Unmarshal(out, &oses) != nil || len(oses) == 0 || oses[0].WMClass != "symbolizer" {
			return fontSizeOwnMsg{}
		}
		return fontSizeOwnMsg{own: true}
	}
}

// fontSizeKey is what the size on screen should belong to now.
func (m *Model) fontSizeKey() string {
	if m.mode != 0 {
		return "other"
	}
	return fmt.Sprintf("tab %p", m.buf)
}

// fontSizeWant is the size the file on screen should have (0: leave it).
func (m *Model) fontSizeWant() float64 {
	if pt, ok := m.font.tabs[m.buf]; ok {
		return pt
	}
	pt := 0.0
	if p := fontPath(m.buf); p != "" {
		pt = fontSizeOf(p)
	}
	if pt == 0 {
		pt = fontSizeDefault()
	}
	if pt == 0 {
		pt = m.font.now // nothing saved yet: the file keeps the size it opens at
	}
	if pt > 0 {
		m.font.tabs[m.buf] = pt
		if p := fontPath(m.buf); p != "" {
			fontSizeSave(p, pt)
		}
	}
	return pt
}

// fontSizeSync puts the file's own size back when the file on screen (or
// the mode) changed. Called after every update.
func (m *Model) fontSizeSync() tea.Cmd {
	if !m.ownWindow || m.font.setting {
		return nil
	}
	key := m.fontSizeKey()
	if key == m.font.key {
		return nil
	}
	m.font.key = key
	if key == "other" {
		return nil
	}
	pt := m.fontSizeWant()
	if pt == 0 || pt == m.font.now {
		return nil
	}
	m.font.now = pt
	m.font.setting = true
	size := strconv.FormatFloat(pt, 'f', -1, 64)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		exec.CommandContext(ctx, "kitten", "@", "set-font-size", size).Run()
		time.Sleep(200 * time.Millisecond) // answers to older questions land first
		return fontSizeSetMsg{}
	}
}

// fontSizeAsk asks kitty for the size now (in sy's own window).
func (m *Model) fontSizeAsk() tea.Cmd {
	if !m.ownWindow {
		return nil
	}
	return tea.RequestCapability(fontSizeQuery)
}

// fontSizeGot takes the size kitty answered with. A size sy did not set is
// the owner's choice: it becomes the file's size (in Text mode) and the
// default for files never seen.
func (m *Model) fontSizeGot(content string) {
	name, val, ok := strings.Cut(content, "=")
	if !ok || name != fontSizeQuery || m.font.setting {
		return
	}
	pt, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || pt < 4 || pt > 100 {
		return
	}
	first := m.font.now == 0
	if pt == m.font.now {
		return
	}
	m.font.now = pt
	if first && m.font.key != "other" {
		return // the size kitty opened with, before sy put the file's size back
	}
	fontSizeSaveDefault(pt)
	if m.font.key == "other" || m.font.key != m.fontSizeKey() {
		return
	}
	m.font.tabs[m.buf] = pt
	if p := fontPath(m.buf); p != "" {
		fontSizeSave(p, pt)
	}
}
