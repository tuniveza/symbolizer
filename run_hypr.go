package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
)

// run_hypr.go — a program in its own window (run_window.go). Hyprland floats
// it (a rule for the app id sy-run, set with SDL_APP_ID) in the middle of
// the screen, with the keys, over sy even when sy fills the screen (owner
// asked, 11 Dec 2026: "focus is on it and the size of it is centered and
// sane; the window can easily be controlled and resized").
//
// Once it shows, a window too big for the screen is made to fit (85% of it at
// most, its shape kept) and put back in the middle. Then it is the user's:
// Super + left drag moves it, Super + right drag or its edge resizes it, and
// sy no longer moves it. When it closes, the keys come back to sy.

const runClass = "sy-run"

type runHypr struct {
	found string // the window's address, once it has shown
	tries int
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
	ID     int     `json:"id"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Scale  float64 `json:"scale"`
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

// runHyprRule: the program's window opens floating, in the middle, with the keys.
func (m *Model) runHyprRule() {
	if !runHyprOn() {
		return
	}
	// the rule older sy versions added (sized over the box, without the keys) stays in Hyprland until it reloads: off
	hyprEval(fmt.Sprintf(`hl.window_rule({ name = "sy-run", enabled = false, match = { class = "^%s$" } })`, runClass))
	hyprEval(fmt.Sprintf(`hl.window_rule({ name = "sy-run-middle", match = { class = "^%s$" }, float = true, center = true, no_initial_focus = false })`, runClass))
	m.run.hypr = runHypr{}
}

// runHyprFind is a tick: the program's window is looked for until it shows, then made to fit.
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
				runHyprFit(c)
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

// runHyprFit: a window bigger than 85% of its screen is shrunk to that, its
// shape kept, and put in the middle again.
func runHyprFit(c hyprClient) {
	var mons []hyprMonitor
	if hyprJSON("monitors", &mons) != nil {
		return
	}
	for _, mo := range mons {
		if mo.ID != c.Monitor || mo.Scale <= 0 {
			continue
		}
		w, h, ok := runSaneSize(c.Size[0], c.Size[1], float64(mo.Width)/mo.Scale, float64(mo.Height)/mo.Scale)
		if !ok {
			return
		}
		win := "address:" + c.Address
		hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.resize({ x = %d, y = %d, exact = true, window = %q }))`, w, h, win))
		hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.center({ window = %q }))`, win))
	}
}

// runSaneSize: the size a w × h window should have on a screen sw × sh (in
// Hyprland's pixels), and whether that is a change: at most 85% of the screen
// each way, its shape kept.
func runSaneSize(w, h int, sw, sh float64) (int, int, bool) {
	if w <= 0 || h <= 0 {
		return w, h, false
	}
	k := math.Min(1, math.Min(sw*0.85/float64(w), sh*0.85/float64(h)))
	if k >= 1 {
		return w, h, false
	}
	return int(math.Round(float64(w) * k)), int(math.Round(float64(h) * k)), true
}
