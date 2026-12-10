package main

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// micro.go — the micro panel (owner asked, 10 Dec 2026): Alt+Space opens a
// small panel at the bottom in the middle, just above the time and weather
// line, with small tools that tell the time in words, never in numbers:
//
//	Stopwatch  "four minutes and twelve seconds"; each whole minute it says so
//	           on the message line ("A minute has gone by.")
//	Pomodoro   twenty-five minutes of work, then a five-minute break; a long
//	           break of fifteen after the fourth round
//	Timer      a countdown, set with + and − a minute at a time
//	Tally      a counter: Space or + adds one, − takes one away
//
// Everything keeps running with the panel closed; what each one says comes on
// the message line. In Design mode Alt+Space stays the grab key (design_grab.go).
//
//	← → or 1–4 choose · Space or Enter start / stop · R reset · Esc closes

const (
	microStopwatch = iota
	microPomodoro
	microTimer
	microTally
	microCount
)

var microNames = [microCount]string{"Stopwatch", "Pomodoro", "Timer", "Tally"}

const (
	pomoWork  = 25 * time.Minute
	pomoShort = 5 * time.Minute
	pomoLong  = 15 * time.Minute
	pomoSet   = 4 // rounds of work before the long break
)

// microClock is a clock that can be started, stopped and started again.
type microClock struct {
	running bool
	since   time.Time     // when it last started
	acc     time.Duration // time run before that
}

func (c *microClock) elapsed(now time.Time) time.Duration {
	if c.running {
		return c.acc + now.Sub(c.since)
	}
	return c.acc
}

func (c *microClock) toggle(now time.Time) {
	if c.running {
		c.acc += now.Sub(c.since)
	} else {
		c.since = now
	}
	c.running = !c.running
}

type microState struct {
	open bool
	sel  int
	gen  int  // which tick chain is live
	tick bool // a tick chain is running

	watch     microClock
	watchSaid int // whole minutes the stopwatch has already said

	pomo      microClock
	pomoPhase int // 0 work, 1 short break, 2 long break
	pomoRound int // the round of work, from 1

	timer    microClock
	timerSet int // minutes

	tally int
}

type microTickMsg struct{ gen int }

func (m *Model) microTickCmd() tea.Cmd {
	gen := m.micro.gen
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return microTickMsg{gen: gen} })
}

func (s *microState) anyRunning() bool {
	return s.watch.running || s.pomo.running || s.timer.running
}

// microEnsureTick starts the one-second tick if nothing keeps it going yet.
func (m *Model) microEnsureTick() tea.Cmd {
	if m.micro.tick {
		return nil
	}
	m.micro.tick = true
	m.micro.gen++
	return m.microTickCmd()
}

// microTick: once a second while anything runs: what has happened is said,
// and the panel is drawn again.
func (m *Model) microTick(msg microTickMsg) tea.Cmd {
	s := &m.micro
	if msg.gen != s.gen {
		return nil
	}
	now := time.Now()
	if s.watch.running {
		if mins := int(s.watch.elapsed(now) / time.Minute); mins > s.watchSaid {
			s.watchSaid = mins
			m.say("Stopwatch: " + minutesGoneBy(mins) + ".")
		}
	}
	if s.pomo.running && s.pomo.elapsed(now) >= pomoLen(s.pomoPhase) {
		m.pomoNext(now)
	}
	if s.timer.running && s.timer.elapsed(now) >= time.Duration(s.timerSet)*time.Minute {
		s.timer = microClock{}
		m.say("Timer: time is up. " + capFirst(minutesGoneBy(s.timerSet)) + ".")
	}
	if !s.anyRunning() {
		s.tick = false
		return nil
	}
	return m.microTickCmd()
}

func pomoLen(phase int) time.Duration {
	return [...]time.Duration{pomoWork, pomoShort, pomoLong}[phase]
}

var pomoPhaseNames = [...]string{"Work", "Short break", "Long break"}

// pomoNext ends the part of the pomodoro that is running and starts the next.
func (m *Model) pomoNext(now time.Time) {
	s := &m.micro
	if s.pomoPhase == 0 {
		if s.pomoRound >= pomoSet {
			s.pomoPhase = 2
			m.say("Pomodoro: round " + numberWord(s.pomoRound) + " is done. Take a long break: fifteen minutes.")
		} else {
			s.pomoPhase = 1
			m.say("Pomodoro: round " + numberWord(s.pomoRound) + " is done. Take a short break: five minutes.")
		}
	} else {
		if s.pomoPhase == 2 {
			s.pomoRound = 1
		} else {
			s.pomoRound++
		}
		s.pomoPhase = 0
		m.say("Pomodoro: the break is over. Round " + numberWord(s.pomoRound) + ": twenty-five minutes of work.")
	}
	s.pomo = microClock{running: true, since: now}
}

// ---- words ---------------------------------------------------------------------------

// countWord is a whole number in words, up to nine hundred and ninety-nine.
func countWord(n int) string {
	switch {
	case n < 0:
		return "minus " + countWord(-n)
	case n < 60:
		return numberWord(n)
	case n < 100:
		ones := []string{"", "-one", "-two", "-three", "-four", "-five", "-six", "-seven", "-eight", "-nine"}
		t := []string{"", "", "", "", "", "", "sixty", "seventy", "eighty", "ninety"}[n/10]
		return t + ones[n%10]
	case n < 1000:
		s := smallNumbers[n/100] + " hundred"
		if n%100 != 0 {
			s += " and " + countWord(n%100)
		}
		return s
	}
	return "more than nine hundred and ninety-nine"
}

func unitWords(n int, unit string) string {
	if n == 1 {
		return "one " + unit
	}
	return countWord(n) + " " + unit + "s"
}

// spanWords: 4m12s -> "four minutes and twelve seconds"; 0 -> "no time yet".
func spanWords(d time.Duration) string {
	t := int(d / time.Second)
	h, mi, se := t/3600, t/60%60, t%60
	var parts []string
	if h > 0 {
		parts = append(parts, unitWords(h, "hour"))
	}
	if mi > 0 {
		parts = append(parts, unitWords(mi, "minute"))
	}
	if se > 0 || len(parts) == 0 {
		if t == 0 {
			return "no time yet"
		}
		parts = append(parts, unitWords(se, "second"))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// minutesGoneBy: 1 -> "a minute has gone by"; 61 -> "one hour and one minute have gone by".
func minutesGoneBy(mins int) string {
	if mins == 1 {
		return "a minute has gone by"
	}
	if mins == 60 {
		return "an hour has gone by"
	}
	return spanWords(time.Duration(mins)*time.Minute) + " have gone by"
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- keys -----------------------------------------------------------------------------

// microKey: Alt+Space opens or closes the panel; while it is open it has the keys.
func (m *Model) microKey(k tea.Key) (tea.Cmd, bool) {
	name := keyName(k)
	s := &m.micro
	if isGrabKey(name) && !m.inDesign() && !m.help && m.picker == nil && !m.modesOpen && !m.themeOpen && m.learn == nil {
		s.open = !s.open
		if s.open && s.timerSet == 0 {
			s.timerSet = 5
		}
		return nil, true
	}
	if !s.open {
		return nil, false
	}
	now := time.Now()
	switch name {
	case "esc", "q":
		s.open = false
	case "left", "shift+tab", "h":
		s.sel = (s.sel + microCount - 1) % microCount
	case "right", "tab", "l":
		s.sel = (s.sel + 1) % microCount
	case "1", "2", "3", "4":
		s.sel = int(name[0] - '1')
	case "space", " ", "enter":
		if s.sel == microTally {
			s.tally++
			return nil, true
		}
		return m.microToggle(now), true
	case "r", "R", "shift+r":
		m.microReset()
	case "+", "=", "up", "shift+=":
		switch s.sel {
		case microTimer:
			if !s.timer.running && s.timerSet < 600 {
				s.timerSet++
			}
		case microTally:
			s.tally++
		}
	case "-", "_", "down":
		switch s.sel {
		case microTimer:
			if !s.timer.running && s.timerSet > 1 {
				s.timerSet--
			}
		case microTally:
			s.tally--
		}
	}
	return nil, true // the panel has the keys: nothing is typed into the text
}

func (m *Model) microToggle(now time.Time) tea.Cmd {
	s := &m.micro
	switch s.sel {
	case microStopwatch:
		s.watch.toggle(now)
	case microPomodoro:
		if s.pomoRound == 0 {
			s.pomoRound = 1
			m.say("Pomodoro: round one: twenty-five minutes of work.")
		}
		s.pomo.toggle(now)
	case microTimer:
		if s.timerSet < 1 {
			s.timerSet = 5
		}
		s.timer.toggle(now)
	}
	if s.anyRunning() {
		return m.microEnsureTick()
	}
	return nil
}

func (m *Model) microReset() {
	s := &m.micro
	switch s.sel {
	case microStopwatch:
		s.watch, s.watchSaid = microClock{}, 0
	case microPomodoro:
		s.pomo, s.pomoPhase, s.pomoRound = microClock{}, 0, 0
	case microTimer:
		s.timer = microClock{}
	case microTally:
		s.tally = 0
	}
}

// ---- drawing --------------------------------------------------------------------------

// microRunning says whether a tool is running, for the dot by its name.
func (s *microState) microRunning(i int) bool {
	switch i {
	case microStopwatch:
		return s.watch.running
	case microPomodoro:
		return s.pomo.running
	case microTimer:
		return s.timer.running
	}
	return false
}

// microLines: the chosen tool's big line, the line under it and its keys.
func (m *Model) microLines(now time.Time) (big, sub, keys string) {
	s := &m.micro
	switch s.sel {
	case microStopwatch:
		big = spanWords(s.watch.elapsed(now))
		switch {
		case s.watch.running:
			sub = "running · it says each minute that goes by"
		case s.watch.acc > 0:
			sub = "stopped"
		default:
			sub = "not started"
		}
		keys = "Space start / stop · R reset"
	case microPomodoro:
		if s.pomoRound == 0 {
			big = "twenty-five minutes of work, then a break"
			sub = "four rounds, then a long break of fifteen minutes"
		} else {
			left := pomoLen(s.pomoPhase) - s.pomo.elapsed(now)
			big = pomoPhaseNames[s.pomoPhase] + ": " + spanWords(max(left, 0)) + " left"
			sub = "round " + numberWord(s.pomoRound) + " of " + numberWord(pomoSet)
			if !s.pomo.running {
				sub += " · paused"
			}
		}
		keys = "Space start / pause · R reset"
	case microTimer:
		set := time.Duration(s.timerSet) * time.Minute
		if s.timer.running || s.timer.acc > 0 {
			big = spanWords(max(set-s.timer.elapsed(now), 0)) + " left"
			sub = "set for " + spanWords(set)
			if !s.timer.running {
				sub += " · paused"
			}
		} else {
			big = spanWords(set)
			sub = "not started · + and − change it by a minute"
		}
		keys = "Space start / pause · + − set · R reset"
	case microTally:
		big = countWord(s.tally)
		sub = "counted so far"
		keys = "Space or + adds one · − takes one away · R back to zero"
	}
	return
}

// microBox is the panel.
func (m *Model) microBox() string {
	bg := cBarBG
	s := &m.micro
	now := time.Now()
	st := func(fg string) lipgloss.Style { return lipgloss.NewStyle().Background(hex(bg)).Foreground(hex(fg)) }
	var tabs []string
	for i, n := range microNames {
		label := n
		if s.microRunning(i) {
			label += " •"
		}
		if i == s.sel {
			tabs = append(tabs, st(cEmber).Bold(true).Render("‹ "+label+" ›"))
		} else {
			tabs = append(tabs, st(cDim).Render("  "+label+"  "))
		}
	}
	row := strings.Join(tabs, st(cDim).Render("  "))
	width := max(lipgloss.Width(row), 40)
	for i := range microCount { // one width for every tool, so the panel keeps its size
		was := s.sel
		s.sel = i
		b, su, k := m.microLines(now)
		s.sel = was
		width = max(width, lipgloss.Width(b), lipgloss.Width(su), lipgloss.Width(k+" · ← → choose · Esc closes"))
	}
	big, sub, keys := m.microLines(now)
	hint := keys + " · ← → choose · Esc closes"
	if width > m.width-6 {
		width = max(m.width-6, 10)
		hint = keys + " · Esc"
	}
	center := func(style lipgloss.Style, text string) string {
		return style.Width(width).Align(lipgloss.Center).Render(text)
	}
	title := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Background(hex(bg)).
		Render(glowText(icon("  ", "◆  ")+"M I C R O", bg))
	body := lipgloss.JoinVertical(lipgloss.Center,
		title,
		center(st(cDim), ""),
		center(lipgloss.NewStyle().Background(hex(bg)), row),
		center(st(cDim), ""),
		center(st(cEmber).Bold(true), big),
		center(st(cStatusText), sub),
		center(st(cDim), ""),
		center(st(cDim).Italic(true), hint),
	)
	return stHelpBox.Background(hex(bg)).BorderBackground(hex(bg)).Padding(0, 2).Render(body)
}

// overlayMicro puts the panel at the bottom in the middle, its last row just
// above the time and weather line.
func (m *Model) overlayMicro(screen string) string {
	box := m.microBox()
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x, y := max(0, (m.width-bw)/2), max(1, m.height-3-bh)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(box).X(x).Y(y).Z(2),
	).Render()
}
