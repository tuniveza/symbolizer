"""The 2D game world: a game loop, sprites, held keys, things that come and go, and collisions.

  make a game called Space, 480 by 360 in black     the window and its screen; a frame every 16 ms
  the player is a green square 24 by 24 at 228 320   a sprite that stays: player x, player y, kept on the screen
  bullets are yellow dots 6 by 6                     things that come and go (a kind: kinds.py)
  enemies are red circles 24 by 24
  the arrow keys move the player 5                   (or: left and right move the player 5, wasd ...)
  every bullet moves up 8                            each frame; one that leaves the screen is removed
  when space is pressed, make a bullet at the player
  every frame:                                       your own lines, each frame
    if a random number from 1 to 30 is 1, make an enemy at a random number from 0 to 456 and 0
  when a bullet touches an enemy:                    each frame, every pair that overlaps
    remove that bullet
    remove that enemy
    add 1 to score
  when the player touches an enemy, stop
  show score                                         at the top left, kept up to date

It is a layer on brick's own language: each sentence becomes brick lines built in its place (the window, the
canvas, names, kinds, 'for each', drawing), and the frame is one routine run every 16 ms: your 'every frame'
lines, the keys, the movers, the collisions, the edges, then the whole screen drawn again.
A sprite's place is its top left corner; two things touch when their boxes overlap.
"""
import re

from expressions import Problem

FRAME_MS = 16
SHAPE = {"square": "square", "box": "square", "rectangle": "square", "block": "square", "circle": "circle",
         "ball": "circle", "oval": "oval", "disc": "circle", "dot": "dot", "spot": "dot"}
STEP = {"up": ("y", -1), "down": ("y", 1), "left": ("x", -1), "right": ("x", 1)}
KEYS = {"arrow keys": [("left", "x", -1), ("right", "x", 1), ("up", "y", -1), ("down", "y", 1)],
        "arrows": [("left", "x", -1), ("right", "x", 1), ("up", "y", -1), ("down", "y", 1)],
        "wasd": [("a", "x", -1), ("d", "x", 1), ("w", "y", -1), ("s", "y", 1)],
        "left and right": [("left", "x", -1), ("right", "x", 1)],
        "left and right keys": [("left", "x", -1), ("right", "x", 1)],
        "up and down": [("up", "y", -1), ("down", "y", 1)]}
CANVAS = "zzgame"

GAME = re.compile(r"^(?:make|start|create|open) a game(?: called ([^,]+?))?(?:,?\s*(\d+) by (\d+))?(?: in ([a-z ]+?))?\.?$", re.I)
SPRITE = re.compile(r"^(?:the |a |an )?([a-z]\w*) is (?:a |an )?(?:([a-z ]+?) )?(" + "|".join(SHAPE) +
                    r")(?: (\d+) by (\d+))?(?: at (-?\d+) (-?\d+))?\.?$", re.I)
LOOK = re.compile(r"^([a-z]+) are (?:([a-z ]+?) )?(" + "|".join(SHAPE) + r")e?s(?: (\d+) by (\d+))?\.?$", re.I)
CONTROL = re.compile(r"^(?:the )?(" + "|".join(sorted(KEYS, key=len, reverse=True)) +
                     r") (?:move|moves|control|controls) (?:the )?([a-z]\w*)(?: by)?(?: (\d+))?\.?$", re.I)
MOVER = re.compile(r"^(?:every|each) ([a-z]\w*) moves? (up|down|left|right)(?: by)? (\d+)\.?$", re.I)
FRAME = re.compile(r"^(?:every|each|on every|on each) frame\s*[:,]?\s*(.*)$", re.I)
TOUCH = re.compile(r"^when (?:a |an |the )?([a-z]\w*) (?:touches|hits|bumps into|meets) (?:a |an |the )?([a-z]\w*)"
                   r"\s*[:,]?\s*(.*)$", re.I)
PRESS = re.compile(r"^when (?:the )?([a-z0-9]+)(?: key| arrow)? is pressed\s*[:,]?\s*(.*)$", re.I)
SHOW = re.compile(r"^show (?:the )?([a-z]\w*)(?: at the (top|bottom)(?: (left|right))?)?\.?$", re.I)
PATTERNS = (GAME, SPRITE, LOOK, CONTROL, MOVER, FRAME, TOUCH, SHOW)


def singular(word):
    if word.endswith("ies"):
        return word[:-3] + "y"
    if word.endswith(("ches", "shes", "sses", "xes")):
        return word[:-2]
    return word[:-1] if word.endswith("s") else word


def game_words(text):
    """A game program's own words: lines that use them, and game sentences, stay as typed (the brain can't
    know them). None when the text isn't a game."""
    lines = [line.strip() for line in text.split("\n")]
    if not any(GAME.match(line) for line in lines):
        return None
    out = set()
    for line in lines:
        for pattern in (SPRITE, LOOK):
            found = pattern.match(line)
            if found:
                name = found[1].lower()
                out |= {name, singular(name), name + "s"}
    return out


def game_line(line):
    return any(p.match(line.strip()) for p in PATTERNS) or bool(PRESS.match(line.strip()))


class Sprite:
    def __init__(self, name, colour, shape, w, h, comes_and_goes):
        self.name, self.colour, self.shape, self.w, self.h = name, colour, SHAPE[shape], w, h
        self.comes_and_goes = comes_and_goes


class Game:
    def __init__(self, w, h):
        self.w, self.h = w, h
        self.sprites = {}           # name -> Sprite: the player (stays) and bullet (a kind: comes and goes)
        self.frames = []            # your 'every frame' lines (closures that build them)
        self.controls = []          # (sprite, [(key, axis, sign)], step)
        self.movers = []            # (kind, axis, amount)
        self.touches = []           # (a, b, closure)
        self.presses = []           # (key code, closure)
        self.shows = []             # (name, element)


class Games:
    def games_setup(self):
        self.game = None

    # ---- the sentences ----

    def read_game(self, line, block):
        """A game sentence: built (or noted for the frame), True. Anything else: False."""
        line = line.strip()
        found = GAME.match(line)
        if found:
            return self.brick("game", lambda: self.make_game(found)) or True
        if self.game is None:
            return False
        for pattern, maker, name in ((SPRITE, self.make_sprite, "sprite"), (LOOK, self.make_look, "sprites"),
                                     (CONTROL, self.add_control, "controls"), (MOVER, self.add_mover, "mover"),
                                     (SHOW, self.add_show, "show")):
            found = pattern.match(line)
            if found and (pattern is not SPRITE or self.colour_or_none(found[2])):
                self.brick(name, lambda: maker(found))
                return True
        for pattern, name in ((FRAME, "every frame"), (TOUCH, "touches"), (PRESS, "when pressed")):
            found = pattern.match(line)
            if not found:
                continue
            if pattern is PRESS and found[1].lower() not in self.held_keys():
                return False                          # "when start is pressed": a button
            rest = found.groups()[-1].strip()
            if not rest and not block:
                raise Problem("What should happen then? Put it after a comma, or on the lines below, indented.")
            number = self.line_number                  # built later, in the frame: on its own line still
            run = (lambda rest=rest: self.compile_line(rest, block)) if rest else block
            body = lambda run=run, number=number: (setattr(self, "line_number", number), run())
            self.took_block = bool(block)                 # its lines are built in the frame, not here
            self.brick(name, lambda: self.note_rule(pattern, found, body), holds=False)
            return True
        return False

    def held_keys(self):
        from bitwords import HELD_KEYS
        return HELD_KEYS

    def colour_or_none(self, words):
        from actions import colour_words
        return words is None or words.lower() in colour_words() or words.lower() in ("big", "small", "little")

    def make_game(self, found):
        if self.game is not None:
            raise Problem("There's a game already. A program has one game.")
        title, w, h, colour = found[1] or "Game", int(found[2] or 480), int(found[3] or 360), found[4]
        look = f" in {colour}" if colour else " in black"
        self.quiet(f"open a window called {title.strip()}, {w} by {h}{look}")
        self.quiet(f"make a canvas called {CANVAS} at 0 0, {w} by {h}{look}")
        self.game = Game(w, h)

    def make_sprite(self, found):
        name, colour, shape = found[1].lower(), (found[2] or "white").lower(), found[3].lower()
        w, h = int(found[4] or 24), int(found[5] or found[4] or 24)
        x, y = found[6] or (self.game.w - w) // 2, found[7] or (self.game.h - h) // 2
        if name in self.game.sprites:
            raise Problem(f"There's a {name} already. Give this one another name.")
        self.game.sprites[name] = Sprite(name, colour, shape, w, h, False)
        self.world.add("sprite", called=name, lives_in=self.world.find("window").name)
        self.quiet(f"set {name}_x to {x}")
        self.quiet(f"set {name}_y to {y}")

    def make_look(self, found):
        kinds, colour, shape = found[1].lower(), (found[2] or "white").lower(), found[3].lower()
        name = singular(kinds)
        w, h = int(found[4] or 8), int(found[5] or found[4] or 8)
        if name not in self.kinds:
            self.make_kind(name, ["x", "y"])
        elif not {"x", "y"} <= set(self.kinds[name].fields):
            raise Problem(f"A {name} needs an x and a y to be drawn: a {name} has x, y ...")
        self.game.sprites[name] = Sprite(name, colour, shape, w, h, True)

    def add_control(self, found):
        keys, name, step = found[1].lower(), found[2].lower(), int(found[3] or 4)
        self.sprite(name, still=True)
        self.game.controls.append((name, KEYS[keys], step))

    def add_mover(self, found):
        name, way, amount = found[1].lower(), found[2].lower(), int(found[3])
        sprite = self.game.sprites.get(name) or self.game.sprites.get(singular(name))
        if sprite is None:
            raise Problem(f"I don't know a {name} to move yet. Say what it looks like first, like: "
                          f"{name}s are yellow dots 6 by 6")
        axis, sign = STEP[way]
        self.game.movers.append((sprite.name, axis, sign * amount))

    def add_show(self, found):
        name = found[1].lower()
        place = {"top": "at 10 18", "bottom": "10 from the left and 18 from the bottom"}.get((found[2] or "top").lower())
        if (found[3] or "").lower() == "right":
            place = place.replace("at 10 18", "10 from the right and 18 from the top").replace("from the left", "from the right")
        element = f"zzshow{len(self.game.shows) + 1}"
        self.quiet(f'make a text called {element} saying "{name}" {place} in white')
        self.game.shows.append((name, element))

    def note_rule(self, pattern, found, body):
        if pattern is FRAME:
            self.game.frames.append(body)
        elif pattern is PRESS:
            self.game.presses.append((self.held_keys()[found[1].lower()], body))
        else:
            a, b = self.sprite(found[1].lower()), self.sprite(found[2].lower())
            if a.name == b.name:
                raise Problem("Two of the same kind touching isn't ready yet: say which two kinds.")
            self.game.touches.append((a, b, body))

    def sprite(self, name, still=False):
        sprite = self.game.sprites.get(name) or self.game.sprites.get(singular(name))
        if sprite is None:
            raise Problem(f"I don't know what a {name} looks like yet. Say it first, like: the {name} is a green "
                          f"square 24 by 24")
        if still and sprite.comes_and_goes:
            raise Problem(f"The keys move one thing that stays, like the player, not every {name}.")
        return sprite

    def quiet(self, text):
        """Build brick lines for a game sentence: part of its brick, not moves of their own."""
        saved = getattr(self, "in_brick", False)
        self.in_brick = True
        try:
            self.compile_line(text)
        finally:
            self.in_brick = saved

    # ---- the frame ----

    def game_finish(self):
        """At the end of the program: the frame routine, run every 16 ms."""
        g = self.game
        if g is None:
            return
        saved = getattr(self, "in_brick", False)
        self.in_brick = True                  # the frame's own code isn't a move: only your lines in it are
        try:
            label = self.gui_routine(self.game_frame, ("every", FRAME_MS))
            self.gui_store_handler(("every", FRAME_MS), label)
        finally:
            self.in_brick = saved

    def game_frame(self):
        g = self.game
        for body in g.frames:                         # your own lines first
            self.yours(body)
        for code, body in g.presses:                  # a key that went down since the last frame
            key = next(k for k, c in self.held_keys().items() if c == code)
            self.game_if(f"{key} was pressed", lambda body=body: self.yours(body))
        for name, keys, step in g.controls:
            for key, axis, sign in keys:
                verb = f"add {step} to" if sign > 0 else f"take {step} from"
                self.quiet(f"if {key} is held, {verb} {name}_{axis}")
        for name, axis, amount in g.movers:
            sprite = g.sprites[name]
            verb = f"add {amount} to" if amount > 0 else f"take {-amount} from"
            if sprite.comes_and_goes:
                self.quiet(f"for each {name}, {verb} its_{axis}")
            else:
                self.quiet(f"{verb} {name}_{axis}")
        for a, b, body in g.touches:
            self.game_touch(a, b, body)
        for sprite in g.sprites.values():             # the edges: one that stays is kept on the screen,
            if not sprite.comes_and_goes:             # one that comes and goes is gone once it's off it
                n = sprite.name
                self.quiet(f"if {n}_x is less than 0, set {n}_x to 0")
                self.quiet(f"if {n}_y is less than 0, set {n}_y to 0")
                self.quiet(f"if {n}_x is more than {g.w - sprite.w}, set {n}_x to {g.w - sprite.w}")
                self.quiet(f"if {n}_y is more than {g.h - sprite.h}, set {n}_y to {g.h - sprite.h}")
        for sprite in g.sprites.values():
            if sprite.comes_and_goes:
                self.game_each(sprite.name, lambda s=sprite: self.quiet(
                    f"if its_x is less than {-s.w} or its_x is more than {g.w} or its_y is less than {-s.h} or "
                    f"its_y is more than {g.h}, remove that {s.name}"))
        self.quiet(f"clear {CANVAS}")                 # and the whole screen again
        for sprite in g.sprites.values():
            if sprite.comes_and_goes:
                self.game_each(sprite.name, lambda s=sprite: self.quiet(self.draw(s, "its_x", "its_y")))
            else:
                self.quiet(self.draw(sprite, f"{sprite.name}_x", f"{sprite.name}_y"))
        for name, element in g.shows:
            self.quiet(f'set the text of {element} to "{name} " joined with {name}')

    def yours(self, body):
        """Your own lines inside the frame: moves of their own (on their own lines)."""
        saved = self.in_brick
        self.in_brick = False
        try:
            body()
        finally:
            self.in_brick = saved

    def draw(self, s, x, y):
        size = f", {s.w} by {s.h}" if s.shape != "dot" or s.w > 1 else ""
        return f"draw a {s.shape} on {CANVAS} at {x} and {y}{size} in {s.colour}"

    def game_each(self, name, inner):
        """for each <kind>: inner (built by code, so the frame's own lines aren't read as English twice)."""
        self.for_each(name, ("kind", name), inner)

    def game_if(self, check, body):
        from expressions import read_condition
        from reader import words_of
        self.choose(read_condition(words_of(check), self.kind_of), body)

    def game_touch(self, a, b, body):
        """Every pair of a and b that overlap (boxes, top left corners): body, with that one of each."""
        mine = body
        body = lambda: self.yours(mine)
        def overlap(ax, ay, bx, by):
            return (f"{ax} is less than {bx} plus {b.w} and {bx} is less than {ax} plus {a.w} and "
                    f"{ay} is less than {by} plus {b.h} and {by} is less than {ay} plus {a.h}")
        if not a.comes_and_goes and not b.comes_and_goes:
            return self.game_if(overlap(f"{a.name}_x", f"{a.name}_y", f"{b.name}_x", f"{b.name}_y"), body)
        if not a.comes_and_goes or not b.comes_and_goes:
            still, moving = (a, b) if not a.comes_and_goes else (b, a)
            sx, sy = f"{still.name}_x", f"{still.name}_y"
            return self.game_each(moving.name, lambda: self.game_if(overlap(*(
                (sx, sy, "its_x", "its_y") if still is a else ("its_x", "its_y", sx, sy))), body))

        def outer():
            loop = self.kind_loops[-1]
            self.quiet(f"set zz{a.name}_x to its_x")
            self.quiet(f"set zz{a.name}_y to its_y")

            def inner():
                self.game_if(overlap(f"zz{a.name}_x", f"zz{a.name}_y", "its_x", "its_y"), body)
                self.game_leave_if_removed(loop)
            self.game_each(b.name, inner)
        self.game_each(a.name, outer)

    def game_leave_if_removed(self, loop):
        """In the inner loop of a pair: once the outer one is removed, it touches nothing more."""
        from asm import NOT_EQUAL, RCX
        a = self.a
        a.address(RCX, loop[3])
        a.load(RCX, RCX)
        a.op("test", RCX, RCX)
        a.jump_if(NOT_EQUAL, self.loop_ends[-1])
