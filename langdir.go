package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Where a newly named file goes (8 Dec 2026). Code goes in its language's folder under ~/an/co, named
// in the same short style as the folders already there (c, c+, cs, py, rb ...); everything else
// (notes, text, JSON, Markdown ...) goes in ~/an. A folder is only made when a file is first saved in it.
// SY_AN_DIR moves the whole tree (tests use it).

// codeDirs maps a file ending to its folder in ~/an/co. The first group are folders that already
// existed; the rest follow their style.
var codeDirs = map[string]string{
	// folders already in ~/an/co
	"c": "c", "h": "c",
	"cpp": "c+", "cc": "c+", "cxx": "c+", "c++": "c+", "hpp": "c+", "hh": "c+", "hxx": "c+", "ipp": "c+", "tpp": "c+", "inl": "c+",
	"cs": "cs", "csx": "cs",
	"cr":    "cr",
	"gleam": "gm",
	"scm":   "gu", "ss": "gu", // Guile / Scheme
	"hx":   "hx",
	"java": "ja", "kt": "ja", "kts": "ja", // Java and Kotlin
	"lua": "lu", "luau": "lu",
	"odin": "od",
	"py":   "py", "pyw": "py", "pyi": "py", "pyx": "py",
	"rb": "rb", "rake": "rb",
	"v":  "v",
	"js": "we", "mjs": "we", "cjs": "we", "jsx": "we", "ts": "we", "tsx": "we", "mts": "we", "cts": "we",
	"html": "we", "htm": "we", "css": "we", "scss": "we", "sass": "we", "less": "we", "vue": "we", "svelte": "we", "astro": "we",
	"asm": "as", "s": "as", "nasm": "as",

	// new folders, same style
	"go":    "go",
	"rs":    "rs",
	"zig":   "zi",
	"swift": "sw",
	"dart":  "da",
	"nim":   "ni", "nims": "ni",
	"php": "ph", "phtml": "ph",
	"sh": "sh", "bash": "sh", "zsh": "sh", "fish": "sh", "ksh": "sh",
	"ps1": "pw", "psm1": "pw", // PowerShell
	"bat": "ba", "cmd": "ba",
	"sql": "sq", "psql": "sq",
	"ex": "ex", "exs": "ex", // Elixir
	"erl": "er", "hrl": "er",
	"hs": "hs", "lhs": "hs",
	"ml": "oc", "mli": "oc", // OCaml
	"fsi": "f#", "fsx": "f#", // .fs is a fragment shader (GLSL, below)
	"scala": "sc", "sc": "sc",
	"clj": "cl", "cljs": "cl", "cljc": "cl",
	"lisp": "li", "lsp": "li", "el": "li", "rkt": "li", "fnl": "li", "janet": "li",
	"jl": "jl",
	"r":  "r", "rmd": "r",
	"pl": "pe", "pm": "pe", "raku": "pe", "rakumod": "pe", // Perl / Raku
	"d":  "d",
	"gd": "gd", "gdshader": "gd", // Godot
	"glsl": "gl", "vert": "gl", "frag": "gl", "comp": "gl", "geom": "gl", "hlsl": "gl", "wgsl": "gl", "metal": "gl",
	"vs": "gl", "fs": "gl", "gs": "gl", "tcs": "gl", "tes": "gl", "vsh": "gl", "fsh": "gl", "gsh": "gl", "tesc": "gl", "tese": "gl",
	"cu": "cu", "cuh": "cu",
	"mojo":   "mj",
	"vala":   "va",
	"tcl":    "tc",
	"awk":    "aw",
	"elm":    "em",
	"purs":   "pu",
	"sol":    "so",
	"groovy": "gr", "gvy": "gr",
	"pas": "pa", "pp": "pa", "lpr": "pa",
	"f": "fo", "f90": "fo", "f95": "fo", "f03": "fo", "for": "fo",
	"ada": "ad", "adb": "ad", "ads": "ad",
	"cob": "cb", "cbl": "cb",
	"bas": "bs",
	"vb":  "vb",
	"m":   "ob", "mm": "ob", // Objective-C
	"ino": "in", // Arduino
	"pde": "pr", // Processing
	"wat": "wa", "wasm": "wa",
	"coffee":      "we",
	"ahk":         "ah",
	"applescript": "ap",
}

// anDir is ~/an (or SY_AN_DIR).
func anDir() string {
	if d := os.Getenv("SY_AN_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "an")
}

// homeFor is the folder a new file called name belongs in: its language's folder in ~/an/co,
// else ~/an. "" if there is no home folder to use.
func homeFor(name string) string {
	root := anDir()
	if root == "" {
		return ""
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if d, ok := codeDirs[ext]; ok {
		return filepath.Join(root, "co", d)
	}
	return root
}
