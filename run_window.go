package main

import (
	"bufio"
	"crypto/sha256"
	_ "embed"
	hexenc "encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

// run_window.go — your program in a window in sy (owner asked, 9 Dec 2026:
// "a compiled program opens in sy in a hoverable controllable window", then
// "can we have both but get to pick with some toggle").
//
//	F5         build the project of the file open and run it in the window
//	AltGr+B    the same as F5 (owner asked, 10 Dec 2026)
//	           (again: build it and run it again)
//	Shift+F5   stop it and close the window
//	F6         switch: inside sy ⇄ its own window (the program starts again)
//	Alt+Esc    the keys come back to the code (so does a click outside)
//	Esc        while the code has the keys: stop the build or the program (its
//	           window goes, the box stays with what they wrote); Esc again
//	           closes the box (owner asked, 11 Dec 2026). While the program
//	           has the keys, Esc is the program's.
//
// Inside sy: the program has no window of its own (SDL's offscreen driver and
// runshim/sy_view.c); its pictures are drawn in a box over the code, and a
// click in the box gives the program the keys and the mouse (run_view.go).
// Own window: the program's real window floats over sy
// (Hyprland, run_hypr.go): in the middle of the screen, with the keys. Inside
// sy, the box's title bar moves it, its corner ◢ resizes it, and its buttons
// run again, switch and stop (run_box.go).
//
// A project is the nearest folder above the file with make.sh (built with
// "./make.sh build", then run with "./make.sh": the setup sy's new projects
// get for each language) or a Makefile (built with "make"; the program is the
// Makefile's TARGET).

type runWin struct {
	inside     bool // inside sy (else in its own window)
	x, y, w, h int  // the box on the screen, in cells, frame and all
	focus      bool // inside sy: the program has the keys

	gen       int // which run the messages belong to
	dir, name string
	bin       string
	state     string // building, running, ended, failed
	why       string // a line saying how it ended
	log       *runLog
	cmd       *exec.Cmd
	build     *exec.Cmd // the build, while it runs
	started   time.Time

	view *runView // inside sy: the pictures (run_view.go)
	hypr runHypr  // own window: where it is put (run_hypr.go)

	panelH         int    // the build panel's height, once dragged (0: a third of the text area)
	drag           string // "move" or "size", while the mouse holds the title or the corner; "panel" while it holds the panel's bar
	dragDX, dragDY int
	hits           []readHit // the title bar's buttons, drawn last
}

type runBuiltMsg struct {
	gen int
	err error
}

type runEndedMsg struct {
	gen int
	err error
}

// runNow is the running program, for sy's quit (main.go) to stop it too.
var runNow struct {
	sync.Mutex
	pid  int
	tidy func()
}

// runQuit: sy is closing: the program goes with it.
func runQuit() {
	runNow.Lock()
	defer runNow.Unlock()
	if runNow.pid > 0 {
		_ = syscall.Kill(-runNow.pid, syscall.SIGTERM)
	}
	if runNow.tidy != nil {
		runNow.tidy()
	}
}

// ---- output, kept --------------------------------------------------------------------

// runLog keeps the last lines the build and the program wrote.
type runLog struct {
	mu    sync.Mutex
	lines []string
	part  string
}

func (l *runLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.part + strings.ReplaceAll(string(b), "\r\n", "\n")
	parts := strings.Split(s, "\n")
	l.part = parts[len(parts)-1]
	for _, p := range parts[:len(parts)-1] {
		l.lines = append(l.lines, runClean(p))
	}
	if len(l.lines) > 400 {
		l.lines = l.lines[len(l.lines)-400:]
	}
	return len(b), nil
}

func (l *runLog) say(s string) { fmt.Fprintln(l, s) }

// tail is the last n lines.
func (l *runLog) tail(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := l.lines
	if l.part != "" {
		all = append(all[:len(all):len(all)], runClean(l.part))
	}
	return all[max(0, len(all)-n):]
}

var runEsc = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)`)

// runClean takes the colours and other terminal codes out of a line of output.
func runClean(s string) string {
	s = runEsc.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s)
	return s
}

// ---- the project ---------------------------------------------------------------------

// runProject is the folder above path with make.sh or a Makefile, and the program's name.
func runProject(path string) (dir, name string, ok bool) {
	if path == "" {
		return "", "", false
	}
	home, _ := os.UserHomeDir()
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		_, e1 := os.Stat(filepath.Join(d, "make.sh"))
		_, e2 := os.Stat(filepath.Join(d, "Makefile"))
		if e1 == nil || e2 == nil {
			return d, runTarget(d), true
		}
		if d == home || d == "/" || d == filepath.Dir(d) {
			return "", "", false
		}
	}
}

var runTargetRe = regexp.MustCompile(`(?m)^\s*TARGET\s*[:?]?=\s*([^\s#]+)`)

// runTarget is the Makefile's TARGET, or the folder's name.
func runTarget(dir string) string {
	if b, err := os.ReadFile(filepath.Join(dir, "Makefile")); err == nil {
		if m := runTargetRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return filepath.Base(dir)
}

// runIsExec: path is a file that can be run.
func runIsExec(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

// runBinary is the program a build made: ./name (make.sh makes that link), or in build/.
func runBinary(dir, name string) string {
	for _, p := range []string{filepath.Join(dir, name), filepath.Join(dir, "build", "debug", name), filepath.Join(dir, "build", name)} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// ---- keys ----------------------------------------------------------------------------

// runKey takes F5 (or AltGr+B), Shift+F5 and F6 (in Text mode), and every key while the program has them.
func (m *Model) runKey(k tea.Key) (tea.Cmd, bool) {
	name := keyName(k)
	if m.altGr.down && k.Code == 'b' && k.Mod == 0 || k.Text == "“" && !m.inBrick() {
		name = "altgr+b" // AltGr+B (it types “ on a UK keyboard) builds and runs, like F5
	}
	switch name {
	case "f5", "altgr+b":
		return m.runStart(), true
	case "shift+f5":
		if m.run == nil {
			return nil, false
		}
		m.runClose()
		return nil, true
	case "f6":
		if m.run == nil {
			return nil, false
		}
		return m.runSwitch(), true
	}
	r := m.run
	if name == "esc" && r != nil && !(r.focus && r.inside) {
		if r.state == "running" || r.state == "building" {
			return m.runEscStop(), true
		}
		m.runClose() // what the build and the program wrote: the panel goes
		return nil, true
	}
	if r == nil || !r.focus || !r.inside {
		return nil, false
	}
	if name == "alt+esc" {
		r.focus = false
		m.say("The keys are back in the code. A click in the window gives them to " + r.name + " again.")
		return nil, true
	}
	m.runSendKey(k, true) // run_view.go
	return nil, true
}

// runEscStop stops the build or the program (Esc, the ■ and ✕ buttons); the panel stays.
func (m *Model) runEscStop() tea.Cmd {
	r := m.run
	if r == nil || (r.state != "running" && r.state != "building") {
		return nil
	}
	what := map[bool]string{true: "The build of " + r.name, false: r.name}[r.state == "building"]
	m.runStop()
	m.say(what + " stopped. Esc again closes the build panel · F5 builds and runs it again.")
	return nil
}

func (m *Model) runRelease(k tea.Key) bool {
	r := m.run
	if r == nil || !r.focus || !r.inside {
		return false
	}
	m.runSendKey(k, false)
	return true
}

// ---- start, stop, switch -------------------------------------------------------------

func (m *Model) runEnsure() *runWin {
	if m.run == nil {
		r := &runWin{inside: loadSettings()["run-inside"] != "no", log: &runLog{}}
		r.panelH, _ = strconv.Atoi(loadSettings()["run-panel"])
		r.w = max(40, m.width*45/100)
		r.h = max(12, m.textHeight()*60/100)
		if v := strings.Fields(loadSettings()["run-box"]); len(v) == 4 {
			r.x, _ = strconv.Atoi(v[0])
			r.y, _ = strconv.Atoi(v[1])
			r.w, _ = strconv.Atoi(v[2])
			r.h, _ = strconv.Atoi(v[3])
		} else {
			r.x, r.y = m.width-r.w-1, textTop+1
		}
		m.run = r
	}
	m.runFit()
	return m.run
}

// runFit keeps the box on the screen, below the tab bar and above the info line.
func (m *Model) runFit() {
	r := m.run
	top, bottom := textTop, textTop+m.textHeight()
	r.w = max(24, min(r.w, m.width))
	r.h = max(8, min(r.h, bottom-top))
	r.x = max(0, min(r.x, m.width-r.w))
	r.y = max(top, min(r.y, bottom-r.h))
}

// runStart builds the project and runs it (F5).
func (m *Model) runStart() tea.Cmd {
	dir, name, ok := runProject(m.buf.Path)
	if !ok {
		m.sayErr("F5 runs a project with make.sh or a Makefile. Open one of its files first.")
		return nil
	}
	r := m.runEnsure()
	m.runStop()
	r.gen++
	r.dir, r.name, r.bin = dir, name, ""
	r.state, r.why = "building", ""
	r.log = &runLog{}
	gen, log := r.gen, r.log
	build := exec.Command("make")
	if _, err := os.Stat(filepath.Join(dir, "make.sh")); err == nil {
		build = exec.Command("./make.sh", "build")
	}
	build.Dir = dir
	build.Stdout, build.Stderr = log, log
	build.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	log.say("$ " + strings.Join(build.Args, " ") + "    (in " + shortPath(dir) + ")")
	if err := build.Start(); err != nil {
		return func() tea.Msg { return runBuiltMsg{gen: gen, err: err} }
	}
	r.build = build // started here, so Esc, Shift+F5 and F5 again can stop it
	m.say("Building " + name + "…")
	return func() tea.Msg {
		err := build.Wait()
		return runBuiltMsg{gen: gen, err: err}
	}
}

// runBuilt starts the program once it is built.
func (m *Model) runBuilt(msg runBuiltMsg) tea.Cmd {
	r := m.run
	if r == nil || msg.gen != r.gen || r.state != "building" {
		return nil
	}
	r.build = nil
	if msg.err != nil {
		r.state, r.why = "failed", "The build failed: "+msg.err.Error()
		m.sayErr(r.name + " did not build. The build panel shows why. F5 tries again.")
		return nil
	}
	r.bin = runBinary(r.dir, r.name)
	if sh := filepath.Join(r.dir, "make.sh"); runIsExec(sh) {
		r.bin = sh // the project's own way to run, for its language: ./make.sh (it builds only what changed, then starts the program)
	}
	if r.bin == "" {
		r.state, r.why = "failed", "Built, but no program called "+r.name+" was found."
		m.sayErr(r.why)
		return nil
	}
	return m.runLaunch()
}

// runLaunch starts the built program, inside sy or in its own window.
func (m *Model) runLaunch() tea.Cmd {
	r := m.run
	r.gen++
	gen := r.gen
	cmd := exec.Command(r.bin)
	cmd.Dir = r.dir
	cmd.Stdout, cmd.Stderr = r.log, r.log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM} // its own group: stopped as one; and if sy dies, it goes too
	env := os.Environ()
	var tick tea.Cmd
	if r.inside {
		v, err := runViewStart(gen) // run_view.go
		if err != nil {
			r.log.say("sy: inside sy needs a C compiler for its hook (" + err.Error() + "); it opens in its own window instead.")
			r.inside = false
		} else {
			r.view = v
			env = append(env, v.env()...)
			tick = runViewTick(gen)
		}
	}
	if !r.inside {
		env = append(env, "SDL_APP_ID="+runClass)
		m.runHyprRule() // run_hypr.go: it opens floating, over the box
		tick = runHyprTick(gen)
	}
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		r.state, r.why = "failed", "It would not start: "+err.Error()
		m.sayErr(r.why)
		m.runTidy()
		return nil
	}
	r.cmd, r.state, r.started, r.focus = cmd, "running", time.Now(), false
	where := "inside sy"
	if !r.inside {
		where = "in its own window"
	}
	r.log.say("sy: " + r.name + " started " + where)
	runNow.Lock()
	runNow.pid = cmd.Process.Pid
	runNow.tidy = r.view.tidy
	runNow.Unlock()
	if r.inside {
		m.say(r.name + " is running " + where + ". Click in it to give it the keys · F5 build and run again · F6 switch · Shift+F5 stop.")
	} else {
		m.say(r.name + " is running in its own window, with the keys. Super + drag moves it, its edge resizes it · a click on sy, then Esc, stops it.")
	}
	return tea.Batch(tick, func() tea.Msg {
		err := cmd.Wait()
		return runEndedMsg{gen: gen, err: err}
	})
}

// runEnded: the program stopped by itself (or was stopped).
func (m *Model) runEnded(msg runEndedMsg) tea.Cmd {
	r := m.run
	if r == nil || msg.gen != r.gen || r.state != "running" {
		return nil
	}
	r.state, r.focus, r.cmd = "ended", false, nil
	r.why = r.name + " ended."
	if msg.err != nil {
		r.why = r.name + " ended: " + msg.err.Error()
	}
	r.log.say("sy: " + r.why)
	runNow.Lock()
	runNow.pid = 0
	runNow.Unlock()
	m.runTidy()
	m.say(r.why + " F5 builds and runs it again · Esc closes the build panel.")
	return nil
}

// runStop stops the program, if it runs.
func (m *Model) runStop() {
	r := m.run
	if r == nil {
		return
	}
	for _, c := range []*exec.Cmd{r.cmd, r.build} { // the program, or the build (make and the compilers it started)
		if c != nil && c.Process != nil {
			_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
			p := c.Process
			go func() { // one that ignores the polite stop is stopped after a second
				time.Sleep(time.Second)
				_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
			}()
		}
	}
	r.cmd, r.build, r.focus = nil, nil, false
	if r.state == "running" || r.state == "building" {
		r.state = "ended"
		r.why = r.name + " was stopped."
	}
	r.gen++ // what the old run still sends is not for this one
	runNow.Lock()
	runNow.pid = 0
	runNow.Unlock()
	m.runTidy()
}

// runTidy lets go of what showing it took: the pictures, kitty's copy, the FIFO.
func (m *Model) runTidy() {
	r := m.run
	if r == nil {
		return
	}
	if r.view != nil {
		if id := r.view.imgID; id != 0 && syProgram != nil {
			go syProgram.Send(runRawMsg(readForget(id)))
		}
		r.view.tidy()
		r.view = nil
	}
	r.hypr.found = ""
}

// runRawMsg is something to write to the terminal (kitty pictures).
type runRawMsg string

// runClose stops the program and closes the window (Shift+F5, ✕).
func (m *Model) runClose() {
	if m.run == nil {
		return
	}
	name := m.run.name
	m.runStop()
	m.runSaveBox()
	m.run = nil
	m.say("The build panel for " + name + " closed. F5 builds and runs it again.")
}

// runSwitch: inside sy ⇄ its own window (F6). A running program starts again.
func (m *Model) runSwitch() tea.Cmd {
	r := m.run
	r.inside = !r.inside
	v := "yes"
	if !r.inside {
		v = "no"
	}
	saveSetting("run-inside", v)
	where := map[bool]string{true: "inside sy", false: "in its own window"}[r.inside]
	if r.bin == "" || r.state == "building" {
		m.say("The program will open " + where + ".")
		return nil
	}
	m.runStop()
	return m.runLaunch()
}

func (m *Model) runSaveBox() {
	if r := m.run; r != nil {
		saveSetting("run-box", fmt.Sprintf("%d %d %d %d", r.x, r.y, r.w, r.h))
	}
}

// ---- the hook, built once ------------------------------------------------------------

//go:embed runshim/sy_view.c
var runShimSrc []byte

var runShimOnce struct {
	sync.Mutex
	path string
}

// runShim is the hook library, built from runshim/sy_view.c the first time
// (and again when the source changes) into sy's cache.
func runShim() (string, error) {
	runShimOnce.Lock()
	defer runShimOnce.Unlock()
	if runShimOnce.path != "" {
		return runShimOnce.path, nil
	}
	sum := sha256.Sum256(runShimSrc)
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "symbolizer")
	out := filepath.Join(dir, "sy_view-"+hexenc.EncodeToString(sum[:6])+".so")
	if _, err := os.Stat(out); err == nil {
		runShimOnce.path = out
		return out, nil
	}
	os.MkdirAll(dir, 0o755)
	src := filepath.Join(dir, "sy_view.c")
	if err := os.WriteFile(src, runShimSrc, 0o644); err != nil {
		return "", err
	}
	cc := "cc"
	if _, err := exec.LookPath(cc); err != nil {
		cc = "clang"
	}
	tmp := out + ".tmp"
	b, err := exec.Command(cc, "-shared", "-fPIC", "-O2", "-o", tmp, src, "-ldl").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, firstLine(string(b)))
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", err
	}
	if old, _ := filepath.Glob(filepath.Join(dir, "sy_view-*.so")); len(old) > 0 {
		for _, o := range old {
			if o != out {
				os.Remove(o) // a hook from an older sy
			}
		}
	}
	runShimOnce.path = out
	return out, nil
}

func firstLine(s string) string {
	sc := bufio.NewScanner(strings.NewReader(s))
	if sc.Scan() {
		return sc.Text()
	}
	return ""
}

var _ io.Writer = (*runLog)(nil)
