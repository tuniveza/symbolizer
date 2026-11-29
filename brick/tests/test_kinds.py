"""Tests for things that come and go (kinds.py): a kind, make (spawn), for each, remove, how many.
Every test builds a real program and runs it in a pseudo-terminal.

Usage: python3 tests/test_kinds.py
"""
import sys

from terminal import build, folder, run
from expressions import Problem  # noqa: E402 (terminal finds brick)


def output(text):
    screen, code, _ = run(build(text, folder()), seconds=10)
    assert code == 0, (code, screen)
    return screen.split()


def refused(text, message):
    try:
        build(text, folder())
    except Problem as problem:
        assert message in str(problem), str(problem)
    else:
        raise AssertionError(f"{text!r} should have been refused")


STARS = "a star has x, y and speed\n"


def test_make_count_and_go_through():
    assert output(STARS + "make a star with x 5 and speed 1\nmake a star with x 7, y 18 and speed 2\n"
                  "make another star with speed 3\nwrite how many stars\n"
                  "for each star:\n  write its x\n  write its speed") == ["3", "5", "1", "7", "2", "0", "3"]


def test_numbers_change_and_stay():
    assert output(STARS + "make a star with speed 2\nrepeat 3 times:\n  for each star, add its speed to its y\n"
                  "for each star, write its y") == ["6"]


def test_remove_keeps_the_order():
    assert output(STARS + "make a star with x 1\nmake a star with x 2\nmake a star with x 3\nmake a star with x 4\n"
                  "for each star:\n  if its x is 2, remove that star\n  if its x is 3, remove it\n"
                  "write stars\nfor each star, write its x") == ["2", "1", "4"]


def test_remove_every_one():
    assert output(STARS + "repeat 5 times, make a star\nfor each star, remove that star\nwrite how many stars\n"
                  "for each star, write its x\nwrite done") == ["0", "done"]


def test_removed_twice_in_one_turn_is_once():
    assert output(STARS + "make a star with x 1\nmake a star with x 2\n"
                  "for each star:\n  remove that star\n  remove that star\nwrite stars") == ["0"]


def test_full_pool_makes_no_more():
    assert output(STARS + "repeat 1005 times, make a star\nwrite stars") == ["1000"]


def test_made_meanwhile_waits_for_next_time():
    assert output(STARS + "make a star with x 1\nfor each star:\n  write its x\n  make a star with x 9\n"
                  "write stars") == ["1", "2"]


def test_leave_the_loop_keeps_its_numbers():
    assert output(STARS + "make a star\nmake a star\nfor each star:\n  set its y to 7\n  leave the loop\n"
                  "for each star, write its y") == ["7", "0"]


def test_decimals():
    assert output("a ball has speed\nmake a ball with speed 0.5\nfor each ball, add 1.25 to its speed\n"
                  "for each ball, write its speed") == ["1.75"]


def test_plurals():
    assert output("an enemy has health\nmake an enemy with health 3\nwrite how many enemies") == ["1"]


def test_refusals():
    refused(STARS + "remove that star", "only works inside 'for each star'")
    refused(STARS + "make a star with z 5", "A star has x, y, speed. Which is 'z'?")
    refused(STARS + "set stars to 5", "'stars' is how many are alive")
    refused(STARS + "a star has x", "There's already a kind called star")


def test_the_universe_knows_the_kind():
    from terminal import Compiler
    compiler = Compiler(ask_user=lambda q: "no")
    compiler.compile(STARS + "make a star with x 1\nfor each star:\n  remove that star")
    assert any(line.startswith("pool 1") and "called: star" in line for line in compiler.world.listing().splitlines())
    moves = [(m["brick"], m["inside"]) for m in compiler.world.moves]
    assert moves == [("kind", None), ("spawn", None), ("for each", None), ("remove one", 3)], moves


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
