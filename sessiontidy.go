package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Tidying session folders (8 Dec 2026), see sessions.go.
//
// A session folder is kept when it holds something you would miss: a session
// text with anything written in it, or any file that is not a build leftover.
// It goes when it holds nothing, or only build leftovers (compiled programs,
// object files, caches): those a build makes again. Going means the Trash
// (~/.local/share/Trash, as file managers use), never a hard delete, unless
// the folder is completely empty.

// buildLeftoverNames and buildLeftoverEndings are what builds make.
var buildLeftoverNames = map[string]bool{"a.out": true, "__pycache__": true, ".cache": true, ".zig-cache": true,
	"zig-out": true, "target": true, "build": true, "dist": true, "out": true, "bin": true, "obj": true,
	"node_modules": true, ".mypy_cache": true, ".pytest_cache": true, "core": true}
var buildLeftoverEndings = map[string]bool{"o": true, "obj": true, "pyc": true, "pyo": true, "class": true,
	"exe": true, "out": true, "so": true, "dll": true, "dylib": true, "a": true, "lib": true, "pdb": true,
	"ilk": true, "beam": true, "hi": true, "dyn_hi": true, "dyn_o": true, "wasm": true}

// isBuildLeftover says whether a file or folder in a session folder is
// something a build made (and makes again).
func isBuildLeftover(path string, info os.FileInfo) bool {
	name := strings.ToLower(info.Name())
	if buildLeftoverNames[name] {
		return true
	}
	if info.IsDir() {
		return false
	}
	if buildLeftoverEndings[strings.TrimPrefix(filepath.Ext(name), ".")] {
		return true
	}
	// a compiled program: runnable, and starts like one (ELF, Mach-O, PE)
	if info.Mode()&0o111 != 0 {
		f, err := os.Open(path)
		if err != nil {
			return false
		}
		defer f.Close()
		head := make([]byte, 4)
		n, _ := f.Read(head)
		head = head[:n]
		return bytes.HasPrefix(head, []byte("\x7fELF")) || bytes.HasPrefix(head, []byte("MZ")) ||
			bytes.Equal(head, []byte{0xcf, 0xfa, 0xed, 0xfe}) || bytes.Equal(head, []byte{0xfe, 0xed, 0xfa, 0xcf})
	}
	return false
}

// worthKeeping says whether a session folder holds anything you would miss.
func worthKeeping(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true // cannot tell: keep it
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.Name() == sessionStateName || e.Name() == sessionLockName {
			continue // what the session had open, and which sy has it (workspace.go)
		}
		info, err := os.Stat(p)
		if err != nil {
			continue // a broken link
		}
		switch {
		case isSession(p) || (strings.HasPrefix(e.Name(), "session-") && strings.HasSuffix(e.Name(), ".txt")):
			if data, err := os.ReadFile(p); err != nil || len(bytes.TrimSpace(data)) > 0 {
				return true // something was written
			}
		case isBuildLeftover(p, info):
		case info.IsDir():
			if worthKeeping(p) {
				return true
			}
		default:
			return true // a file you made
		}
	}
	return false
}

// tidySession removes a session folder that is not worth keeping. It says
// what it did ("" when the folder stays).
func tidySession(dir string) string {
	if dir == "" || !fileExists(dir) || worthKeeping(dir) {
		return ""
	}
	empty := true
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != sessionStateName && e.Name() != sessionLockName {
			empty = false // only the session's own notes (workspace.go) do not count
		}
	}
	if empty {
		for _, e := range entries {
			os.Remove(filepath.Join(dir, e.Name()))
		}
		os.Remove(dir)
		return "removed"
	}
	if err := toTrash(dir); err != nil {
		return ""
	}
	return "trashed"
}

// toTrash moves path into the freedesktop Trash, where file managers can
// put it back.
func toTrash(path string) error {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	files, info := filepath.Join(base, "Trash", "files"), filepath.Join(base, "Trash", "info")
	if err := os.MkdirAll(files, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(info, 0o700); err != nil {
		return err
	}
	name := filepath.Base(path)
	dest := filepath.Join(files, name)
	for i := 2; fileExists(dest) || fileExists(filepath.Join(info, filepath.Base(dest)+".trashinfo")); i++ {
		dest = filepath.Join(files, fmt.Sprintf("%s.%d", name, i))
	}
	note := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", path, time.Now().Format("2006-01-02T15:04:05"))
	if err := os.WriteFile(filepath.Join(info, filepath.Base(dest)+".trashinfo"), []byte(note), 0o600); err != nil {
		return err
	}
	if err := os.Rename(path, dest); err != nil {
		os.Remove(filepath.Join(info, filepath.Base(dest)+".trashinfo"))
		return err
	}
	return nil
}

// startSessions runs when sy starts: sessions from before folders each get
// a folder, and folders left by a run that did not close properly are tidied.
func startSessions() {
	dir := sessionDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	moved := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "session-") || !strings.HasSuffix(name, ".txt") {
			continue
		}
		stem := strings.TrimSuffix(name, ".txt")
		old := filepath.Join(dir, name)
		folder := filepath.Join(dir, stem)
		prog := ""
		if info, err := os.Stat(folder); err == nil && !info.IsDir() {
			// a program built from it sits where its folder goes: move it in too
			prog = folder + ".sy-moving"
			if os.Rename(folder, prog) != nil {
				continue
			}
		}
		if err := os.MkdirAll(folder, 0o700); err != nil {
			continue
		}
		if prog != "" {
			os.Rename(prog, filepath.Join(folder, stem))
		}
		if os.Rename(old, filepath.Join(folder, name)) == nil {
			moved[old] = filepath.Join(folder, name)
		}
	}
	if len(moved) > 0 { // tabs that were open stay open at their new place
		if data, err := os.ReadFile(lastOpenPath()); err == nil {
			text := string(data)
			for o, n := range moved {
				text = strings.ReplaceAll(text, o, n)
			}
			os.WriteFile(lastOpenPath(), []byte(text), 0o644)
		}
	}
	// Open sessions stay (workspace.go). Of the rest, only folders untouched
	// for a day: another sy may be using a newer one right now.
	entries, _ = os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && e.IsDir() && strings.HasPrefix(e.Name(), "session-") &&
			!sessionIsOpen(filepath.Join(dir, e.Name())) && time.Since(info.ModTime()) > 24*time.Hour {
			tidySession(filepath.Join(dir, e.Name()))
		}
	}
}
