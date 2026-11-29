"""Tests for sy's live window (serve.do_preview): the program built with a text border round its window.
Windows are shown on a fake Wayland desktop (wayland_stub), never the real one.

Usage: python3 tests/test_preview.py
"""
import os
import subprocess
import sys
import time

from terminal import folder
import serve  # noqa: E402 (terminal finds brick)
from wayland_stub import Stub  # noqa: E402

PROGRAM = ("write hi\nopen a window called Painter, 400 by 300\nmake a button called start saying Go at 40 60\n"
           "when start is clicked, write go\n")


def shown(program):
    with Stub() as stub:
        process = subprocess.Popen([program], env=dict(stub.env, BRICK_APP_ID="brick-preview"),
                                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            stub.wait_frames(1, 8)
            time.sleep(0.5)
            return [[stub.pixel(x, y) for x in range(400)] for y in range(300)], stub.errors
        finally:
            process.kill()


def orange(p):
    r, g, b = p >> 16, p >> 8 & 255, p & 255
    return r > 200 and 80 < g < 200 and b < 80


def test_no_window_no_preview():
    assert serve.do_preview({"text": "write hi\nwait 1 second\n", "path": os.path.join(folder(), "a.txt")}) == \
        {"window": False}


def test_the_window_gets_a_text_border():
    answer = serve.do_preview({"text": PROGRAM, "path": os.path.join(folder(), "a.txt")})
    assert answer["window"] and answer["program"] and answer["title"] == "Painter", answer
    pixels, errors = shown(answer["program"])
    assert not errors, errors
    top = sum(orange(p) for row in pixels[0:20] for p in row)                 # +--[ Painter ]-----  along the top
    left = sum(orange(row[x]) for row in pixels[40:260] for x in range(0, 8))  # | down the left side
    right = sum(orange(row[x]) for row in pixels[40:260] for x in range(392, 400))
    bottom = sum(orange(p) for row in pixels[284:300] for p in row)
    assert top > 100 and left > 20 and right > 20 and bottom > 100, (top, left, right, bottom)
    assert not any(orange(p) for row in pixels[70:90] for p in row[60:110]), "the border shouldn't cover the button"


def test_the_border_after_a_loop_block():
    text = "repeat 2 times:\n  write a\nopen a window\nmake a button called go saying Go\n"
    answer = serve.do_preview({"text": text, "path": os.path.join(folder(), "a.txt")})
    assert answer["window"] and answer["program"] and answer["title"] == "window 1", answer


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
