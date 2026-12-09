package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// read_scan.go — Read mode's library: every PDF in the home folder, sorted
// into shelves (coding, graphics, PlayStation dev …). PDFs that only come
// with code libraries (Python packages, Go modules, test files, gcc's
// pictures) and hidden folders are left out. The last scan is kept, so the
// shelves are there at once; each visit looks again in the background, and
// only new or changed PDFs are asked their title and page count.

// readShelves is the order the shelves are shown in.
var readShelves = []string{"Coding", "Graphics", "PlayStation dev", "Music and apps", "Work", "Other"}

type readPDF struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Pages int    `json:"pages"`
	Shelf string `json:"shelf"`
	Size  int64  `json:"size"`
	Mod   int64  `json:"mod"` // unix seconds
}

type readLib struct {
	PDFs []readPDF `json:"pdfs"`
	At   int64     `json:"at"`
}

type readScanMsg struct{ lib *readLib }

// readRoot is where the PDFs are looked for: the home folder (SY_READ_ROOT
// changes it, for tests).
func readRoot() string {
	if r := os.Getenv("SY_READ_ROOT"); r != "" {
		return r
	}
	home, _ := os.UserHomeDir()
	return home
}

func readCachePath() string {
	if os.Getenv("SY_READ_ROOT") != "" {
		return filepath.Join(os.Getenv("SY_READ_ROOT"), ".sy-read.json")
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "symbolizer", "read.json")
}

func readLoad() *readLib {
	b, err := os.ReadFile(readCachePath())
	if err != nil {
		return nil
	}
	var l readLib
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	return &l
}

func readSave(l *readLib) {
	p := readCachePath()
	if p == "" {
		return
	}
	os.MkdirAll(filepath.Dir(p), 0o755)
	if b, err := json.Marshal(l); err == nil {
		os.WriteFile(p, b, 0o644)
	}
}

// readSkipDir: folders whose PDFs belong to code libraries, not to you.
func readSkipDir(p, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "node_modules", "site-packages", "dist-packages", "venv", "__pycache__", "testdata", "worktrees":
		return true
	case "mod":
		return filepath.Base(filepath.Dir(p)) == "pkg" // Go modules
	}
	return strings.Contains(p, "/libstdc++-v3/doc") // gcc's pictures of its classes
}

// readScan finds every PDF under root; old is the last scan (its titles are kept).
func readScan(root string, old *readLib) *readLib {
	known := map[string]readPDF{}
	if old != nil {
		for _, p := range old.PDFs {
			known[p.Path] = p
		}
	}
	lib := &readLib{At: time.Now().Unix()}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != root && readSkipDir(p, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".pdf") || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 {
			return nil
		}
		if k, ok := known[p]; ok && k.Size == info.Size() && k.Mod == info.ModTime().Unix() {
			k.Shelf = readShelf(p, k.Title) // the rules may have changed
			lib.PDFs = append(lib.PDFs, k)
			return nil
		}
		title, pages := readInfo(p)
		lib.PDFs = append(lib.PDFs, readPDF{Path: p, Title: title, Pages: pages, Shelf: readShelf(p, title),
			Size: info.Size(), Mod: info.ModTime().Unix()})
		return nil
	})
	sort.SliceStable(lib.PDFs, func(i, j int) bool {
		return strings.ToLower(lib.PDFs[i].Title) < strings.ToLower(lib.PDFs[j].Title)
	})
	return lib
}

// readInfo is a PDF's title (its own, else its file name) and page count.
func readInfo(p string) (string, int) {
	name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pdfinfo", p).Output()
	if err != nil {
		return name, 0
	}
	title, pages := "", 0
	for _, l := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Title":
			title = v
		case "Pages":
			pages, _ = strconv.Atoi(v)
		}
	}
	// A title that is only a code, a program's name or a word like "untitled" says less than the file name.
	low := strings.ToLower(title)
	if len([]rune(title)) < 4 || strings.HasPrefix(low, "microsoft word") || low == "untitled" || low == "(anonymous)" ||
		low == "report pdf" || strings.HasSuffix(low, ".doc") || strings.HasSuffix(low, ".indd") {
		title = name
	}
	return title, pages
}

// readShelf sorts a PDF onto a shelf by its folder, file name and title.
func readShelf(p, title string) string {
	hay := strings.ToLower(p + " " + title)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(hay, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("opengl", "vulkan", "shader", "glsl", "directx", "graphics", "superbible", "render", "kenney", "papercraft",
		"color.io", "/3ds/", "/sgi/", "aliaswav", "sprite", "pixel"):
		return "Graphics"
	case has("psyq", "playstation", "/psx/"):
		return "PlayStation dev"
	case has("9899", "intel", "architectures", "eastl", "pygame", "zlib", "crc-doc", "unity", "cheat sheet", "sm4",
		"opencore", "programming", "compiler", "algorithm", "c++", "python", "golang", "javascript", "/an/co/",
		"/an/st/tools/", "/an/br/", "gcboehm", "sdl", "language", "/n64dev/", "haxe"):
		return "Coding"
	case has("hybrid", "user guide", "install guide", "psref", "legion", "/music/", "vst"):
		return "Music and apps"
	case has("nova", "invoice", "agreement", "kulture", "deposit"):
		return "Work"
	}
	return "Other"
}

// readScanCmd looks again in the background.
func (m *Model) readScanCmd() tea.Cmd {
	r := m.read
	if r == nil || r.scanning {
		return nil
	}
	r.scanning = true
	old := r.lib
	root := readRoot()
	return func() (msg tea.Msg) {
		defer func() {
			if e := recover(); e != nil { // a scan that goes wrong never takes the editor down
				msg = readScanMsg{}
			}
		}()
		l := readScan(root, old)
		readSave(l)
		return readScanMsg{lib: l}
	}
}

// readScanned takes a finished scan, keeping the same PDF chosen.
func (m *Model) readScanned(l *readLib) {
	r := m.read
	if r == nil {
		return
	}
	r.scanning = false
	if l == nil {
		return
	}
	keep := ""
	if rows := r.rows(); r.sel < len(rows) {
		keep = rows[r.sel].Path
	}
	r.lib = l
	r.sel = 0
	for i, p := range r.rows() {
		if p.Path == keep {
			r.sel = i
		}
	}
}
