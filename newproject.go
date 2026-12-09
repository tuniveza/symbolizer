package main

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// AltGr+P, in every mode but Design (name plates) and the file manager
// (make the chosen folder the project): a new project. sy goes to the
// Manager and asks three things in its list box: the name, an icon, the
// language. `manager new` makes it in ~/an/pj, and names.tsv gets a line
// "pj/<folder> <TAB> <icon> <name>", so the Manager's Projects category
// shows it with its icon. The Manager then looks again and chooses it.

// mgIcons is what the icon step offers. Typing any other emoji picks that.
var mgIcons = []string{
	"🚀  Rocket", "🎮  Game", "🎨  Art", "🎵  Music", "🧠  Brain", "🤖  Robot",
	"🌍  World", "📚  Books", "🔧  Tool", "⚡  Lightning", "🔥  Fire", "🌱  Plant",
	"🐍  Snake", "🦀  Crab", "🐧  Penguin", "💡  Idea", "📷  Camera", "🎬  Film",
	"🧪  Test tube", "🏠  House", "💬  Chat", "🧩  Puzzle", "⭐  Star", "📝  Notes",
}

// mgProjectsDir is where AltGr+P projects go: ~/an/pj.
func mgProjectsDir() string { return filepath.Join(mgRoot(), "pj") }

// openNewProject is AltGr+P: the Manager, with the New project box on its name.
func (m *Model) openNewProject() tea.Cmd {
	m.help, m.picker, m.modesOpen = false, nil, false
	if m.themeOpen {
		m.themeKey("esc")
	}
	m.closePrompt()
	dir := mgProjectsDir()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		m.sayErr("There is no Projects folder to put it in: " + shortPath(dir))
		return nil
	}
	cmd := m.setMode(managerMode)
	if m.mgr == nil {
		cmd = tea.Batch(cmd, m.enterManager())
	}
	m.mgr.query = ""
	m.mgr.menu = &mgMenu{step: mgStepName, quick: true, title: "New project", about: "in " + shortPath(dir), catDir: dir}
	return cmd
}

// mgIconMenu is the icon step, on the icon already chosen (if any).
func mgIconMenu(mn *mgMenu) {
	mn.step, mn.items, mn.sel = mgStepIcon, nil, 0
	for i, l := range mgIcons {
		mn.items = append(mn.items, mgAction{label: l})
		if mn.icon != "" && strings.HasPrefix(l, mn.icon+" ") {
			mn.sel = i
		}
	}
}

// mgLangMenu is the language step of AltGr+P.
func (m *Model) mgLangMenu(mn *mgMenu) {
	langs := mgLangs()
	if len(langs) == 0 {
		m.sayErr("No languages: " + shortPath(mgManagerBin()) + " langs gave none.")
		return
	}
	mn.step, mn.items, mn.sel = mgStepLang, nil, 0
	for i, l := range langs {
		mn.items = append(mn.items, mgAction{label: l})
		if l == mn.lang {
			mn.sel = i
		}
	}
}

// mgIsIcon is a typed key that can be an icon: not plain letters, digits or spaces.
func mgIsIcon(t string) bool {
	for _, r := range t {
		if r < 128 {
			return false
		}
	}
	return t != ""
}

// mgAddName puts "rel <TAB> name" in names.tsv: after its category's last
// line, or at the end. A line already there for rel is replaced.
func mgAddName(path, rel, name string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	entry := rel + "\t" + name
	top := strings.SplitN(rel, "/", 2)[0] + "/"
	at := -1
	for i, l := range lines {
		f := strings.SplitN(l, "\t", 2)
		if f[0] == rel {
			lines[i] = entry
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		}
		if strings.HasPrefix(l, top) {
			at = i
		}
	}
	if at < 0 {
		lines = append(lines, entry)
	} else {
		lines = append(lines[:at+1], append([]string{entry}, lines[at+1:]...)...)
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// mgPickNew chooses rel after a scan: its category, in the list, on its row.
func (s *mgState) mgPickNew() {
	rel := s.pick
	s.pick = ""
	if s.data == nil || rel == "" {
		return
	}
	s.query = ""
	for ci := range s.data.Cats {
		for _, it := range s.data.Cats[ci].Items {
			if it.Rel == rel {
				s.cat, s.inList = ci, true
				for i, r := range s.rows() {
					if r.it.Rel == rel {
						s.sel = i
					}
				}
				return
			}
		}
	}
}
