"""The brick book: every brick brick can build, read from brickbook.txt.

A brick is a frozen piece of a program with holes. Its entry in the book says:
  needs     the things that must exist first (the universe checks them: world.py)
  creates   the things it adds to the world
  changes   what it alters
  holes     what fills it
  holds     a loop, 'if' or event: the bricks it holds, each a move of its own inside it
  bytes     its frozen bytes: hex with holes (see Asm.template), or other bricks laid one after another
            ('show text, text = "\\a"; exit'), or "made by ..." while code still builds it
  say       how sy's builder writes it, holes in {}, a part that's left out when its hole is empty in []
  try       a one-line program that uses it (tests/test_brickbook.py builds it, and runs it when it prints)
  prints    what that program prints, lines split by " / "
A brick with "piece" is only ever part of other bricks, never a move of its own.
The "families" block says what kind of thing each thing is ("button is gui element"): a brick that needs a
gui element is happy with a button.
"""
import ast
import os
import re

BOOK = os.path.join(os.path.dirname(os.path.abspath(__file__)), "brickbook.txt")
LISTS = ("needs", "creates", "changes", "holes")
FILL = re.compile(r'(\w+) = ("(?:[^"\\]|\\.)*"|-?\d+)')


class Brick:
    def __init__(self, name, fields):
        self.name = name
        for key in LISTS:
            value = fields.get(key, "-")
            setattr(self, key, [] if value == "-" else [part.strip() for part in value.split(",")])
        self.bytes = fields.get("bytes", "")
        self.example = fields.get("try", "")
        self.prints = fields.get("prints")
        self.piece = "piece" in fields
        self.holds = fields.get("holds", "")              # a loop, 'if' or event: the bricks it holds
        self.say = fields.get("say", "")                  # how sy's builder writes it: "write {what}[ in {colour}]"

    def frozen(self):
        return bool(self.bytes) and not self.bytes.startswith("made by")


_book = None


def load():
    """name -> Brick, and child -> parent for the families. Read once."""
    global _book
    if _book is None:
        bricks, families = {}, {}
        with open(BOOK, encoding="utf-8") as f:
            blocks = re.split(r"\n\s*\n", f.read())
        for block in blocks:
            lines = [line for line in block.splitlines() if line.strip() and not line.startswith("#")]
            if not lines:
                continue
            name, fields = lines[0].strip(), {}
            for line in lines[1:]:
                key, _, value = line.strip().partition(" ")
                fields[key] = value.strip()
            if name == "families":
                for child, parent in fields.items():
                    families[child.replace("_", " ")] = parent.removeprefix("is ").strip()
            else:
                bricks[name] = Brick(name, fields)
        _book = bricks, families
    return _book


def get(name):
    return load()[0].get(name)


def bricks():
    return list(load()[0].values())


def is_a(kind, wanted):
    """Is a thing of this kind a `wanted`, itself or through its families? (a button is a gui element)"""
    families = load()[1]
    while kind:
        if kind == wanted:
            return True
        kind = families.get(kind)
    return False


def lay(a, name, fills=None):
    """Write a frozen brick's bytes into the program (a: the Asm). fills: values for its holes and labels.
    A text hole's text is stored with the program's texts and its address goes in the hole."""
    brick = get(name)
    if brick is None or not brick.frozen():
        raise KeyError(f"'{name}' has no frozen bytes in brickbook.txt")
    for part in brick.bytes.split(";"):
        part = part.strip()
        head, _, rest = part.partition(",")
        if get(head.strip()):                                  # another brick, with its own fills
            given = {key: ast.literal_eval(value) for key, value in FILL.findall(rest)}
            lay(a, head.strip(), given or fills)
            continue
        values = dict(fills or {})
        for hole, kind in re.findall(r"<(\w+):(\w+)>", part):
            if kind == "text":
                values[hole] = a.text(values[hole])
        a.template(part, values)
