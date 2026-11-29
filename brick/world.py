"""The universe: the live map of what a program has, and the check that a brick fits.

The map is a plain list of things. Each has a type, an automatic name, and maybe what you called it and
where it lives:
    console 1   console
    window 1    window
    button 1    button    called: start    lives in: window 1
    name 1      name      called: score

Checking is literal, like Lego studs and sockets. No AI.
  1. A brick is about to be built.
  2. Its 'needs' come from brickbook.txt.
  3. The map is searched for a thing of each needed type (families count: a button is a gui element).
  4. Found: the brick fits, and that thing is what it works on (the one the words name, else the newest).
  5. Not found: the world adds its default for that type if it has one (the window), else the brick is
     refused and told what to make first.
Every built brick is a move: the moves, in order, are the program's history (logged by brick.py for training).
"""
import json
import os
import time

import brickbook
from expressions import Problem

DEFAULTS = {"console": "the console a program runs in", "window": "brick's own window"}
FIRST = {"gui element": "a button, like: make a button called start",
         "canvas": "a canvas, like: make a canvas called board 400 by 300",
         "list": "a list, like: make a list called pets",
         "name": "it, like: set score to 0",
         "stored value": "it, like: set score to 0",
         "sprite": "one, like: the player is a green square 24 by 24",
         "pool": "a kind, like: bullets are yellow dots 6 by 6 (or: a star has x and y)"}
LOG = os.path.expanduser("~/.local/share/symbolizer/brick/moves.log")


class Thing:
    def __init__(self, kind, name, called=None, lives_in=None, line=0):
        self.kind, self.name, self.called, self.lives_in = kind, name, called, lives_in
        self.made_on = line                # the line whose brick made it (0: it was there from the start)

    def line(self):
        out = f"{self.name:<12} {self.kind:<10}"
        if self.called:
            out += f" called: {self.called}"
        if self.lives_in:
            out += f"    lives in: {self.lives_in}"
        return out.rstrip()


class World:
    def __init__(self, kind="console"):
        self.kind = kind
        self.things = []
        self.moves = []                    # {"number", "line", "brick", "words", "said", "uses", "made", "inside"}
        self.assumed = []                  # defaults the world added: "window 1"
        self.building = []                 # the moves being built, innermost last: what's added is what it made
        self.add("console")

    # ---- the map ----

    def add(self, kind, called=None, lives_in=None):
        """A new thing, named automatically: 'button 3'. One you call by a name it already has is the same thing."""
        for thing in self.things:
            if thing.kind == kind and (called is None and kind in DEFAULTS or called and thing.called == called):
                return thing
        number = sum(thing.kind == kind for thing in self.things) + 1
        thing = Thing(kind, f"{kind} {number}", called, lives_in, self.building[-1]["line"] if self.building else 0)
        self.things.append(thing)
        if self.building:
            self.building[-1]["made"].append(thing.name)
        return thing

    def find(self, kind, words=""):
        """The thing of this kind the words name ('make red turn orange': the button called red), else the
        newest one, families counted. None if there's none."""
        said = f" {words.lower()} "
        found = [thing for thing in self.things if brickbook.is_a(thing.kind, kind)]
        named = [thing for thing in found if thing.called and f" {thing.called.lower()} " in said]
        return (named or found or [None])[-1]

    def listing(self):
        return "\n".join(thing.line() for thing in self.things)

    # ---- bricks ----

    def check(self, name, words=""):
        """Does brick `name` fit now? Returns what it works on ({need: thing name}); adds a default when that's
        what's missing; raises Problem when it can't fit."""
        brick = brickbook.get(name)
        if brick is None:
            return {}
        uses = {}
        for need in brick.needs:
            thing = self.find(need, words)
            if thing is None and need in DEFAULTS:
                thing = self.add(need)
                self.assumed.append(thing.name)
            if thing is None:
                raise Problem(f"'{name}' needs {_a(need)} first. Make {FIRST.get(need, _a(need))}")
            uses[need] = thing.name
        return uses

    def fits(self):
        """The bricks that fit the world as it is now: what a builder offers (pieces left out)."""
        return [b.name for b in brickbook.bricks() if not b.piece and
                all(self.find(need) or need in DEFAULTS for need in b.needs)]

    def move(self, line, name, words, uses, said=""):
        """A brick that fits is about to be built: it's a move. Call built() once it's done, or undo().
        words: the direction as brick read it; said: the whole line as it was typed. A move made while a
        brick that holds others is being built (a loop, an 'if', an event) is inside that one."""
        move = {"number": len(self.moves) + 1, "line": line, "brick": name, "words": words, "said": said,
                "uses": uses, "made": [], "inside": self.building[-1]["number"] if self.building else None}
        self.moves.append(move)
        self.building.append(move)

    def built(self, name):
        """The brick is built. A default thing it creates (the window) is on the map now, if code didn't add it."""
        brick = brickbook.get(name)
        for kind in brick.creates if brick else ():
            if kind in DEFAULTS and not self.find(kind):
                self.add(kind)
        self.building.pop()

    def undo(self):
        """The brick being built couldn't be: it isn't a move, nor is anything made inside it."""
        move = self.building.pop()
        del self.moves[move["number"] - 1:]

    def log(self, program, path=LOG):
        """Add this build's moves to the move log, one JSON line per move, for learning words -> moves later."""
        if not self.moves or os.environ.get("BRICK_MOVES") == "off":       # the tests turn it off
            return
        os.makedirs(os.path.dirname(path), exist_ok=True)
        stamp = time.strftime("%Y-%m-%d %H:%M:%S")
        with open(path, "a", encoding="utf-8") as f:
            for move in self.moves:
                f.write(json.dumps({"time": stamp, "program": program, "world": self.kind, **move}) + "\n")


def _a(kind):
    return ("an " if kind[0] in "aeiou" else "a ") + kind
