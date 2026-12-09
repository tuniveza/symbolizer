package main

import (
	"os"
	"path/filepath"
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

// The box: drawn over the code with its buttons; the title drags it, ◢ resizes it,
// ✕ closes it; it stays on the screen.
func TestRunBox(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := newTest(t, "int main() { return 0; }\n")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	r := m.runEnsure()
	r.name, r.state, r.inside = "rocket", "ended", true
	r.why = "rocket ended."
	r.log.say("hello from rocket")
	r.x, r.y, r.w, r.h = 40, 5, 70, 14
	v := ansi.Strip(m.View().Content)
	for _, w := range []string{"rocket", "inside sy", "Run again", "Own window", "✕", "◢", "hello from rocket", "int main()"} {
		if !strings.Contains(v, w) {
			t.Fatalf("missing %q:\n%s", w, v)
		}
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
	// ✕ closes it
	_ = m.View()
	for _, h := range r.hits {
		if h.act == "close" {
			click(h.x0, h.y)
		}
	}
	if m.run != nil {
		t.Fatal("✕ did not close the window")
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
