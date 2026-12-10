package main

import (
	"testing"
	"time"
)

func TestMicroWords(t *testing.T) {
	cases := map[time.Duration]string{
		0:                              "no time yet",
		time.Second:                    "one second",
		4*time.Minute + 12*time.Second: "four minutes and twelve seconds",
		time.Hour + time.Minute:        "one hour and one minute",
		2*time.Hour + 3*time.Minute + time.Second: "two hours, three minutes and one second",
		125 * time.Hour: "one hundred and twenty-five hours",
	}
	for d, want := range cases {
		if got := spanWords(d); got != want {
			t.Errorf("spanWords(%v) = %q, want %q", d, got, want)
		}
	}
	if got := minutesGoneBy(1); got != "a minute has gone by" {
		t.Errorf("minutesGoneBy(1) = %q", got)
	}
	if got := minutesGoneBy(3); got != "three minutes have gone by" {
		t.Errorf("minutesGoneBy(3) = %q", got)
	}
	if got := countWord(-7); got != "minus seven" {
		t.Errorf("countWord(-7) = %q", got)
	}
	if got := countWord(99); got != "ninety-nine" {
		t.Errorf("countWord(99) = %q", got)
	}
}

func TestMicroStopwatchSaysEachMinute(t *testing.T) {
	m := &Model{}
	m.micro.watch = microClock{running: true, since: time.Now().Add(-61 * time.Second)}
	m.micro.gen = 1
	m.microTick(microTickMsg{gen: 1})
	if m.msg != "Stopwatch: a minute has gone by." {
		t.Fatalf("message = %q", m.msg)
	}
	m.msg = ""
	m.microTick(microTickMsg{gen: 1})
	if m.msg != "" {
		t.Fatalf("said the same minute twice: %q", m.msg)
	}
}

func TestMicroPomodoroMovesOn(t *testing.T) {
	m := &Model{}
	m.micro.pomoRound = 1
	m.micro.pomo = microClock{running: true, since: time.Now().Add(-pomoWork - time.Second)}
	m.micro.gen = 1
	m.microTick(microTickMsg{gen: 1})
	if m.micro.pomoPhase != 1 || !m.micro.pomo.running {
		t.Fatalf("phase %d running %v", m.micro.pomoPhase, m.micro.pomo.running)
	}
}
