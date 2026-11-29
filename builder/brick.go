package main

// brick itself: `python3 brick.py serve`, JSON lines in and out, the same as sy's brick mode. Every
// answer comes back on a channel and wakes the window.

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

type Answer struct {
	What string
	Data map[string]any
	Err  string
}

type Brick struct {
	mu      sync.Mutex
	in      io.WriteCloser
	next    int
	asked   map[int]string
	Answers chan Answer
	wake    func()
	Dead    string
	busy    map[string]bool
}

func brickHome() string {
	if d := os.Getenv("SY_BRICK"); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			for _, d := range []string{filepath.Join(filepath.Dir(real), "..", "brick"), filepath.Join(filepath.Dir(real), "brick")} {
				if _, err := os.Stat(filepath.Join(d, "brick.py")); err == nil {
					return d
				}
			}
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "an", "ca", "sy", "brick")
}

func startBrick(wake func()) *Brick {
	b := &Brick{asked: map[int]string{}, Answers: make(chan Answer, 64), wake: wake, busy: map[string]bool{}}
	home := brickHome()
	cmd := exec.Command("python3", filepath.Join(home, "brick.py"), "serve")
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "PYTHONPATH="+home, "BRICK_TRAINER=off")
	in, err1 := cmd.StdinPipe()
	out, err2 := cmd.StdoutPipe()
	if err1 != nil || err2 != nil {
		b.Dead = "brick could not start"
		return b
	}
	if err := cmd.Start(); err != nil {
		b.Dead = "brick could not start: " + err.Error()
		return b
	}
	b.in = in
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			var d map[string]any
			if json.Unmarshal(sc.Bytes(), &d) != nil {
				continue
			}
			id := int(num(d, "id"))
			b.mu.Lock()
			what := b.asked[id]
			delete(b.asked, id)
			delete(b.busy, what)
			b.mu.Unlock()
			a := Answer{What: what, Data: d}
			if ok, _ := d["ok"].(bool); !ok {
				a.Err = str(d, "error")
			}
			b.Answers <- a
			if b.wake != nil {
				b.wake()
			}
		}
		b.mu.Lock()
		b.Dead = "brick stopped"
		b.mu.Unlock()
		if b.wake != nil {
			b.wake()
		}
	}()
	return b
}

// Ask sends a question; false when brick isn't there.
func (b *Brick) Ask(what string, fields map[string]any) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.in == nil || b.Dead != "" {
		return false
	}
	b.next++
	q := map[string]any{"id": b.next, "do": what}
	for k, v := range fields {
		q[k] = v
	}
	data, _ := json.Marshal(q)
	if _, err := b.in.Write(append(data, '\n')); err != nil {
		b.Dead = "brick stopped"
		return false
	}
	b.asked[b.next] = what
	b.busy[what] = true
	return true
}

func (b *Brick) Busy(what string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.busy[what]
}

// ---- reading JSON answers ----

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func list(m map[string]any, k string) []any {
	l, _ := m[k].([]any)
	return l
}
func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func num(m map[string]any, k string) float64 {
	f, _ := m[k].(float64)
	return f
}
func yes(m map[string]any, k string) bool { b, _ := m[k].(bool); return b }
