"""The language layer: typed (or said) words become blocks.

English only has to find a block, not understand it. Three things vote, in this order:
  1. The digital brain (trainer/mind.py) reads the whole line: if its reading builds, that's the block,
     ready to drop in ('make it say hello twice' -> write hello twice: a repeat holding a write).
  2. Counting: which words went with which bricks, from every move brick has logged (moves.log: the typed
     line and the brick it became) and, to start with, the brick book's own words for each brick.
     A brick's score is how likely the words are with it (naive Bayes over the counts, smoothed).
  3. The dictionary bridges words the counts haven't met: 'scribble' means write, so it counts as write.
It gets better the more brick is used: every build adds its moves to the log, and the counts follow.

    brick language "make it say hello twice"     what each part says
    brick language learn                          the counts, and the words that point at each brick most
"""
import json
import math
import os
import re
from collections import Counter, defaultdict

import brickbook
from world import LOG

WORD = re.compile(r"[a-z]+")
FILLER = {"the", "a", "an", "to", "it", "of", "and", "please", "then", "on", "in", "at", "is", "be", "my"}
_counts = {"key": None, "bricks": Counter(), "words": defaultdict(Counter), "moves": 0}


def words_of(text):
    return [w for w in WORD.findall(text.lower()) if w not in FILLER]


def counts(log=LOG):
    """(moves per brick, words per brick, how many logged moves): the book's words, then the log. Read again
    when the log changes."""
    key = (os.path.getsize(log), os.path.getmtime(log)) if os.path.isfile(log) else None
    if _counts["key"] == key and _counts["bricks"]:
        return _counts["bricks"], _counts["words"], _counts["moves"]
    bricks, words, moves = Counter(), defaultdict(Counter), 0
    for b in brickbook.bricks():                         # to start with: the book's own words for each brick
        if b.piece:
            continue
        said = re.sub(r"\{[^}]*\}|\[|\]", " ", b.say) + " " + b.name
        if b.example not in ("", "-"):
            said += " " + b.example.split(" / ")[-1]
        bricks[b.name] += 1
        words[b.name].update(words_of(said))
    if key:
        with open(log, encoding="utf-8", errors="replace") as f:
            for line in f:
                try:
                    move = json.loads(line)
                except ValueError:
                    continue
                said = move.get("said") or move.get("words") or ""
                if not said or not move.get("brick"):
                    continue
                bricks[move["brick"]] += 1
                words[move["brick"]].update(words_of(said))
                moves += 1
    _counts.update(key=key, bricks=bricks, words=words, moves=moves)
    return bricks, words, moves


def bridged(words):
    """Each word, and the words the dictionary says it means ('scribble' -> 'write')."""
    import dictionary
    from reader import words_of as reader_words
    out = list(words)
    for w in words:
        found = dictionary.respell(reader_words(w), ("action", "loop"), whole=True)
        if found:
            out += [x.word for x in found[0] if x.word and x.word not in FILLER]
    return out


def ranked(text, top=8, log=LOG):
    """The bricks the words point at, best first: [(brick, share of the vote 0..1)]."""
    bricks, words, _ = counts(log)
    said = bridged(words_of(text))
    if not said:
        return []
    vocabulary = len({w for c in words.values() for w in c}) + 1
    total = sum(bricks.values())
    scores = {}
    for brick, n in bricks.items():
        c = words[brick]
        size = sum(c.values())
        score = math.log(n / total)
        hits = 0
        for w in said:
            hits += c[w] > 0
            score += math.log((c[w] + 0.1) / (size + 0.1 * vocabulary))
        if hits:
            scores[brick] = score
    if not scores:
        return []
    best = max(scores.values())
    weights = {b: math.exp(s - best) for b, s in scores.items()}
    whole = sum(weights.values())
    return sorted(((b, w / whole) for b, w in weights.items()), key=lambda x: -x[1])[:top]


def brain_line(text, program="", words_file=None):
    """The digital brain's reading of the line, when that builds (in the program, or on its own): (line, the
    bricks it became). Else (None, [])."""
    from compiler import Compiler
    from expressions import Problem
    try:
        from trainer import mind
        way = mind.read(text, words_file or "mywords.txt") or text
    except Exception:
        way = text
    for context in ([program] if program.strip() else []) + [""]:
        compiler = Compiler(words_file or "mywords.txt", ask_user=lambda question: "no")
        whole = (context.rstrip("\n") + "\n" + way) if context else way
        try:
            compiler.compile(whole)
        except Problem:
            continue
        last = len(whole.split("\n"))
        made = [m["brick"] for m in compiler.world.moves if m["line"] == last]
        if made:
            return way, made
    return None, []


def suggest(text, program="", words_file=None):
    """Everything the tray needs for typed words."""
    line, made = brain_line(text, program, words_file)
    return {"line": line, "bricks": made, "ranked": [{"brick": b, "share": round(s, 3)} for b, s in ranked(text)]}


def command(args):
    if args[:1] == ["learn"] or not args:
        bricks, words, moves = counts()
        print(f"{moves} moves from the log ({LOG}), and the brick book's own words.")
        for brick, n in bricks.most_common(40):
            common = [w for w, _ in words[brick].most_common(6)]
            print(f"  {brick:<26} {n:>5}  {' '.join(common)}")
        return 0
    text = " ".join(args)
    answer = suggest(text)
    if answer["line"]:
        print(f"The brain reads it as: {answer['line']}  ->  {' + '.join(answer['bricks'])}")
    else:
        print("The brain's reading doesn't build on its own.")
    print("The words point at: " + ", ".join(f"{r['brick']} {round(r['share'] * 100)}%" for r in answer["ranked"]))
    return 0
