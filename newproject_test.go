package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// AltGr+P from Text mode: name, icon, language; manager new runs into
// ~/an/pj; names.tsv gets the icon and name; the Manager chooses it.
func TestAltGrPNewProject(t *testing.T) {
	m, root, ran := mgActionsTest(t)
	os.MkdirAll(filepath.Join(root, "pj"), 0o755)
	if f, err := os.OpenFile(filepath.Join(root, "ca/sy/manager/names.tsv"), os.O_APPEND|os.O_WRONLY, 0); err == nil {
		f.WriteString("pj\tProjects\tbigger projects\n") // as in the real names.tsv
		f.Close()
	}
	oldLangs := mgLangs
	mgLangs = func() []string { return []string{"c", "go", "web"} }
	t.Cleanup(func() { mgLangs = oldLangs })

	m.mode = diaryMode  // any mode but Text (there AltGr+P is panels) and Design
	m.altGr.down = true // kitty says AltGr is held and sends a plain p
	press(m, "p")
	m.altGr.down = false
	mn := m.mgr.menu
	if m.mode != managerMode || mn == nil || !mn.quick || mn.step != mgStepName {
		t.Fatalf("AltGr+P: mode %d, menu %+v", m.mode, mn)
	}
	typeStr(m, "Space Cat")
	press(m, "enter")
	if mn.step != mgStepIcon || len(mn.items) != len(mgIcons) {
		t.Fatalf("after the name: step %d, %d icons", mn.step, len(mn.items))
	}
	press(m, "esc") // back to the name, still typed
	if mn.step != mgStepName || mn.name != "Space Cat" {
		t.Fatalf("Esc on the icon: step %d, name %q", mn.step, mn.name)
	}
	press(m, "enter")
	press(m, "down") // 🎮 Game
	press(m, "enter")
	if mn.step != mgStepLang || mn.icon != "🎮" || !slices.Equal(mgLabels(mn), []string{"c", "go", "web"}) {
		t.Fatalf("after the icon: step %d, icon %q, langs %q", mn.step, mn.icon, mgLabels(mn))
	}
	for _, size := range [][2]int{{140, 40}, {80, 24}, {30, 8}} {
		m.width, m.height = size[0], size[1]
		_ = m.View()
	}
	press(m, "down") // go
	press(m, "enter")
	if m.mgr.menu != nil || len(*ran) != 1 {
		t.Fatalf("Enter on the language: menu %v, ran %d", m.mgr.menu, len(*ran))
	}
	a := (*ran)[0]
	pj := filepath.Join(root, "pj")
	if !slices.Equal(a.args, []string{"new", "go", "Space-Cat", pj}) || a.dir != pj || !a.rescan || a.rel != "pj/Space-Cat" || a.named != "🎮 Space Cat" {
		t.Fatalf("ran %+v", a)
	}

	// manager new made it: names.tsv gets its line, the scan chooses it
	os.MkdirAll(filepath.Join(pj, "Space-Cat"), 0o755)
	os.WriteFile(filepath.Join(pj, "Space-Cat", "make.sh"), []byte("#!/bin/sh\n"), 0o755)
	m.mgDone(mgDoneMsg{a: a})
	names := filepath.Join(root, "ca/sy/manager/names.tsv")
	b, _ := os.ReadFile(names)
	if !strings.Contains(string(b), "pj/Space-Cat\t🎮 Space Cat\n") {
		t.Fatalf("names.tsv:\n%s", b)
	}
	m.mgScanned(mgScan(root, nil, names), "")
	r := m.mgr.picked()
	if r == nil || r.it.Rel != "pj/Space-Cat" || r.it.Name != "🎮 Space Cat" || !r.it.Project {
		t.Fatalf("chosen after the scan: %+v", *r.it)
	}
	if v := m.View(); !strings.Contains(v.Content, "🎮 Space Cat") {
		t.Fatal("the Manager does not show 🎮 Space Cat")
	}
}

// Typing an emoji of their own on the icon step picks it.
func TestAltGrPOwnEmoji(t *testing.T) {
	m, root, _ := mgActionsTest(t)
	os.MkdirAll(filepath.Join(root, "pj"), 0o755)
	oldLangs := mgLangs
	mgLangs = func() []string { return []string{"go"} }
	t.Cleanup(func() { mgLangs = oldLangs })
	m.mode = diaryMode
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'þ', Text: "þ"})) // AltGr+P on a UK keyboard
	typeStr(m, "Duck")
	press(m, "enter")
	m.Update(tea.KeyPressMsg(tea.Key{Code: '🦆', Text: "🦆"}))
	if mn := m.mgr.menu; mn == nil || mn.icon != "🦆" || mn.step != mgStepLang {
		t.Fatalf("own emoji: %+v", mn)
	}
	typeStr(m, "g") // letters still jump in the list, they do not become the icon
	if mn := m.mgr.menu; mn.icon != "🦆" {
		t.Fatalf("g changed the icon to %q", mn.icon)
	}
}

// AltGr+P with a name already in ~/an/pj says so and stays on the name.
func TestAltGrPNameTaken(t *testing.T) {
	m, root, _ := mgActionsTest(t)
	os.MkdirAll(filepath.Join(root, "pj", "Duck"), 0o755)
	m.mode = diaryMode
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'þ', Text: "þ"}))
	typeStr(m, "Duck")
	press(m, "enter")
	if mn := m.mgr.menu; mn == nil || mn.step != mgStepName || !m.msgErr {
		t.Fatalf("taken name: %+v, err %v", mn, m.msgErr)
	}
}

func TestMgAddName(t *testing.T) {
	p := filepath.Join(t.TempDir(), "names.tsv")
	os.WriteFile(p, []byte("# top\npj\tProjects\nca\tApps\npj/wd\tWeb dev\nca/ap\tApps\n"), 0o644)
	if err := mgAddName(p, "pj/Duck", "🦆 Duck"); err != nil {
		t.Fatal(err)
	}
	if err := mgAddName(p, "pj/Duck", "🐤 Duck"); err != nil { // again: replaced, not added twice
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	want := "# top\npj\tProjects\nca\tApps\npj/wd\tWeb dev\npj/Duck\t🐤 Duck\nca/ap\tApps\n"
	if string(b) != want {
		t.Fatalf("got\n%s\nwant\n%s", b, want)
	}
}
