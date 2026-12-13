package main

import (
	"hash/fnv"
	"os"
	"runtime/debug"
	"strings"
)

// buildNumber names the build that is running, for the status bar and
// sy --version: the commit it was built from (Go stamps it in when sy is
// built in its git folder). Built with changes not yet committed, the
// commit gets a + and the time the program file was made, so each new
// build shows a new number. Empty when Go stamped nothing (go test).
var buildNumber = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, modified := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return ""
	}
	n := "build " + rev[:min(7, len(rev))]
	if modified {
		n += "+"
		if exe, err := os.Executable(); err == nil {
			if st, err := os.Stat(exe); err == nil {
				n += " " + st.ModTime().Format("2 Jan 15:04")
			}
		}
	}
	return n
}()

// buildName is the running build's name, in the middle of the status bar
// (the owner asked, 12 Dec 2026: "come up with build names and show it in
// the bottom status bar in the center"): two plain words, a colour and an
// animal, picked from the build number, so the same build always has the
// same name and each new build a new one. Empty when buildNumber is.
var buildName = nameFor(buildNumber)

var buildColours = strings.Fields("Amber Ash Azure Berry Black Blue Brass Bronze Brown Clay Copper Coral " +
	"Cream Crimson Cyan Ember Forest Frost Gold Green Grey Honey Indigo Iron Ivory Jade " +
	"Lemon Lilac Lime Maple Mint Moss Navy Ochre Olive Orange Peach Pearl Pine Plum " +
	"Red Rose Ruby Rust Sage Salt Sand Silver Sky Slate Snow Steel Stone Storm Teal Tin " +
	"Violet White Wine Yellow")

var buildAnimals = strings.Fields("Badger Bear Beaver Bee Bison Crane Crow Deer Dove Duck Eagle Falcon " +
	"Ferret Finch Fox Frog Gecko Goat Goose Hare Hawk Heron Horse Ibis Koala Lark " +
	"Lemur Lion Lynx Magpie Marten Mole Moose Moth Newt Otter Owl Panda Parrot Pike " +
	"Puffin Quail Rabbit Raven Robin Salmon Seal Shrew Sloth Snail Sparrow Stork Swan Tiger " +
	"Toad Trout Turtle Viper Walrus Whale Wolf Wren Yak Zebra")

func nameFor(number string) string {
	if number == "" {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(number))
	n := h.Sum32()
	return buildColours[n%uint32(len(buildColours))] + " " + buildAnimals[(n/uint32(len(buildColours)))%uint32(len(buildAnimals))]
}
