package main

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// run_view.go — a program shown inside sy (run_window.go). The hook
// (runshim/sy_view.c) writes each picture into a shared file; sy copies the
// newest into kitty's shared memory and kitty draws it in the box. The keys
// and the mouse go back to the program through a FIFO, one line each.

const (
	runSlotMax = 3840 * 2160 * 4 // the biggest picture: 4K (as in sy_view.c)
	runHead    = 64
)

type runView struct {
	frame, fifo string
	so          string   // the hook library
	in          *os.File // the FIFO, for writing
	mem         []byte   // the shared file, once the program has made it
	seq         uint32   // the picture shown last
	w, h        int      // its size in pixels

	imgID      int // kitty's picture
	cols, rows int // the cells it fills
	sent       int
	shm        []string // pictures handed to kitty lately (removed if kitty did not)

	asked [2]int // the size last asked of the program
	down  int    // the mouse button held in the box (0: none)
	last  time.Time
}

type runViewTickMsg struct{ gen int }

func runViewTick(gen int) tea.Cmd {
	return tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg { return runViewTickMsg{gen: gen} })
}

// runViewStart makes the shared file and the FIFO for run gen.
func runViewStart(gen int) (*runView, error) {
	so, err := runShim()
	if err != nil {
		return nil, err
	}
	runTidyOld()
	pid := os.Getpid()
	v := &runView{frame: fmt.Sprintf("/dev/shm/sy-run-%d-%d", pid, gen)}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	v.fifo = filepath.Join(dir, fmt.Sprintf("sy-run-%d-%d.in", pid, gen))
	f, err := os.OpenFile(v.frame, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	os.Remove(v.fifo)
	if err := syscall.Mkfifo(v.fifo, 0o600); err != nil {
		os.Remove(v.frame)
		return nil, err
	}
	in, err := os.OpenFile(v.fifo, os.O_RDWR|syscall.O_NONBLOCK, 0) // read-write: never waits for the program
	if err != nil {
		v.tidy()
		return nil, err
	}
	v.in = in
	v.so = so
	return v, nil
}

func (v *runView) env() []string {
	return []string{"SDL_VIDEODRIVER=offscreen", "LD_PRELOAD=" + v.so, "SY_VIEW_FRAME=" + v.frame, "SY_VIEW_IN=" + v.fifo}
}

// tidy removes the shared file, the FIFO and pictures kitty has not taken.
func (v *runView) tidy() {
	if v == nil {
		return
	}
	if v.mem != nil {
		syscall.Munmap(v.mem)
		v.mem = nil
	}
	if v.in != nil {
		v.in.Close()
		v.in = nil
	}
	os.Remove(v.frame)
	os.Remove(v.fifo)
	for _, s := range v.shm {
		os.Remove("/dev/shm/" + s)
	}
	v.shm = nil
}

// send writes one line to the program.
func (v *runView) send(format string, a ...any) {
	if v == nil || v.in == nil {
		return
	}
	fmt.Fprintf(v.in, format+"\n", a...)
}

// ---- pictures ------------------------------------------------------------------------

// runViewFrame is a tick: a new picture goes to kitty, and the program is told the box's size.
func (m *Model) runViewFrame(msg runViewTickMsg) tea.Cmd {
	r := m.run
	if r == nil || r.view == nil || msg.gen != r.gen || r.state != "running" {
		return nil
	}
	v := r.view
	next := runViewTick(msg.gen)
	if v.mem == nil {
		st, err := os.Stat(v.frame)
		if err != nil || st.Size() < runHead+2*runSlotMax {
			return next // the program has not started showing yet
		}
		f, err := os.Open(v.frame)
		if err != nil {
			return next
		}
		mem, err := syscall.Mmap(int(f.Fd()), 0, runHead+2*runSlotMax, syscall.PROT_READ, syscall.MAP_SHARED)
		f.Close()
		if err != nil {
			return next
		}
		v.mem = mem
	}
	if string(v.mem[:4]) != "SYV1" {
		return next
	}
	// the size the box has room for, in pixels
	cw, ch := readCell()
	bw, bh := (r.w-2)*cw, (r.h-2)*ch
	if bw > 0 && bh > 0 && bw*bh*4 <= runSlotMax && v.asked != [2]int{bw, bh} {
		v.asked = [2]int{bw, bh}
		v.send("s %d %d", bw, bh)
	}
	seq := binary.LittleEndian.Uint32(v.mem[4:8])
	if seq == v.seq || !m.runShown() {
		return next
	}
	slot := int(binary.LittleEndian.Uint32(v.mem[8:12]))
	w := int(binary.LittleEndian.Uint32(v.mem[12:16]))
	h := int(binary.LittleEndian.Uint32(v.mem[16:20]))
	if w <= 0 || h <= 0 || w*h*4 > runSlotMax || slot > 1 {
		return next
	}
	v.seq, v.w, v.h = seq, w, h
	start := runHead + slot*runSlotMax
	pixels := v.mem[start : start+w*h*4]

	cols, rows := m.runFitCells(w, h)
	if v.imgID == 0 || cols != v.cols || rows != v.rows {
		v.imgID = 0x5e0000 + (r.gen*7+v.sent)%0xffff + 1
	}
	v.cols, v.rows = cols, rows
	v.sent++
	name := fmt.Sprintf("sy-run-f-%d-%d", os.Getpid(), v.sent)
	if err := os.WriteFile("/dev/shm/"+name, pixels, 0o600); err != nil {
		return next
	}
	v.shm = append(v.shm, name)
	for len(v.shm) > 6 { // kitty removes what it reads; anything it left is removed here
		os.Remove("/dev/shm/" + v.shm[0])
		v.shm = v.shm[1:]
	}
	raw := fmt.Sprintf("\x1b_Ga=T,U=1,f=32,t=s,s=%d,v=%d,i=%d,c=%d,r=%d,q=2;%s\x1b\\",
		w, h, v.imgID, cols, rows, base64.StdEncoding.EncodeToString([]byte(name)))
	return tea.Batch(tea.Raw(raw), next)
}

// runFitCells is how many cells a w × h picture fills in the box, keeping its shape.
func (m *Model) runFitCells(w, h int) (int, int) {
	r := m.run
	bc, br := r.w-2, r.h-2
	cw, ch := readCell()
	s := min(float64(bc*cw)/float64(w), float64(br*ch)/float64(h))
	cols := max(1, min(bc, int(float64(w)*s/float64(cw)+0.5)))
	rows := max(1, min(br, int(float64(h)*s/float64(ch)+0.5)))
	return cols, min(rows, len(codexDiacritics))
}

// runShown: is the box on screen now (Text mode, nothing over it)?
func (m *Model) runShown() bool {
	return m.run != nil && m.mode == 0 && !m.help && !m.modesOpen && !m.themeOpen && m.learn == nil && !m.tabMode
}

// ---- the keys ------------------------------------------------------------------------

// SDL's key codes for the keys that are not letters (SDL_keycode.h).
var runSDLKeys = map[rune]uint32{
	tea.KeyEscape: 0x1b, tea.KeyEnter: 0x0d, tea.KeyTab: 0x09, tea.KeyBackspace: 0x08, tea.KeySpace: 0x20,
	tea.KeyDelete: 0x7f, tea.KeyInsert: 0x40000049, tea.KeyHome: 0x4000004a, tea.KeyPgUp: 0x4000004b,
	tea.KeyEnd: 0x4000004d, tea.KeyPgDown: 0x4000004e, tea.KeyRight: 0x4000004f, tea.KeyLeft: 0x40000050,
	tea.KeyDown: 0x40000051, tea.KeyUp: 0x40000052,
	tea.KeyF1: 0x4000003a, tea.KeyF2: 0x4000003b, tea.KeyF3: 0x4000003c, tea.KeyF4: 0x4000003d,
	tea.KeyF7: 0x40000040, tea.KeyF8: 0x40000041, tea.KeyF9: 0x40000042, tea.KeyF10: 0x40000043,
	tea.KeyF11: 0x40000044, tea.KeyF12: 0x40000045,
}

// runSDLKey is k as SDL's key code and modifiers, or 0.
func runSDLKey(k tea.Key) (uint32, uint32) {
	var mod uint32
	if k.Mod.Contains(tea.ModShift) {
		mod |= 0x0001
	}
	if k.Mod.Contains(tea.ModCtrl) {
		mod |= 0x0040
	}
	if k.Mod.Contains(tea.ModAlt) {
		mod |= 0x0100
	}
	if k.Mod.Contains(tea.ModSuper) {
		mod |= 0x0400
	}
	if c, ok := runSDLKeys[k.Code]; ok {
		return c, mod
	}
	if k.Code > ' ' && k.Code < 0x110000 && unicode.IsPrint(k.Code) {
		return uint32(unicode.ToLower(k.Code)), mod
	}
	return 0, mod
}

// runSendKey sends a key press (and its text) or a release to the program.
func (m *Model) runSendKey(k tea.Key, down bool) {
	v := m.run.view
	code, mod := runSDLKey(k)
	if code != 0 {
		ud := "u"
		if down {
			ud = "d"
		}
		v.send("k %s %d %d", ud, code, mod)
	}
	if down && k.Text != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
		v.send("t %s", strings.ReplaceAll(k.Text, "\n", ""))
	}
}

// ---- the mouse -----------------------------------------------------------------------

// runPicXY is screen cell x, y as a pixel in the program's window; ok is false off the picture.
func (m *Model) runPicXY(x, y int) (float64, float64, bool) {
	r := m.run
	v := r.view
	if v == nil || v.cols == 0 || v.w == 0 {
		return 0, 0, false
	}
	x0, y0 := m.runPicAt()
	fx := (float64(x-x0) + 0.5) * float64(v.w) / float64(v.cols)
	fy := (float64(y-y0) + 0.5) * float64(v.h) / float64(v.rows)
	ok := x >= x0 && x < x0+v.cols && y >= y0 && y < y0+v.rows
	return fx, fy, ok
}

// runPicAt is the picture's top-left cell on the screen: in the middle of the box.
func (m *Model) runPicAt() (int, int) {
	r := m.run
	v := r.view
	return r.x + 1 + (r.w-2-v.cols)/2, r.y + 1 + (r.h-2-v.rows)/2
}

func runButton(b tea.MouseButton) int {
	switch b {
	case tea.MouseLeft:
		return 1
	case tea.MouseMiddle:
		return 2
	case tea.MouseRight:
		return 3
	}
	return 0
}

// runViewPress: a mouse button down on the picture.
func (m *Model) runViewPress(ms tea.Mouse) {
	if fx, fy, ok := m.runPicXY(ms.X, ms.Y); ok {
		if b := runButton(ms.Button); b > 0 {
			m.run.view.send("m %.1f %.1f", fx, fy)
			m.run.view.send("b d %d %.1f %.1f", b, fx, fy)
			m.run.view.down = b
		}
	}
}

func (m *Model) runViewRelease(ms tea.Mouse) bool {
	r := m.run
	if r == nil || r.view == nil || r.view.down == 0 {
		return false
	}
	fx, fy, _ := m.runPicXY(ms.X, ms.Y)
	r.view.send("b u %d %.1f %.1f", r.view.down, fx, fy)
	r.view.down = 0
	return true
}

func (m *Model) runViewMotion(ms tea.Mouse) bool {
	r := m.run
	if r == nil || r.view == nil || !r.inside || !(r.focus || r.view.down != 0) {
		return false
	}
	fx, fy, ok := m.runPicXY(ms.X, ms.Y)
	if !ok && r.view.down == 0 {
		return false
	}
	r.view.send("m %.1f %.1f", fx, fy)
	return true
}

func (m *Model) runViewWheel(ms tea.Mouse, up bool) bool {
	r := m.run
	if r == nil || r.view == nil || !r.inside {
		return false
	}
	fx, fy, ok := m.runPicXY(ms.X, ms.Y)
	if !ok {
		return false
	}
	d := -1
	if up {
		d = 1
	}
	r.view.send("w %d %.1f %.1f", d, fx, fy)
	return true
}

// runTidyOld removes what an sy that is gone (it crashed, its window was
// closed) left in /dev/shm and the runtime folder.
func runTidyOld() {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	old, _ := filepath.Glob("/dev/shm/sy-run-*")
	more, _ := filepath.Glob(filepath.Join(dir, "sy-run-*.in"))
	for _, p := range append(old, more...) {
		f := strings.Split(strings.TrimPrefix(filepath.Base(p), "sy-run-"), "-")
		if len(f) > 0 && f[0] == "f" && len(f) > 1 {
			f = f[1:] // sy-run-f-PID-N: a picture for kitty
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid == os.Getpid() {
			continue
		}
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			os.Remove(p)
		}
	}
}
