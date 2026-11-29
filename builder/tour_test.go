package main

import (
	"os"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// TestTour saves screenshots of the builder in its main states (SHOTS=folder), for looking at.
func TestTour(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("SHOTS not set")
	}
	r := newRig(t, "")
	r.settle()
	r.shot("t1-empty")
	// add a window from the palette: its form
	for _, it := range r.a.items {
		if it.Item.Brick == "window window open plan" {
			r.pointer(pointer.Press, centre(it.R))
			r.pointer(pointer.Release, centre(it.R))
			break
		}
	}
	r.frame()
	r.shot("t2-form")
	r2 := newRig(t, "write this is a very long line of words that goes on and on and on to see what happens at the edge of a card when it is long\nwrite score\nrepeat 3 times:\n  wirte hi\nopen a window called Painter, 520 by 420 in navy\nmake a button called paint saying Click at 20 20\nmake a canvas called board at 20 80, 320 by 240\nmake a text called title saying Dots at 360 20\nmake an input box called name at 360 60\n")
	r2.settle()
	r2.shot("t3-long-broken")
	r2.a.view = viewStage
	r2.frame()
	r2.shot("t4-stage")
	r2.pointer(pointer.Press, f32.Pt(float32(r2.a.stageAt.rect(r2.a.stageAt.st.Elements[0]).Min.X+5), float32(r2.a.stageAt.rect(r2.a.stageAt.st.Elements[0]).Min.Y+5)))
	r2.pointer(pointer.Release, f32.Pt(float32(r2.a.stageAt.rect(r2.a.stageAt.st.Elements[0]).Min.X+5), float32(r2.a.stageAt.rect(r2.a.stageAt.st.Elements[0]).Min.Y+5)))
	r2.frame()
	r2.shot("t5-element-chosen")
	r3 := newRigSized(t, testProgram, 1100, 700)
	r3.settle()
	r3.shot("t6-small")
}
