// Symbolizer: a text editor for any terminal, in the Emberistal theme.
//
//	sy                 go on with the session used last (sessions stay open)
//	sy --new           start a new session instead (the others stay open)
//	sy notes.txt       open (or create) notes.txt
//	sy notes.txt +42   open notes.txt at line 42
//	sy -t FOLDER       open the text files in a folder and its folders as tabs
//
// Press F1 inside for every key.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const version = "0.1.0"

func main() {
	path, line, startMode, tabs, fresh := "", 0, 0, false, false
	for i, a := range os.Args[1:] {
		// The first word can be a mode: sy design, sy slide, sy diary.
		// (A file with one of these names opens with ./design.)
		if n, ok := modeWords[strings.ToLower(a)]; ok && i == 0 {
			startMode = n
			continue
		}
		switch {
		case a == "-h" || a == "--help":
			fmt.Println("Symbolizer " + version + ", a text editor in the Emberistal theme.\n\n" +
				"  sy                 go on with the session used last: sessions stay open until AltGr+S, Q\n" +
				"  sy --new           a new session (the others stay open; AltGr+S lists them)\n" +
				"  sy design          Design mode   (zsh: de)\n" +
				"  sy slide           Slides mode   (zsh: sli)\n" +
				"  sy diary           Diary mode    (zsh: syd, di)\n" +
				"  sy book           Book mode     (zsh: bo)\n" +
				"  sy draw           Draw mode     (zsh: dr)\n" +
				"  sy manager         Manager mode: all of ~/an at a glance (zsh: ma)\n" +
				"  sy brick [FILE]    Brick mode: write programs in plain English, brick builds them (brick gui opens it too)\n" +
				"  sy FILE            open (or create) FILE in the session used last\n" +
				"  sy FOLDER          go on with FOLDER's session, or start one for it\n" +
				"  sy -t [FOLDER]     open the text files in FOLDER (or here), subfolders too, as tabs\n" +
				"  sy FILE +LINE      open FILE at line LINE\n" +
				"  sy --keys          check which keys reach Symbolizer\n" +
				"\n" +
				"Inside, press F1 to see every key. Alt+Q quits.")
			return
		case a == "--keys":
			if _, err := tea.NewProgram(&keyCheck{releases: "waiting for the terminal to answer…"}).Run(); err != nil {
				fmt.Fprintln(os.Stderr, "sy: "+err.Error())
				os.Exit(1)
			}
			return
		case a == "-n" || a == "--new":
			fresh = true
		case a == "-t" || a == "--tabs":
			tabs = true
		case a == "-v" || a == "--version":
			fmt.Println(strings.TrimSpace("Symbolizer " + version + " " + buildNumber))
			return
		case strings.HasPrefix(a, "+"):
			line, _ = strconv.Atoi(a[1:])
		default:
			path = a
		}
	}
	if tabs && path == "" {
		path = "."
	}
	m, err := NewModel(path, line)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sy: "+err.Error())
		os.Exit(1)
	}
	m.startSession(path, line, fresh) // sessions stay open until AltGr+S, Q closes them (workspace.go)
	if tabs && m.tree != nil && m.openSessFolder(m.tree.root, pickText) {
		m.closeTree()
	}
	if startMode != 0 {
		m.mode = startMode
		m.say(modes[startMode].Icon() + "  " + modes[startMode].name + " mode. Alt+M switches modes.")
	}
	designFrames, designSaveLater, designAnims = true, true, true
	p := tea.NewProgram(m, tea.WithFPS(120)) // 120: the most Bubble Tea allows, smoother scrolling
	syProgram = p                            // Codex sends its real-font pictures through it (codex_letters.go)
	reloadOnSignal(p)                        // SIGUSR1: save, then start again as the newest build (reload_self.go)
	_, err = p.Run()
	roomSound.quiet() // the music stopped (design_music.go)
	if m.design != nil {
		m.design.flushSave() // the board's last changes
	}
	if m.dropsOn {
		fmt.Print(dndStop) // drops go back to being pasted
	}
	if !m.quitClean {
		m.saveNow()
		if saved := rescue(m.buf); saved != "" {
			fmt.Fprintln(os.Stderr, "sy: closed with unsaved changes. They are in "+saved)
		}
	}
	m.saveLastOpen()
	if !reloading.Load() {
		closeIdleSyTerms() // its idle sy term panes go too: the window closes (syterm.go)
	}
	brPreviewQuit()  // and brick's live window (brick_builder.go)
	runQuit()        // and a program run with F5 (run_window.go)
	codexShadeDrop() // the desktop shader may cover it again (codex_shade.go)
	session := runDir
	releaseSession()
	if reloading.Load() && err == nil {
		reloadSelf(session) // does not come back if it works
	}
	if runDir != "" {
		fmt.Println("Session " + sessionName(runDir) + " stays open: sy opens it again. (AltGr+S, then Q closes it.)")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sy: "+err.Error())
		os.Exit(1)
	}
}
