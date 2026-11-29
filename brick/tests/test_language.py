"""Tests for the language layer (language.py): words -> blocks, by the brain's reading and by counting moves.

Usage: python3 tests/test_language.py
"""
import json
import os
import sys
import tempfile

from terminal import folder
import language  # noqa: E402 (terminal finds brick)
import serve  # noqa: E402


def log_of(moves):
    path = os.path.join(tempfile.mkdtemp(), "moves.log")
    with open(path, "w", encoding="utf-8") as f:
        for said, brick in moves:
            f.write(json.dumps({"said": said, "brick": brick, "words": said}) + "\n")
    return path


def test_the_book_alone_points_somewhere():
    empty = log_of([])
    top = language.ranked("repeat it 3 times", log=empty)
    assert top and top[0][0] == "repeat", top
    assert language.ranked("the and of", log=empty) == []          # only filler: nothing to say


def test_it_learns_from_the_log():
    before = language.ranked("zork the apples", log=log_of([]))
    assert not before or before[0][0] != "link", before
    log = log_of([("zork apple to fruit", "link")] * 6 + [("write hello", "write")])
    after = language.ranked("zork the apples", log=log)
    assert after[0][0] == "link" and after[0][1] > 0.5, after       # zork went with link six times
    bricks, words, moves = language.counts(log)
    assert moves == 7 and words["link"]["zork"] == 6


def test_the_brain_reads_a_whole_line_into_a_block():
    line, made = language.brain_line("make it say hello twice")
    assert line and made == ["repeat", "write"], (line, made)
    line, made = language.brain_line("set score to 0", program="write hi")
    assert made == ["set"], made


def test_a_line_that_needs_the_program():
    line, made = language.brain_line("add 1 to score", program="set score to 0\nwrite score")
    assert made == ["add"], (line, made)


def test_serve_suggest():
    answer = serve.do_suggest({"words": "make it say hello twice", "text": "write a", "path": os.path.join(folder(), "a.txt")})
    assert answer["words"] == "make it say hello twice" and answer["bricks"] == ["repeat", "write"], answer
    assert answer["ranked"] and answer["ranked"][0]["brick"] == "repeat", answer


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
