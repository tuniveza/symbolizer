package main

import (
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

// reload_self.go — sy starts again as the newest build, in the same kitty
// window, with the same session (owner asked, 11 Dec 2026: "always reopen
// properly sy to the new version after each change").
//
//	pkill -USR1 -x sy     every running sy saves, closes and starts again
//
// What is open comes back as on any start (the session stays open); a
// program run with F5 is stopped, as when sy closes.

var reloading atomic.Bool

// reloadOnSignal: SIGUSR1 closes p the ordinary way, and marks it to start again.
func reloadOnSignal(p *tea.Program) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGUSR1)
	go func() {
		<-ch
		reloading.Store(true)
		p.Quit()
	}()
}

// reloadSelf runs the program file again in this process (the new build, if
// it was rebuilt), with the same arguments, back in session.
func reloadSelf(session string) {
	exe, err := os.Executable() // Go drops the " (deleted)" a rebuilt file leaves
	if err != nil {
		fmt.Fprintln(os.Stderr, "sy: could not start again: "+err.Error())
		return
	}
	env := os.Environ()
	if session != "" {
		env = append(env, "SY_RELOAD_SESSION="+session)
	}
	err = syscall.Exec(exe, os.Args, env)
	fmt.Fprintln(os.Stderr, "sy: could not start again: "+err.Error())
}
