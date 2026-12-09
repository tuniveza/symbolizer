package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
)

// run_hypr.go — a program in its own window, put over sy where the box is
// (run_window.go). Hyprland floats it (a rule for the app id sy-run, set
// with SDL_APP_ID) without taking the keys from sy, and sy moves and sizes
// it to cover the box's inside whenever the box moves.
//
// Where a cell is on the screen: kitty's window (hyprctl clients), less the
// space round kitty's grid, which kitty shares out evenly on both sides
// (placement_strategy center, kitty's default).

const runClass = "sy-run"

type runHypr struct {
	found  string // the window's address, once it has shown
	placed [4]int // where it was put last (x, y, w, h in Hyprland's pixels)
	tries  int
	moved  time.Time // the last move while the box is dragged
}

type runHyprTickMsg struct{ gen int }

func runHyprTick(gen int) tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return runHyprTickMsg{gen: gen} })
}

func runHyprOn() bool { return os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" }

type hyprClient struct {
	Address string `json:"address"`
	Pid     int    `json:"pid"`
	Class   string `json:"class"`
	At      [2]int `json:"at"`
	Size    [2]int `json:"size"`
	Monitor int    `json:"monitor"`
}

type hyprMonitor struct {
	ID    int     `json:"id"`
	Scale float64 `json:"scale"`
}

func hyprJSON(what string, out any) error {
	b, err := exec.Command("hyprctl", what, "-j").Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func hyprEval(lua string) {
	_ = exec.Command("hyprctl", "eval", lua).Run()
}

// runBodyPx is the box's inside in Hyprland's (logical) pixels.
func (m *Model) runBodyPx() ([4]int, bool) {
	var clients []hyprClient
	var mons []hyprMonitor
	if hyprJSON("clients", &clients) != nil || hyprJSON("monitors", &mons) != nil {
		return [4]int{}, false
	}
	kpid, _ := strconv.Atoi(os.Getenv("KITTY_PID"))
	var me *hyprClient
	for i := range clients {
		if clients[i].Pid == kpid && kpid != 0 {
			me = &clients[i]
			break
		}
	}
	if me == nil {
		return [4]int{}, false
	}
	scale := 1.0
	for _, mo := range mons {
		if mo.ID == me.Monitor && mo.Scale > 0 {
			scale = mo.Scale
		}
	}
	cw, ch := readCell() // kitty's cells, in real pixels
	runGeo = runKittyGeo{at: me.At, scale: scale, cw: cw, ch: ch, ok: true}
	// kitty shares the spare width out evenly on both sides; the spare height
	// partly goes to its tab bar, so the top is guessed to be as wide as the
	// left, until the mouse has told sy better (runCalibrate)
	gx := (float64(me.Size[0])*scale - float64(m.width*cw)) / 2
	gy := gx
	gx, gy = runCal.x.or(gx), runCal.y.or(gy)
	ox := float64(me.At[0]) + gx/scale
	oy := float64(me.At[1]) + gy/scale
	r := m.run
	px := func(cells, size int) float64 { return float64(cells*size) / scale }
	return [4]int{
		int(math.Round(ox + px(r.x+1, cw))), int(math.Round(oy + px(r.y+1, ch))),
		int(math.Round(px(r.w-2, cw))), int(math.Round(px(r.h-2, ch))),
	}, true
}

// runHyprRule: the program's window opens floating, over the box, and sy keeps the keys.
func (m *Model) runHyprRule() {
	if !runHyprOn() {
		return
	}
	at, ok := m.runBodyPx()
	place := ""
	if ok {
		place = fmt.Sprintf(`, size = "%d %d", move = "%d %d"`, at[2], at[3], at[0], at[1])
	}
	hyprEval(fmt.Sprintf(`hl.window_rule({ name = "sy-run", match = { class = "^%s$" }, float = true, no_initial_focus = true%s })`, runClass, place))
	m.run.hypr = runHypr{}
}

// runHyprFind is a tick: the program's window is looked for until it shows, then put over the box.
func (m *Model) runHyprFind(msg runHyprTickMsg) tea.Cmd {
	r := m.run
	if r == nil || msg.gen != r.gen || r.state != "running" || r.inside || !runHyprOn() {
		return nil
	}
	if r.hypr.found != "" {
		return nil
	}
	var clients []hyprClient
	if hyprJSON("clients", &clients) == nil && r.cmd != nil && r.cmd.Process != nil {
		for _, c := range clients {
			if c.Pid == r.cmd.Process.Pid || c.Class == runClass {
				r.hypr.found = c.Address
				m.runHyprPlace(true)
				return nil
			}
		}
	}
	r.hypr.tries++
	if r.hypr.tries > 80 { // 20 seconds: it has no window (or not a Wayland one sy can find)
		return nil
	}
	return runHyprTick(msg.gen)
}

// runHyprPlace moves the program's window over the box (after the box moved or resized).
func (m *Model) runHyprPlace(force bool) {
	r := m.run
	if r == nil || r.inside || r.hypr.found == "" || !runHyprOn() {
		return
	}
	at, ok := m.runBodyPx()
	if !ok || (!force && at == r.hypr.placed) {
		return
	}
	w := "address:" + r.hypr.found
	if force || at[2] != r.hypr.placed[2] || at[3] != r.hypr.placed[3] {
		hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.resize({ x = %d, y = %d, exact = true, window = %q }))`, at[2], at[3], w))
	}
	hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.move({ x = %d, y = %d, window = %q }))`, at[0], at[1], w))
	r.hypr.placed = at
}

// ---- where kitty's grid starts, learnt from the mouse --------------------------------

// runKittyGeo is sy's kitty window, as runBodyPx found it last.
type runKittyGeo struct {
	at     [2]int
	scale  float64
	cw, ch int
	ok     bool
}

var runGeo runKittyGeo

// runBound is what is known of where the grid starts on one side, in real
// pixels from the window's edge: somewhere in [lo, hi].
type runBound struct {
	lo, hi float64
	n      int
}

func (b runBound) or(guess float64) float64 {
	if b.n == 0 {
		return guess
	}
	return (b.lo + b.hi) / 2
}

// take narrows the bound with one look: the grid starts in [lo, hi].
func (b *runBound) take(lo, hi float64) {
	if b.n == 0 || lo > b.hi || hi < b.lo { // the first look, or one that disagrees: start again from it
		b.lo, b.hi, b.n = lo, hi, 1
		return
	}
	b.lo, b.hi, b.n = max(b.lo, lo), min(b.hi, hi), b.n+1
}

var runCal struct {
	x, y runBound
	last time.Time
}

// runCalibrate: the mouse is on cell cx, cy now. Where Hyprland says the
// pointer is tells sy more about where kitty's grid starts, and the program's
// window moves to match. Asked at most three times a second, and only while
// a program has its own window.
func (m *Model) runCalibrate(cx, cy int, now bool) {
	r := m.run
	if r == nil || r.inside || r.state != "running" || !runHyprOn() || !runGeo.ok {
		return
	}
	if !now && (time.Since(runCal.last) < 300*time.Millisecond || runCal.x.hi-runCal.x.lo < 2 && runCal.y.hi-runCal.y.lo < 2 && runCal.x.n > 0 && runCal.y.n > 0) {
		return
	}
	runCal.last = time.Now()
	var pos struct{ X, Y float64 }
	b, err := exec.Command("hyprctl", "cursorpos", "-j").Output()
	if err != nil || json.Unmarshal(b, &pos) != nil {
		return
	}
	g := runGeo
	px := (pos.X - float64(g.at[0])) * g.scale // real pixels from the window's left edge
	py := (pos.Y - float64(g.at[1])) * g.scale
	// the pointer is inside cell cx: grid start + cx*cw <= px < grid start + (cx+1)*cw
	runCal.x.take(px-float64((cx+1)*g.cw), px-float64(cx*g.cw))
	runCal.y.take(py-float64((cy+1)*g.ch), py-float64(cy*g.ch))
	m.runHyprPlace(false)
}
