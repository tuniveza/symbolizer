package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// sy --keys: shows each key exactly as Symbolizer receives it and what it
// does with it. For finding out why a shortcut does not work.

var keyMeaning = map[string]string{
	"alt+shift+left": "dedent: the line (or the highlighted lines) one indent left", "alt+shift+right": "indent: the line (or the highlighted lines) one indent right",
	"alt+shift+up": "move the highlighted text (or the line) up", "alt+shift+down": "move the highlighted text (or the line) down",
	"alt+q":       "quit to the terminal",
	"alt+shift+s": "sessions list (earlier sessions, this file from disk)", "alt+o": "open a file (file manager)",
	"ß": "session mode: N new, Q close, Up/Down and Enter go to another, Esc leaves (Right Alt+S on a UK keyboard)", "ø": "open a file (Right Alt+O on a UK keyboard)", "alt+b": "delete the block (bracket to bracket)", "alt+e": "end of file (in the file manager: exit it)", "alt+s": "start of file",
	"ctrl+home": "start of file", "ctrl+end": "end of file", "ctrl+s": "save (a session is asked for a name)",
	"shift+left": "highlight one step left", "shift+right": "highlight one step right",
	"shift+up": "highlight a line up", "shift+down": "highlight a line down",
	"ctrl+left": "cursor left one character (with Up/Down held: diagonal)", "ctrl+right": "cursor right one character (with Up/Down held: diagonal)",
	"ctrl+shift+left": "highlight one character left", "ctrl+shift+right": "highlight one character right",
	"ctrl+shift+up": "highlight a line up", "ctrl+shift+down": "highlight a line down",
	"ctrl+up": "cursor up a line (with Left/Right held: diagonal)", "ctrl+down": "cursor down a line (with Left/Right held: diagonal)",
	"ctrl+c": "copy", "ctrl+v": "paste", "ctrl+p": "paste", "ctrl+f": "find",
	"ctrl+l": "sessions list (same as Alt+Shift+S)",
	"ctrl+o": "file manager (same as Alt+O)", "ctrl+b": "show / hide the file manager", "ctrl+w": "close this file",
	"ctrl+pgup": "previous open file", "ctrl+pgdown": "next open file", "alt+up": "up a block (paragraph or code)", "alt+down": "down a block (paragraph or code)",
	"alt+left": "start of line", "alt+right": "end of line",
	"ctrl+z": "undo", "ctrl+y": "redo", "ctrl+x": "cut", "ctrl+a": "highlight all",
	"ctrl+d": "duplicate", "ctrl+k": "delete line", "ctrl+/": "comment", "ctrl+g": "go to line",
	"alt+m": "switch modes", "alt+j": "centre lines (or back to the left)", "alt+z": "word wrap on / off", "µ": "colour themes (Right Alt+M on a UK keyboard)", "altgr+m": "colour themes", "ł": "learn: the recommended way to write this language, at what the cursor is on (Right Alt+L on a UK keyboard)", "altgr+l": "learn: the recommended way to write this language", "ŧ": "sy term: show or hide a kitty terminal under the editor (Right Alt+T on a UK keyboard)", "altgr+t": "sy term: show or hide a kitty terminal under the editor", "”": "diary: new page (Right Alt+N on a UK keyboard)", "æ": "diary: all pages (Right Alt+A on a UK keyboard)", "alt+t": "colour themes", "alt+n": "new file in a new tab (brick mode: next panel)", "alt+c": "close this file (brick mode: check the program)",
	"þ": "panel mode: Alt+arrows go, Shift+arrows move, N new, Q close, R resize, G grab, Esc leaves (Right Alt+P on a UK keyboard; Design mode: name plates)", "altgr+p": "panel mode in Text mode (Design mode: name plates)", "Þ": "grab this panel: arrows move it, P leaves it (Right Alt+Shift+P on a UK keyboard)", "¶": "the PDF reader beside the code (Right Alt+R on a UK keyboard; Design mode: rooms)", "altgr+r": "the PDF reader beside the code (Text mode)", "alt+pgdown": "reader panel: next page", "alt+pgup": "reader panel: last page", "f5": "Text mode: build the project and run it in a window over the code (again: build and run again)", "altgr+b": "Text mode: build the project and run it, like F5 (Right Alt+B on a UK keyboard)", "alt+space": "the micro panel: stopwatch, pomodoro, timer, tally in words (Design mode: grab)", "shift+f5": "Text mode: stop the program and close the build panel (Esc: first the build or the program, again the panel)", "f6": "Manager: run the project · Text mode, while a program window is open: inside sy ⇄ its own window", "alt+esc": "the program inside sy has the keys: give them back to the code", "f7": "Manager: build the project", "f12": "brick learning on / off (every mode)", "ð": "brick mode: brick learns from your diary on / off (Right Alt+D on a UK keyboard)", "“": "brick mode: the brains' voices on / off (Right Alt+V on a UK keyboard)",
	"alt+tab": "tab switch mode",
	"alt+1":   "Stamper: stamp a title", "alt+2": "Stamper: stamp a text block", "alt+3": "Stamper: stamp a table (on a table: the table editor)", "alt+4": "Stamper: stamp a diagram", "alt+5": "Stamper: stamp a footer", "alt+0": "Stamper: take the stamp off",
	"ctrl+t": "Stamper: the stamp menu", "alt+shift+a": "Stamper: stamp the rest (titles, text blocks, footers)", "alt+shift+c": "Stamper: make the codex from the stamped pages", "alt+shift+tab": "un-indent", "shift+tab": "un-indent",
	"ctrl+r": "replace", "ctrl+n": "new session in a new tab", "alt+a": "save as", "f1": "help", "f3": "next match",
	"up": "cursor up", "down": "cursor down", "left": "cursor left one step (word, number, bracket or operator)", "right": "cursor right one step (word, number, bracket or operator)",
	"ctrl+e": "Emmet: expand the abbreviation (highlighted: wrap it)", "alt+w": "Emmet: web actions list",
	"alt+u": "Emmet: highlight the tag around", "alt+d": "delete line", "alt+g": "Emmet: matching tag",
	"alt+r": "Emmet: remove tag (brick mode: run the program)", "alt+k": "Emmet: split / join tag", "alt+y": "Emmet: update tag",
	"alt+.": "Emmet: next empty place", "alt+,": "Emmet: previous empty place", "alt+]": "Emmet: next item", "alt+[": "Emmet: previous item",
	"alt+x": "Emmet: work out the sum", "alt+f": "give the note (a saved .txt) a sticker", "alt+=": "number up 1", "alt+-": "number down 1", "alt+i": "Emmet: image width and height", "alt+p": "list files that fit the path (brick mode: keys to the panel and back; then 1-7 pick a panel)",
	"enter": "new line", "tab": "web files: expand an Emmet abbreviation; else a real Tab (indent)", "backspace": "delete left", "delete": "delete right",
	"home": "start of line", "end": "end of line", "esc": "clear highlight",
}

type keyCheck struct {
	log      []string
	releases string
	width    int
	height   int
	quitArm  bool
}

func (k *keyCheck) Init() tea.Cmd { return nil }

func (k *keyCheck) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		k.width, k.height = msg.Width, msg.Height
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() {
			k.releases = "yes (two arrows held together are seen exactly)"
		} else {
			k.releases = "no (two arrows count as held together if pressed within 0.15 s)"
		}
	case tea.PasteMsg:
		k.add(fmt.Sprintf("paste  %q", msg.Content), "pastes this text")
	case tea.KeyReleaseMsg:
		k.add("let go: "+keyName(msg.Key()), "")
	case tea.KeyPressMsg:
		name := keyName(msg.Key())
		if name == "esc" {
			if k.quitArm {
				return k, tea.Quit
			}
			k.quitArm = true
			k.add(name, "press Esc again (or Alt+Q) to close this check")
			return k, nil
		}
		k.quitArm = false
		if name == "alt+q" {
			return k, tea.Quit
		}
		what := keyMeaning[name]
		if what == "" {
			if _, ok := bindings[name]; ok {
				what = "a command"
			} else if t := msg.Key().Text; t != "" {
				what = "types " + fmt.Sprintf("%q", t)
			} else {
				what = "NOTHING (Symbolizer has no command for this key)"
			}
		}
		if msg.Key().IsRepeat {
			name += "  (held, repeating)"
		}
		k.add(name, what)
	}
	return k, nil
}

func (k *keyCheck) add(name, what string) {
	line := stHelpKey.Render(fmt.Sprintf("%-28s", name))
	if what != "" {
		line += stHelpText.Render("→ " + what)
	}
	k.log = append(k.log, line)
	if len(k.log) > 200 {
		k.log = k.log[1:]
	}
}

func (k *keyCheck) View() tea.View {
	head := []string{
		glowText("◆ Symbolizer key check", cBG),
		stHelpText.Render("Press any key. Each line shows the key Symbolizer received, then what it does."),
		stHelpText.Render("Terminal reports keys being let go: " + k.releases),
		stHelpNew.Render("Esc twice closes this."),
		"",
	}
	room := max(k.height-len(head), 1)
	log := k.log
	if len(log) > room {
		log = log[len(log)-room:]
	}
	v := tea.NewView(strings.Join(append(head, log...), "\n"))
	v.AltScreen = true
	v.KeyboardEnhancements.ReportEventTypes = true
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	v.BackgroundColor = hex(cBG)
	v.ForegroundColor = hex(cText)
	v.WindowTitle = "Symbolizer key check"
	return v
}
