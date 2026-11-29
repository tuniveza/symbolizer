"""Tests for the brick book (brickbook.txt) and the universe (world.py).

Every brick in the book is tried: its program is built, the brick must really be used, and when the book says
what it prints, the program runs in a pseudo-terminal and must print exactly that.

Usage: python3 tests/test_brickbook.py
"""
import ast
import json
import os
import re
import sys
import tempfile

from terminal import folder, run
import brickbook  # noqa: E402 (terminal finds brick)
from actions import Actions  # noqa: E402
from asm import Asm  # noqa: E402
from bitwords import EVENT_BRICKS  # noqa: E402
from compiler import Compiler  # noqa: E402
from expressions import Problem  # noqa: E402
from world import World  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))
ANSI = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07]*\x07|[\x07]")


def brick_names():
    """Every brick name the compiler can give a direction (see Compiler.brick)."""
    names = {getattr(Actions, n).__name__[3:] for n in dir(Actions) if n.startswith("do_")}
    names |= {"wait", "set", "write", "disappear", "your word"}
    names |= {"repeat", "forever", "repeat while", "repeat until", "for each", "if"} | set(EVENT_BRICKS.values())
    names |= {"kind", "spawn", "remove one"}
    names |= {"game", "sprite", "sprites", "controls", "mover", "every frame", "touches", "when pressed", "show"}
    with open(os.path.join(os.path.dirname(HERE), "bitwords.py"), encoding="utf-8") as f:
        tree = ast.parse(f.read())
    for node in ast.walk(tree):                         # the window phrases: readers that hand back a plan
        if not isinstance(node, ast.FunctionDef):
            continue
        inner = {n.name for n in node.body if isinstance(n, ast.FunctionDef)}
        for r in ast.walk(node):
            if isinstance(r, ast.Return) and (isinstance(r.value, ast.Lambda) or
                                              isinstance(r.value, ast.Name) and r.value.id in inner):
                names.add("window " + node.name.replace("read_", "").replace("gui_", "").replace("_", " "))
                break
    return names


def build_lines(text, where):
    compiler = Compiler(os.path.join(where, "mywords.txt"), lambda question: "no")
    program = compiler.compile(text)
    path = os.path.join(where, "program")
    with open(path, "wb") as f:
        f.write(program)
    os.chmod(path, 0o755)
    return compiler, path


def test_every_brick_is_in_the_book():
    missing = sorted(brick_names() - {b.name for b in brickbook.bricks()})
    assert not missing, f"no entry in brickbook.txt for: {missing}"


def test_every_frozen_brick_lays():
    for brick in brickbook.bricks():
        if brick.frozen():
            holes = dict.fromkeys(re.findall(r"<(\w+):|@(\w+)", brick.bytes), "x")
            holes = {name: "x" for pair in holes for name in pair if name}
            brickbook.lay(Asm(), brick.name, holes)


def test_every_brick_works():
    problems = []
    for brick in brickbook.bricks():
        if brick.piece or brick.example in ("", "-"):
            continue
        where = folder()
        try:
            compiler, path = build_lines(brick.example.replace(" / ", "\n"), where)
        except Problem as problem:
            problems.append(f"{brick.name}: didn't build: {problem}")
            continue
        used = {move["brick"] for move in compiler.world.moves}
        if brick.name not in used:
            problems.append(f"{brick.name}: its program used {sorted(used)}, not {brick.name}")
            continue
        if brick.prints in (None, "-"):
            continue
        try:
            screen, code, _ = run(path, seconds=5)
        except Exception as problem:
            problems.append(f"{brick.name}: didn't finish: {type(problem).__name__}")
            continue
        got = [line.rstrip() for line in ANSI.sub("", screen).strip("\n").split("\n")]
        want = [line.strip() for line in brick.prints.split("/")]
        if code != 0 or got != want:
            problems.append(f"{brick.name}: printed {got} (exit {code}), the book says {want}")
    assert not problems, "\n    " + "\n    ".join(problems)


def test_the_universe_checks_needs():
    world = World()
    assert world.find("console").name == "console 1"
    try:
        world.check("window draw plan")
        raise AssertionError("drawing with no canvas should be refused")
    except Problem as problem:
        assert "needs a canvas first" in str(problem), problem
    assert world.check("window make") == {"window": "window 1"}          # the window is a default
    assert world.assumed == ["window 1"]
    assert "window change" not in world.fits()                           # nothing to change yet
    world.add("button", called="start", lives_in="window 1")
    assert world.check("window change") == {"gui element": "button 1"}   # a button is a gui element
    assert "window change" in world.fits()


def test_the_map_and_the_moves():
    compiler, _ = build_lines("set score to 5\nopen a window\nmake a button called start\nwrite score",
                              folder())
    lines = compiler.world.listing().splitlines()
    assert lines[0].startswith("console 1"), lines
    assert any(line.startswith("name 1") and "called: score" in line for line in lines), lines
    assert any(line.startswith("button 1") and "called: start" in line and "window 1" in line
               for line in lines), lines
    moves = [(m["line"], m["brick"]) for m in compiler.world.moves]
    assert moves == [(1, "set"), (2, "window window open plan"), (3, "window make"), (4, "write")], moves
    assert compiler.world.moves[2]["made"] == ["button 1"], compiler.world.moves[2]
    log = os.path.join(tempfile.mkdtemp(), "moves.log")
    os.environ.pop("BRICK_MOVES")                          # on for this one, into a scratch file
    try:
        compiler.world.log("test.txt", log)
    finally:
        os.environ["BRICK_MOVES"] = "off"
    with open(log, encoding="utf-8") as f:
        logged = [json.loads(line) for line in f]
    assert [m["brick"] for m in logged] == [m for _, m in moves] and logged[0]["words"] == "set score to 5"


def test_moves_inside_loops_and_ifs():
    compiler, _ = build_lines("write hello twice\nset x to 1\nif x is 1:\n  write yes\n  write again", folder())
    moves = [(m["number"], m["brick"], m["inside"]) for m in compiler.world.moves]
    assert moves == [(1, "repeat", None), (2, "write", 1), (3, "set", None), (4, "if", None), (5, "write", 4),
                     (6, "write", 4)], moves
    assert compiler.world.moves[0]["said"] == "write hello twice"


SAMPLES = {   # a value for each hole of the builder's words, by the hole's first word
    "what": "hello", "colour": "red", "the": "who are you?", "name": "score", "how": "2", "where": "the top of the screen",
    "title": "My Game", "timer": "t", "value": "5", "list": "pets", "number": "3", "check": "score is 5",
    "kind": "star", "its": "x and y", "numbers": "x 5", "file": "note.txt", "word": "apple", "other": "fruit",
    "some": "red apples are sweet", "on": "pets",
}
EXACT = {"what to add": "1", "element kind, like button": "button", "how it changes, like red": "red",
         "how often, like 100 milliseconds": "100 milliseconds", "item": "New", "menu": "file", "size, like 400 by 300": "400 by 300"}
EXACT.update({"name, like player": "hero", "plural name, like bullets": "rocks", "shapes, like dots": "dots",
              "shape, like square": "square", "thing, like bullet": "bullet", "other thing, like enemy": "enemy",
              "size, like 480 by 360": "480 by 360", "size, like 24 by 24": "24 by 24", "size, like 6 by 6": "6 by 6",
              "x y, like 228 320": "228 320"})
SAMPLES.update({"sprite": "player", "step": "5", "way": "up", "amount": "8", "key": "space", "title": "Space"})
GAME = "make a game\nthe player is a green square\nbullets are yellow dots 6 by 6\nenemies are red circles 20 by 20"
SAMPLES.update({"input": "start", "element": "start", "button": "start", "words": "Go", "canvas": "board", "shape": "circle",
                "x": "30 40", "size": "30 by 30"})
WINDOW = "open a window\nmake a button called start\nmake a canvas called board 300 by 200\nmake a menu called file with New and Quit"
BEFORE = {   # lines the brick needs first (a list, a name, a kind, a file)
    "remove": "make a list called pets\nadd cat to pets", "add": "set score to 0", "take": "set score to 5",
    "increase": "set score to 0", "for each": "make a list called pets\nadd cat to pets",
    "spawn": "a star has x and y", "remove one": "a star has x and y\nmake a star\nfor each star:",
    "load": "save hi to note.txt", "delete": "save hi to note.txt", "set": "", "repeat while": "set score to 0",
    "repeat until": "set score to 0", "if": "set score to 0", "leave": "repeat 2 times:",
    "when changed": "open a window\nmake an input box called start",
}


def test_every_say_builds_its_brick():
    """What sy's builder writes for each brick (its 'say', holes filled) builds, and is that brick."""
    problems = []
    for brick in brickbook.bricks():
        if not brick.say:
            continue
        line = re.sub(r"\[([^\]]*)\]", r"\1", brick.say)
        line = re.sub(r"\{([^}]*)\}", lambda h: EXACT.get(h[1]) or SAMPLES[re.split(r"[ ,]", h[1])[0]], line)
        inside = brick.name in ("remove one", "leave")
        body = ("  " if inside else "") + line
        if line.endswith(":"):
            body += "\n  write inside"
        game = brick.name in ("sprite", "sprites", "controls", "mover", "every frame", "touches", "when pressed", "show")
        before = GAME if game else BEFORE.get(brick.name, WINDOW if brick.needs and brick.needs[0] in ("window", "gui element", "canvas")
                            and brick.name != "window window open plan" else "")
        text = (before + "\n" + body).strip("\n")
        try:
            compiler, _ = build_lines(text, folder())
        except Problem as problem:
            problems.append(f"{brick.name}: {line!r} didn't build: {problem}")
            continue
        if brick.name not in {m["brick"] for m in compiler.world.moves}:
            problems.append(f"{brick.name}: {line!r} became {[m['brick'] for m in compiler.world.moves]}")
    assert not problems, "\n    " + "\n    ".join(problems)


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
