package main

// Running: a built program with a window runs as itself; one for the console gets a terminal. The live
// window (the top bar's LIVE WINDOW) is the program with its text border, rebuilt after every change
// that builds, floating beside the builder without taking the keys (the same as sy's builder).

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const previewRule = `hl.window_rule({ name = "brick-preview", match = { class = "^brick-preview$" }, float = true, no_initial_focus = true, move = "monitor_w-window_w-40 monitor_h-window_h-70" })`

func runProgram(program string, window bool) {
	dir := filepath.Dir(program)
	if window {
		cmd := exec.Command(program)
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if cmd.Start() == nil {
			go cmd.Wait()
		}
		return
	}
	args := []string{"@", "launch", "--type=os-window", "--cwd=" + dir, "--hold", "--title", filepath.Base(program), program}
	if exec.Command("kitten", args...).Run() != nil {
		cmd := exec.Command("kitty", "--hold", "--directory", dir, program)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if cmd.Start() == nil {
			go cmd.Wait()
		}
	}
}

var ruled bool

func (a *App) liveFollow(d map[string]any) {
	if !a.live {
		return
	}
	if !yes(d, "window") {
		a.liveStop()
		return
	}
	if yes(d, "ok") && a.liveShown != a.checked {
		a.liveShown = a.checked
		a.brick.Ask("preview", map[string]any{"text": a.prog.Text(), "path": a.prog.Path})
	}
}

func (a *App) liveStart(program string) {
	if !a.live || program == "" {
		return
	}
	a.liveStop()
	if !ruled && os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		ruled = true
		_ = exec.Command("hyprctl", "eval", previewRule).Run()
	}
	cmd := exec.Command(program)
	cmd.Dir = filepath.Dir(a.prog.Path)
	cmd.Env = append(os.Environ(), "BRICK_APP_ID=brick-preview")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		a.say("The live window couldn't start: " + err.Error())
		return
	}
	a.liveProc = cmd.Process
	go cmd.Wait()
}

func (a *App) liveStop() {
	if a.liveProc != nil {
		_ = syscall.Kill(-a.liveProc.Pid, syscall.SIGTERM)
		a.liveProc = nil
	}
}
