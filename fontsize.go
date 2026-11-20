package main

// fontsize.go — sy's own window keeps its text size (20 Nov 2026, owner
// asked: "keep the current size when it closes and/or is opened"). The size
// kitty's Ctrl+Shift+= / Ctrl+Shift+− give is saved in
// ~/.local/share/symbolizer/font-size whenever it changes, and put back when
// sy opens again in its own window (class symbolizer: the launcher, Left
// Alt + AltGr). sy run inside an ordinary terminal leaves that terminal's
// size alone. Works in every mode, since it is the window's size.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// fontSizeKeep: off in tests (TestMain).
var fontSizeKeep = true

const fontSizeQuery = "kitty-query-font_size"

type fontSizeOwnMsg struct{ own bool }

func fontSizeFile() string { return filepath.Join(dataDirOf(), "font-size") }

// dataDirOf is ~/.local/share/symbolizer (XDG_DATA_HOME respected).
func dataDirOf() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "symbolizer")
}

// fontSizeStart finds out whether sy runs in its own window and, if so, puts
// the saved size back before sizes are saved again.
func fontSizeStart() tea.Cmd {
	if !fontSizeKeep || os.Getenv("KITTY_WINDOW_ID") == "" || os.Getenv("KITTY_LISTEN_ON") == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "kitten", "@", "ls", "--match", "id:"+os.Getenv("KITTY_WINDOW_ID")).Output()
		if err != nil {
			return fontSizeOwnMsg{}
		}
		var oses []struct {
			WMClass string `json:"wm_class"`
		}
		if json.Unmarshal(out, &oses) != nil || len(oses) == 0 || oses[0].WMClass != "symbolizer" {
			return fontSizeOwnMsg{}
		}
		if b, err := os.ReadFile(fontSizeFile()); err == nil {
			if pt, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && pt >= 4 && pt <= 100 {
				exec.CommandContext(ctx, "kitten", "@", "set-font-size", strconv.FormatFloat(pt, 'f', -1, 64)).Run()
			}
		}
		return fontSizeOwnMsg{own: true}
	}
}

// fontSizeAsk asks kitty for the size now (in sy's own window).
func (m *Model) fontSizeAsk() tea.Cmd {
	if !m.ownWindow {
		return nil
	}
	return tea.RequestCapability(fontSizeQuery)
}

// fontSizeGot saves the size kitty answered with.
func fontSizeGot(content string) {
	name, val, ok := strings.Cut(content, "=")
	if !ok || name != fontSizeQuery {
		return
	}
	pt, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || pt < 4 || pt > 100 {
		return
	}
	s := strconv.FormatFloat(pt, 'f', -1, 64) + "\n"
	if b, err := os.ReadFile(fontSizeFile()); err == nil && string(b) == s {
		return
	}
	os.MkdirAll(dataDirOf(), 0o755)
	os.WriteFile(fontSizeFile(), []byte(s), 0o644)
}
