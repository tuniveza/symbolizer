"""Tests for the 2D game world (game.py): every game runs on a fake Wayland desktop (wayland_stub), keys and all.

Usage: python3 tests/test_game.py
"""
import os
import subprocess
import sys
import time

from terminal import folder
from compiler import Compiler  # noqa: E402 (terminal finds brick)
from expressions import Problem  # noqa: E402
from wayland_stub import Stub  # noqa: E402

SPACE = """make a game called Space, 480 by 360 in black
set score to 0
the player is a green square 24 by 24 at 228 320
bullets are yellow dots 6 by 6
enemies are red circles 24 by 24
the arrow keys move the player 5
every bullet moves up 8
every enemy moves down 2
when space is pressed, make a bullet at the player
make an enemy at 100 and 0
make an enemy at 300 and 40
when a bullet touches an enemy:
  remove that bullet
  remove that enemy
  add 1 to score
when the player touches an enemy, stop
show score
"""


def green(p):
    return (p >> 8 & 255) > 150 and (p >> 16) < 100 and (p & 255) < 100


def red(p):
    return (p >> 16) > 180 and (p >> 8 & 255) < 80 and (p & 255) < 80


def yellow(p):
    return (p >> 16) > 180 and (p >> 8 & 255) > 180 and (p & 255) < 80


class Game:
    def __init__(self, text, size=(480, 360)):
        self.size = size
        where = folder()
        program = Compiler(os.path.join(where, "mywords.txt"), lambda q: "no").compile(text)
        self.path = os.path.join(where, "game")
        with open(self.path, "wb") as f:
            f.write(program)
        os.chmod(self.path, 0o755)
        self.stub = Stub().start()
        self.process = subprocess.Popen([self.path], env=self.stub.env, stdout=subprocess.PIPE,
                                        stderr=subprocess.STDOUT)
        self.stub.wait_frames(1, 8)
        time.sleep(0.25)

    def find(self, test):
        """Where the first pixel of a colour is (left, top), and how many there are, else None."""
        pts = [(x, y) for y in range(0, self.size[1], 2) for x in range(0, self.size[0], 2) if test(self.stub.pixel(x, y))]
        return (min(p[0] for p in pts), min(p[1] for p in pts), len(pts)) if pts else None

    def finish(self):
        try:
            self.stub.close()                       # the window's close button
        except OSError:
            pass                                    # it had ended already
        try:
            self.process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.process.kill()
            self.process.wait()
        self.stub.stop()


def test_held_keys_move_the_player_and_the_edges_stop_it():
    g = Game(SPACE)
    try:
        start = g.find(green)
        assert start[:2] == (228, 320), start
        g.stub.hold("left")
        time.sleep(0.3)
        g.stub.hold("left", False)
        moved = g.find(green)
        assert 228 - 120 < moved[0] < 228 - 40, moved
        time.sleep(0.2)
        assert g.find(green)[0] == moved[0], "let go: it stops"
        g.stub.hold("right")
        time.sleep(3)
        g.stub.hold("right", False)
        assert g.find(green)[0] == 456, g.find(green)              # 480 - 24: kept on the screen
    finally:
        g.finish()


def test_a_tap_fires_and_a_hit_scores():
    g = Game(SPACE)
    try:
        g.stub.hold("left")
        time.sleep(0.42)
        g.stub.hold("left", False)
        time.sleep(0.05)
        x = g.find(green)[0]
        assert 80 < x < 115, x                                       # under the enemy at 100
        g.stub.key(" ")                                              # a short tap, between two frames
        time.sleep(0.12)
        bullet = g.find(yellow)
        assert bullet and abs(bullet[0] - (x + 9)) <= 4, bullet       # from the player's middle
        time.sleep(1.0)
        left = g.find(red)
        assert left and left[0] >= 290 and left[2] < 150, left       # the enemy at 100 is gone, one is left
        assert g.find(yellow) is None, "the bullet went with it"
        g.stub.save_png(os.path.join(folder(), "space.png"))
    finally:
        g.finish()


def test_touching_an_enemy_stops_the_game():
    g = Game(SPACE.replace("make an enemy at 100 and 0", "make an enemy at 228 and 250"))
    try:
        g.process.wait(timeout=5)                                    # it falls onto the player: stop
        assert g.process.returncode == 0
    finally:
        g.finish()


def test_off_the_screen_is_gone_and_every_frame_runs():
    g = Game("make a game 200 by 200\nset t to 0\nbullets are yellow dots 6 by 6\nevery bullet moves up 8\n"
             "make a bullet at 100 and 150\nevery frame:\n  add 1 to t\nshow t\n", size=(200, 200))
    try:
        assert g.find(yellow)
        time.sleep(0.6)
        assert g.find(yellow) is None, "past the top it's removed"
    finally:
        g.finish()


def test_refusals():
    for text, message in [("make a game\nevery 2 seconds, write hi", "A game already runs every frame"),
                          ("make a game\nthe arrow keys move the ship 5", "needs a sprite first. Make one, like: the player is"),
                          ("make a game\nevery rock moves down 2", "I don't know a rock to move")]:
        try:
            Compiler(os.path.join(folder(), "mywords.txt"), lambda q: "no").compile(text)
        except Problem as problem:
            assert message in str(problem), str(problem)
        else:
            raise AssertionError(f"{text!r} should have been refused")


def test_the_moves():
    c = Compiler(os.path.join(folder(), "mywords.txt"), lambda q: "no")
    c.compile(SPACE)
    bricks = [m["brick"] for m in c.world.moves]
    for name in ("game", "sprite", "sprites", "controls", "mover", "when pressed", "touches", "show"):
        assert name in bricks, (name, bricks)
    assert "set" in bricks and "spawn" in bricks


if __name__ == "__main__":
    tests = [value for name, value in list(globals().items()) if name.startswith("test_")]
    failed = 0
    for test in tests:
        try:
            test()
            print(f"passed: {test.__name__}")
        except Exception as problem:
            failed += 1
            print(f"FAILED: {test.__name__}: {type(problem).__name__}: {problem}")
    print(f"{len(tests) - failed} of {len(tests)} tests passed.")
    sys.exit(1 if failed else 0)
