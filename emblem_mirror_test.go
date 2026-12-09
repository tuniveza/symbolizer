package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// The title's emblems mirror each other: the right side is the left side flipped.
func TestEmblemMirroredRoundTitle(t *testing.T) {
	flip := map[rune]rune{}
	for _, f := range emblemFamilies {
		for _, p := range append(append([][2]rune{}, f.inner...), f.outer...) {
			flip[p[0]], flip[p[1]] = p[1], p[0]
		}
	}
	for i := 0; i < 200; i++ {
		e := newEmblem()
		s := ansi.Strip(e.around("TITLE", " ", cStatusBG))
		parts := strings.SplitN(s, " TITLE ", 2)
		l, r := []rune(parts[0]), []rune(parts[1])
		if len(l) != len(r) {
			t.Fatalf("%q: sides differ in length", s)
		}
		for j := range l {
			if want := flip[l[j]]; (want != 0 && r[len(r)-1-j] != want) || (want == 0 && r[len(r)-1-j] != l[j]) {
				t.Fatalf("%q: right side is not the left side flipped", s)
			}
		}
	}
}

// Each day has its own family, the same all day.
func TestEmblemFamilyPerDay(t *testing.T) {
	a := time.Date(2026, 12, 8, 1, 0, 0, 0, time.Local)
	b := time.Date(2026, 12, 8, 23, 0, 0, 0, time.Local)
	if string(todaysFamily(a).centres) != string(todaysFamily(b).centres) {
		t.Fatal("the family changed within one day")
	}
	seen := map[string]bool{}
	for d := 0; d < 30; d++ {
		seen[string(todaysFamily(a.AddDate(0, 0, d)).centres)] = true
	}
	if len(seen) < 4 {
		t.Fatalf("only %d families in 30 days", len(seen))
	}
}
