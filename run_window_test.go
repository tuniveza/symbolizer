package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRunProject(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "game")
	os.MkdirAll(filepath.Join(proj, "src"), 0o755)
	os.WriteFile(filepath.Join(proj, "Makefile"), []byte("TARGET = rocket   # the program\nUSE = sdl3\n"), 0o644)
	dir, name, ok := runProject(filepath.Join(proj, "src", "main.c"))
	if !ok || dir != proj || name != "rocket" {
		t.Fatalf("got %q %q %v", dir, name, ok)
	}
	if _, _, ok := runProject(filepath.Join(root, "loose.c")); ok {
		t.Fatal("a file with no Makefile above it found a project")
	}
	bin := filepath.Join(proj, "build", "debug", "rocket")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)
	if got := runBinary(proj, "rocket"); got != bin {
		t.Fatalf("binary %q", got)
	}
}

func TestRunSDLKey(t *testing.T) {
	for _, c := range []struct {
		k         tea.Key
		code, mod uint32
	}{
		{tea.Key{Code: tea.KeyEscape}, 0x1b, 0},
		{tea.Key{Code: tea.KeyUp}, 0x40000052, 0},
		{tea.Key{Code: 'a', Text: "a"}, 'a', 0},
		{tea.Key{Code: 'a', Text: "A", Mod: tea.ModShift}, 'a', 1},
		{tea.Key{Code: 's', Mod: tea.ModCtrl}, 's', 0x40},
		{tea.Key{Code: tea.KeySpace, Text: " "}, ' ', 0},
	} {
		if code, mod := runSDLKey(c.k); code != c.code || mod != c.mod {
			t.Errorf("%+v: %x %x, want %x %x", c.k, code, mod, c.code, c.mod)
		}
	}
}

func TestRunLog(t *testing.T) {
	l := &runLog{}
	l.Write([]byte("\x1b[31merror:\x1b[0m bad\tthing\nsecond"))
	got := l.tail(5)
	if len(got) != 2 || got[0] != "error: bad thing" || got[1] != "second" {
		t.Fatalf("%q", got)
	}
}

// The program's window: drawn over the code with its buttons; the title drags
// it, ◢ resizes it, ✕ stops the program; it stays on the screen. The build
// panel: under the code, the whole width, with what was written; its ✕ closes it.
func TestRunBox(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "int main() { return 0; }\n")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	full := m.baseTextHeight()
	r := m.runEnsure()
	r.name, r.state, r.inside = "rocket", "running", true
	r.log.say("hello from rocket")
	r.x, r.y, r.w, r.h = 40, 5, 70, 14
	v := ansi.Strip(m.View().Content)
	for _, w := range []string{"rocket", "inside sy", "Run again", "Own window", "✕", "◢", "hello from rocket", "Build · rocket", "Stop", "int main()"} {
		if !strings.Contains(v, w) {
			t.Fatalf("missing %q:\n%s", w, v)
		}
	}
	// the panel takes rows from the code, it does not cover them
	if ph := m.runPanelH(); ph < 6 || m.baseTextHeight() != full-ph {
		t.Fatalf("panel %d rows, code %d rows (was %d)", ph, m.baseTextHeight(), full)
	}
	if lines := strings.Split(v, "\n"); !strings.Contains(lines[m.runPanelTop()], "Build · rocket") {
		t.Fatalf("panel title not on row %d:\n%s", m.runPanelTop(), v)
	}
	// drag the title
	click := func(x, y int) { m.Update(tea.MouseClickMsg(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft})) }
	click(45, 5)
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: 35, Y: 8, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: 35, Y: 8, Button: tea.MouseLeft}))
	if r.x != 30 || r.y != 8 {
		t.Fatalf("moved to %d,%d, want 30,8", r.x, r.y)
	}
	// drag the corner
	_ = m.View()
	click(r.x+r.w-2, r.y+r.h-1)
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: r.x + r.w + 8, Y: r.y + r.h + 3, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: r.x + r.w + 8, Y: r.y + r.h + 3, Button: tea.MouseLeft}))
	if r.w != 80 || r.h != 18 {
		t.Fatalf("resized to %dx%d, want 80x18", r.w, r.h)
	}
	// it is kept on the screen
	r.x, r.y = 500, 500
	m.runFit()
	if r.x+r.w > m.width || r.y+r.h > textTop+m.textHeight() {
		t.Fatalf("off the screen: %d,%d %dx%d", r.x, r.y, r.w, r.h)
	}
	// the window's ✕ stops the program: the window goes, the panel stays
	clickAct := func(act string) {
		_ = m.View()
		for _, h := range r.hits {
			if h.act == act {
				click(h.x0, h.y)
				return
			}
		}
		t.Fatalf("no %q button", act)
	}
	clickAct("stop")
	if m.run == nil || r.state != "ended" || m.runFloatShown() {
		t.Fatalf("✕ on the window: run %v state %q", m.run, r.state)
	}
	if v := ansi.Strip(m.View().Content); strings.Contains(v, "◢") || !strings.Contains(v, "hello from rocket") {
		t.Fatalf("after ✕ the window should go and the panel stay:\n%s", v)
	}
	// the panel's ✕ Close closes it, and the code has its rows back
	clickAct("close")
	if m.run != nil || m.baseTextHeight() != full {
		t.Fatal("✕ Close did not close the panel")
	}
	// F6 and Shift+F5 with no window do nothing (F6 stays the Manager's)
	press(m, "f6")
	if m.run != nil {
		t.Fatal("F6 opened a window")
	}
}

// F5 on a file with no project says so, and opens nothing.
func TestRunNoProject(t *testing.T) {
	m := newTest(t, "x")
	m.buf.Path = filepath.Join(t.TempDir(), "loose.c")
	press(m, "f5")
	if m.run != nil || !strings.Contains(m.msg, "make.sh or a Makefile") {
		t.Fatalf("run %v msg %q", m.run, m.msg)
	}
}

// Esc: first the program stops (the box stays, with what it wrote), then the box closes.
// While the program inside sy has the keys, Esc is the program's.
func TestRunEsc(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "x")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	r := m.runEnsure()
	r.name, r.state, r.inside, r.focus = "rocket", "running", true, true
	r.view = &runView{} // the program has the keys: Esc goes to it
	m.runKey(tea.Key{Code: tea.KeyEscape})
	if m.run == nil || r.state != "running" {
		t.Fatal("Esc reached sy while the program had the keys")
	}
	r.view, r.focus = nil, false
	press(m, "esc")
	if m.run == nil || r.state != "ended" {
		t.Fatalf("first Esc: run %v state %q, want the box kept and the program stopped", m.run, r.state)
	}
	press(m, "esc")
	if m.run != nil {
		t.Fatal("second Esc did not close the box")
	}
	press(m, "esc") // no box: Esc is the code's again
	if m.run != nil {
		t.Fatal("Esc opened something")
	}
}

// Esc while it builds: the build stops (make and all it started); Esc again closes the box.
func TestRunEscBuild(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	proj := t.TempDir()
	os.WriteFile(filepath.Join(proj, "make.sh"), []byte("#!/bin/sh\nsleep 30\n"), 0o755)
	m := newTest(t, "x")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.buf.Path = filepath.Join(proj, "main.c")
	press(m, "f5")
	r := m.run
	if r == nil || r.state != "building" || r.build == nil {
		t.Fatalf("F5 did not start the build: %+v", r)
	}
	b := r.build
	press(m, "esc")
	if m.run == nil || r.state != "ended" || r.build != nil {
		t.Fatalf("first Esc: state %q, want the build stopped and the box kept", r.state)
	}
	if err := b.Wait(); err == nil {
		t.Fatal("the build was not stopped")
	}
	press(m, "esc")
	if m.run != nil {
		t.Fatal("second Esc did not close the box")
	}
}

// Shader files are GLSL: .vs vertex, .fs fragment, .gs geometry and so on (not F# or Forth).
func TestGLSLEndings(t *testing.T) {
	for _, f := range []string{"shader/vertex_shader.vs", "a.fs", "a.gs", "a.tcs", "a.tes", "a.vsh", "a.glsl", "a.comp", "A.FS"} {
		if h := NewHighlighter(f, "void main() {}\n"); h.Name != "GLSL" {
			t.Errorf("%s: %q, want GLSL", f, h.Name)
		}
	}
	if h := NewHighlighter("a.cs", "class A {}\n"); h.Name == "GLSL" {
		t.Error(".cs should stay C#")
	}
}

// The build panel's bar, dragged up, makes it taller; the code gives up the rows.
func TestRunPanelDrag(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "x")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	r := m.runEnsure()
	r.name, r.state = "rocket", "ended"
	_ = m.View()
	top, h := m.runPanelTop(), m.runPanelH()
	m.Update(tea.MouseClickMsg(tea.Mouse{X: 3, Y: top, Button: tea.MouseLeft}))
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: 3, Y: top - 5, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: 3, Y: top - 5, Button: tea.MouseLeft}))
	if m.runPanelH() != h+5 || m.runPanelTop() != top-5 {
		t.Fatalf("panel %d rows from row %d, want %d from %d", m.runPanelH(), m.runPanelTop(), h+5, top-5)
	}
	if loadSettings()["run-panel"] != strconv.Itoa(h+5) {
		t.Fatal("the height was not kept")
	}
	// it keeps the code 5 rows at least
	m.Update(tea.MouseClickMsg(tea.Mouse{X: 3, Y: m.runPanelTop(), Button: tea.MouseLeft}))
	m.Update(tea.MouseMotionMsg(tea.Mouse{X: 3, Y: 0, Button: tea.MouseLeft}))
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: 3, Y: 0, Button: tea.MouseLeft}))
	if m.baseTextHeight() < 5 {
		t.Fatalf("the code has %d rows", m.baseTextHeight())
	}
}

// A program's own window: too big for the screen is shrunk to 85% of it, its shape kept; a window that fits is left alone.
func TestRunSaneSize(t *testing.T) {
	if _, _, ok := runSaneSize(1280, 720, 1600, 1000); ok {
		t.Fatal("1280x720 fits a 1600x1000 screen")
	}
	w, h, ok := runSaneSize(2560, 1440, 1600, 1000)
	if !ok || w != 1360 || h != 765 {
		t.Fatalf("2560x1440 on 1600x1000: %dx%d %v, want 1360x765", w, h, ok)
	}
	w, h, ok = runSaneSize(800, 3000, 1600, 1000)
	if !ok || h != 850 || w != 227 {
		t.Fatalf("800x3000: %dx%d", w, h)
	}
}
