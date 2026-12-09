package main

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestHomeFor(t *testing.T) {
	an := t.TempDir()
	t.Setenv("SY_AN_DIR", an)
	for name, want := range map[string]string{
		"a.c": "co/c", "a.h": "co/c", "a.cpp": "co/c+", "a.rb": "co/rb", "a.py": "co/py", "a.cs": "co/cs",
		"a.lua": "co/lu", "a.ts": "co/we", "a.html": "co/we", "a.java": "co/ja", "a.kt": "co/ja",
		"a.go": "co/go", "a.rs": "co/rs", "a.sh": "co/sh", "a.odin": "co/od", "a.gleam": "co/gm", "a.hx": "co/hx",
		"a.txt": "", "a.md": "", "a.json": "", "a.yaml": "", "README": "",
	} {
		if got := homeFor(name); got != filepath.Join(an, want) {
			t.Errorf("homeFor(%q) = %q, want %q", name, got, filepath.Join(an, want))
		}
	}
}

// Naming: a plain name goes in its language folder, ./name in the start folder, text in ~/an.
func TestNamingGoesToLanguageFolder(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	an := t.TempDir()
	t.Setenv("SY_AN_DIR", an)
	start := t.TempDir()
	cases := []struct{ text, typed, want string }{
		{"#include <stdio.h>\nint main() { printf(\"hi\"); }", "hi", filepath.Join(an, "co", "c", "hi.c")},
		{"def f(x):\n    return x\n\nprint(f(1))", "game/main", filepath.Join(an, "co", "py", "game", "main.py")},
		{"just a note to myself", "note", filepath.Join(an, "note.txt")},
		{"puts 'hi'", "hi.rb", filepath.Join(an, "co", "rb", "hi.rb")},
		{"class Dog\n  attr_reader :name\n  def bark\n    puts \"woof\"\n  end\nend", "dog", filepath.Join(an, "co", "rb", "dog.rb")},
		{"package main\nimport \"core:fmt\"\nmain :: proc() {\n\tfmt.println(\"hi\")\n}", "hi", filepath.Join(an, "co", "od", "hi.odin")},
		{"#include <stdio.h>\nint main() { printf(\"hi\"); }", "./here", filepath.Join(start, "here.c")},
	}
	for _, c := range cases {
		m, _ := NewModel("", 0)
		m.startDir = start
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		typeStr(m, c.text)
		runSave(m)
		press(m, "ctrl+s")
		typeStr(m, c.typed)
		press(m, "enter")
		if _, err := os.Stat(c.want); err != nil {
			t.Errorf("%q typed for %q: want %s (%v); now at %s", c.typed, c.text, c.want, err, m.buf.Path)
		}
	}
}
