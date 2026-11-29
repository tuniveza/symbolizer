package main

// brick builder: a GPU window for building programs (and game engines) with brick, by hand.
//
//	brick-builder game.txt
//
// It edits the same English .txt that sy's brick mode does: open both and they follow each other.
// It runs on the NVIDIA card when there is one (the same switches as prime-run), with Vulkan.

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "brick builder: give it a brick program, like: brick-builder game.txt")
		os.Exit(1)
	}
	onTheBigCard()
	path, _ := filepath.Abs(os.Args[1])
	app.ID = "brick-builder"
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Brick Builder — "+filepath.Base(path)), app.Size(unit.Dp(1560), unit.Dp(940)),
			app.MinSize(unit.Dp(1100), unit.Dp(700)), app.Maximized.Option()) // the whole screen, never a squeezed tile
		a, err := newApp(path, w.Invalidate)
		if err != nil {
			fmt.Fprintln(os.Stderr, "brick builder:", err)
			os.Exit(1)
		}
		a.quit = func() { w.Perform(system.ActionClose) }
		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				a.prog.Save()
				a.liveStop()
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				a.Layout(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}

// onTheBigCard: start again with the NVIDIA card's switches (prime-run's), if it's there and not chosen yet.
func onTheBigCard() {
	if os.Getenv("__NV_PRIME_RENDER_OFFLOAD") != "" || os.Getenv("BRICK_BUILDER_ANY_GPU") != "" {
		return
	}
	if _, err := os.Stat("/usr/share/vulkan/icd.d/nvidia_icd.json"); err != nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	env := append(os.Environ(), "__NV_PRIME_RENDER_OFFLOAD=1", "__VK_LAYER_NV_optimus=NVIDIA_only",
		"__GLX_VENDOR_LIBRARY_NAME=nvidia")
	_ = syscall.Exec(exe, os.Args, env)
}
