"""Tests for `brick open` (brick.py open_program): one program, opened textual or graphical.
It runs in a home folder of its own, and only says what it would open (BRICK_OPEN_DRY).

Usage: python3 tests/test_open.py
"""
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
BRICK = os.path.join(os.path.dirname(HERE), "brick.py")


def opened(*args, desktop=True, home=None):
    env = {k: v for k, v in os.environ.items() if k not in ("WAYLAND_DISPLAY", "DISPLAY")}
    env.update(HOME=home, BRICK_OPEN_DRY="1", BRICK_TRAINER="off")
    if desktop:
        env["WAYLAND_DISPLAY"] = "wayland-test"
    out = subprocess.run([sys.executable, BRICK, "open", *args], capture_output=True, text=True, env=env, cwd=home)
    assert out.returncode == 0, out.stderr
    return out.stdout.strip().split()[-2:]


def test_first_time_graphical_on_a_desktop_then_remembered():
    home = tempfile.mkdtemp()
    os.makedirs(os.path.join(home, "Documents"))
    mode, path = opened(home=home)
    assert mode == "gui" and path == os.path.join(home, "Documents", "brick", "untitled.txt"), (mode, path)
    assert os.path.isfile(path)
    assert opened("--text", home=home)[0] == "text"
    assert opened(home=home) == ["text", path], "the way it was opened last time, and the last program"


def test_a_file_and_the_switches():
    home = tempfile.mkdtemp()
    game = os.path.join(home, "game.txt")
    assert opened(game, "--gui", home=home) == ["gui", game]
    assert opened(game, "--text", home=home) == ["text", game]
    assert os.path.isfile(game), "a new program gets an empty file"


def test_no_desktop_is_textual():
    home = tempfile.mkdtemp()
    assert opened(os.path.join(home, "a.txt"), "--gui", desktop=False, home=home)[0] == "text"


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
