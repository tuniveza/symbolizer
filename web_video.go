package main

// ---- Web mode's video window: mpv, floating over sy ---------------------------------------------
//
// A video link (YouTube and the other sites yt-dlp knows, or a video file)
// plays in mpv, in a small window that floats over the bottom right corner
// of sy's own window (Hyprland: a rule for the app id sy-video). The keys
// stay in sy, which drives mpv through its control socket:
//
//	Alt+P pause / play · Alt+, Alt+. 10 s back / on · Alt+- Alt+= quieter / louder
//	Alt+F full screen · Alt+X stop
//
// In the video window mpv's own keys work too (Space, ← →, F, Q). Its
// options: on top, at most 1080p, Emberistal colours for its words and bar.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
)

const videoClass = "sy-video"

type webVideo struct {
	cmd   *exec.Cmd
	sock  string
	title string
	addr  string
	gen   int
	found bool
	tries int
	sy    hyprClient // sy's own window when it started (Hyprland)
}

type webVideoEndedMsg struct{ gen int }
type webVideoTickMsg struct{ gen int }

var webVideoGen int

// videoArgs are mpv's options for the video window.
func videoArgs(addr, title, sock string) []string {
	return []string{
		"--wayland-app-id=" + videoClass,
		"--x11-name=" + videoClass,
		"--title=▶ " + title + " — sy",
		"--force-window=immediate",
		"--keep-open=no",
		"--idle=no",
		"--ontop",
		"--autofit=40%x40%",
		"--geometry=-32-48",
		"--input-ipc-server=" + sock,
		"--ytdl-format=bestvideo[height<=?1080]+bestaudio/best",
		"--background-color=#161616",
		"--osd-font=Agave Nerd Font",
		"--osd-font-size=30",
		"--osd-color=#ffb400",
		"--osd-border-color=#161616",
		"--osd-shadow-offset=0",
		"--osd-bar-h=2",
		"--osd-level=1",
		"--osd-duration=1400",
		"--sub-color=#fff0d6",
		"--sub-border-color=#161616",
		"--cursor-autohide=900",
		"--save-position-on-quit=no",
		"--really-quiet",
		"--", addr,
	}
}

// webPlay plays addr in the video window (one at a time: a new one replaces it).
func (m *Model) webPlay(addr, title string) tea.Cmd {
	w := m.wb()
	if _, err := exec.LookPath("mpv"); err != nil {
		m.sayErr("Videos play with mpv, which is not installed (pacman -S mpv yt-dlp).")
		return nil
	}
	m.webStopVideo()
	if title == "" {
		title = hostOf(addr)
	}
	webVideoGen++
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	v := &webVideo{title: title, addr: addr, gen: webVideoGen, sock: filepath.Join(dir, fmt.Sprintf("sy-video-%d.sock", os.Getpid()))}
	_ = os.Remove(v.sock)
	if runHyprOn() {
		var me hyprClient
		if hyprJSON("activewindow", &me) == nil {
			v.sy = me
		}
		// floating, on top of sy, the keys left with sy
		hyprEval(fmt.Sprintf(`hl.window_rule({ name = "sy-video", match = { class = "^%s$" }, float = true, no_initial_focus = true, pin = false })`, videoClass))
	}
	cmd := exec.Command("mpv", videoArgs(addr, title, v.sock)...)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		m.sayErr("Could not start mpv: " + err.Error())
		return nil
	}
	v.cmd = cmd
	w.video = v
	gen := v.gen
	m.say("▶ " + title + "  ·  Alt+P pause · Alt+, Alt+. seek · Alt+- Alt+= volume · Alt+F full screen · Alt+X stop")
	wait := func() tea.Msg {
		_ = cmd.Wait()
		return webVideoEndedMsg{gen: gen}
	}
	return tea.Batch(wait, webVideoTick(gen))
}

func webVideoTick(gen int) tea.Cmd {
	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return webVideoTickMsg{gen: gen} })
}

// webVideoFind is a tick: once mpv's window shows, it is put over the bottom
// right corner of sy's window, 40% of its width, 16:9.
func (m *Model) webVideoFind(msg webVideoTickMsg) tea.Cmd {
	w := m.web
	if w == nil || w.video == nil || w.video.gen != msg.gen || w.video.found || !runHyprOn() {
		return nil
	}
	v := w.video
	var clients []hyprClient
	if hyprJSON("clients", &clients) == nil {
		for _, c := range clients {
			if c.Class == videoClass || v.cmd != nil && v.cmd.Process != nil && c.Pid == v.cmd.Process.Pid {
				v.found = true
				if v.sy.Size[0] > 0 {
					x, y, vw, vh := videoPlace(v.sy)
					win := "address:" + c.Address
					hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.resize({ x = %d, y = %d, exact = true, window = %q }))`, vw, vh, win))
					hyprEval(fmt.Sprintf(`hl.dispatch(hl.dsp.window.move({ x = %d, y = %d, exact = true, window = %q }))`, x, y, win))
				}
				return nil
			}
		}
	}
	v.tries++
	if v.tries > 100 { // 30 seconds: yt-dlp may be slow, but not this slow
		return nil
	}
	return webVideoTick(msg.gen)
}

// videoPlace: where the video window goes over sy's window: its bottom right corner.
func videoPlace(sy hyprClient) (x, y, w, h int) {
	w = max(320, sy.Size[0]*2/5)
	h = w * 9 / 16
	if h > sy.Size[1]*3/5 {
		h = max(180, sy.Size[1]*3/5)
		w = h * 16 / 9
	}
	x = sy.At[0] + sy.Size[0] - w - 24
	y = sy.At[1] + sy.Size[1] - h - 56 // above sy's bottom bars
	return
}

func (m *Model) webVideoEnded(msg webVideoEndedMsg) tea.Cmd {
	if m.web != nil && m.web.video != nil && m.web.video.gen == msg.gen {
		_ = os.Remove(m.web.video.sock)
		m.web.video = nil
		if m.inWeb() {
			m.say("The video ended.")
		}
	}
	return nil
}

// webStopVideo closes the video window.
func (m *Model) webStopVideo() {
	if m.web == nil || m.web.video == nil {
		return
	}
	v := m.web.video
	m.web.video = nil
	if v.cmd != nil && v.cmd.Process != nil {
		_ = v.cmd.Process.Kill()
	}
	_ = os.Remove(v.sock)
}

// mpvSend gives mpv a command through its socket.
func mpvSend(sock string, args ...any) error {
	c, err := net.DialTimeout("unix", sock, 300*time.Millisecond)
	if err != nil {
		return err
	}
	defer c.Close()
	b, _ := json.Marshal(map[string]any{"command": args})
	_ = c.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
	_, err = c.Write(append(b, '\n'))
	return err
}

// webVideoKey: the video's keys, while one plays.
func (m *Model) webVideoKey(name string) (tea.Cmd, bool) {
	w := m.web
	if w == nil || w.video == nil {
		return nil, false
	}
	v := w.video
	var args []any
	said := ""
	switch name {
	case "alt+p":
		args, said = []any{"cycle", "pause"}, "Pause / play."
	case "alt+,":
		args, said = []any{"seek", -10}, "10 seconds back."
	case "alt+.":
		args, said = []any{"seek", 10}, "10 seconds on."
	case "alt+-":
		args, said = []any{"add", "volume", -5}, "Quieter."
	case "alt+=", "alt++":
		args, said = []any{"add", "volume", 5}, "Louder."
	case "alt+f":
		args, said = []any{"cycle", "fullscreen"}, "Full screen on / off."
	case "alt+x":
		m.webStopVideo()
		m.say("Stopped the video.")
		return nil, true
	default:
		return nil, false
	}
	if err := mpvSend(v.sock, args...); err != nil {
		m.sayErr("The video window is still starting (or has closed).")
		return nil, true
	}
	m.say("▶ " + v.title + ": " + said)
	return nil, true
}
