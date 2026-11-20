package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The owner's real codexes (a copy), full screen: what Codex costs per frame.
func codexBenchModel(b *testing.B, edit bool) *Model {
	src := os.Getenv("SY_BENCH_DATA")
	if src == "" {
		b.Skip("SY_BENCH_DATA not set")
	}
	dir := b.TempDir()
	exec.Command("cp", "-r", filepath.Join(src, "symbolizer"), dir).Run()
	b.Setenv("XDG_DATA_HOME", dir)
	m, _ := NewModel("", 0)
	m.Update(tea.WindowSizeMsg{Width: 210, Height: 56})
	m.setMode(codexMode)
	press(m, "right")
	press(m, "enter")
	press(m, "right")
	if edit {
		press(m, "e")
	}
	return m
}

func BenchmarkCodexViewRead(b *testing.B) {
	m := codexBenchModel(b, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.View()
	}
}

func BenchmarkCodexViewEdit(b *testing.B) {
	m := codexBenchModel(b, true)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.View()
	}
}

func BenchmarkCodexTickRead(b *testing.B) {
	m := codexBenchModel(b, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Update(codexTickMsg{})
		_ = m.View()
	}
}

func BenchmarkCodexKeysEdit(b *testing.B) {
	m := codexBenchModel(b, true)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		press(m, "down")
		_ = m.View()
	}
}
