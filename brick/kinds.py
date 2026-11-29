"""Things that come and go: a kind, its pool, and spawn / for each / remove.

  a star has x, y and speed          the kind: every star has its own numbers. Up to 1000 alive at once.
  make a star with x 5 and speed 1   one more star (not made when 1000 are alive). Numbers left out are 0.
  for each star:                     every star alive, oldest first. Its numbers are its x, its speed ...
    add its speed to its y
    if its y is more than 20, remove that star          only inside 'for each star'
  write how many stars               (or just: write stars)

In memory a pool is: how many are alive (8 bytes), then 1000 places of 8 bytes per number. The alive ones come
first, in the order they were made. Removing one moves the ones after it down a place, so the order stays.
In 'for each star' the star's numbers are copied into its x, its y ... and back when its turn ends. A star made
during 'for each star' waits for the next time round; a removed star is never written back.
"""
import re

from asm import NOT_EQUAL, NOT_LESS, RAX, RCX, RDI, RDX, RSI
from expressions import Problem, read_value

POOL = 1000
SPAWN = {"make", "spawn", "create", "add"}
LEADING = {"a", "an", "another", "one", "more", "new"}
REMOVE = {"remove", "destroy", "delete", "kill"}
KIND_LINE = re.compile(r"^(?:a|an|every|each)\s+([a-z]+)\s+has\s+([a-z][a-z ,]*?)\.?$", re.IGNORECASE)


class Kind:
    def __init__(self, name, fields, pool):
        self.name, self.fields, self.pool = name, fields, pool
        self.kinds = dict.fromkeys(fields)          # field -> "number" or "decimal", once a value is given
        self.size = 8 * len(fields)


def plural(name):
    if name.endswith("y") and name[-2:-1] not in ("a", "e", "i", "o", "u"):
        return name[:-1] + "ies"
    return name + ("es" if name.endswith(("s", "sh", "ch", "x")) else "s")


def kind_words(text):
    """What a program's kinds are called: their names, plurals and 'its x' for each number. A line that uses one
    stays as typed (the brain doesn't reread it)."""
    out = set()
    for found in (KIND_LINE.match(line.strip()) for line in text.split("\n")):
        if found:
            name = found[1].lower()
            fields = [f.strip() for f in re.split(r",\s*|\s+and\s+", found[2].lower()) if f.strip()]
            out |= {name, plural(name)} | {"its " + f for f in fields}
    return out


def uses_kind(line, words):
    said = " " + " ".join(re.findall(r"[a-z]+", line.lower())) + " "
    return any(f" {w} " in said for w in words)


class Kinds:
    def kinds_setup(self):
        self.kinds = {}
        self.kind_loops = []            # (kind, position, stop, removed) of each 'for each <kind>', innermost last

    # ---- a star has x, y and speed ----

    def read_kind(self, line):
        found = KIND_LINE.match(line.strip())
        if not found:
            return False
        name = found[1].lower()
        fields = ["_".join(f.split()) for f in re.split(r",\s*|\s+and\s+", found[2].lower().strip()) if f.strip()]
        if name in self.kinds:
            raise Problem(f"There's already a kind called {name}.")
        if len(set(fields)) < len(fields) or not fields:
            raise Problem(f"Give each number of a {name} its own name, like: a {name} has x, y and speed")
        self.direction = line
        self.brick("kind", lambda: self.make_kind(name, fields))
        return True

    def make_kind(self, name, fields):
        from compiler import Var
        pool = self.a.reserve(8 + POOL * 8 * len(fields), "pool_" + name)
        self.kinds[name] = Kind(name, fields, pool)
        self.scopes[0][plural(name)] = Var(plural(name), "pool", pool)      # 'stars': how many are alive
        self.known_names.add(plural(name))
        self.world.add("pool", called=name)

    # ---- make a star with x 5 and speed 1 ----

    def read_spawn(self, words):
        """(kind, [(field, value words)]) for 'make a star with x 5 and speed 1', else None."""
        w = [x.word for x in words]
        if len(w) < 2 or w[0] not in SPAWN:
            return None
        k = 1
        while k < len(w) and w[k] in LEADING:
            k += 1
        if k >= len(w) or w[k] not in getattr(self, "kinds", {}) or k == 1 and w[0] == "add":
            return None                                   # "add star to list" is the list's add
        kind = self.kinds[w[k]]
        rest = words[k + 1:]
        if not rest:
            return kind, []
        if w[k + 1] == "at":                              # "make a bullet at the player", "at 40 and 0" (games)
            return kind, self.spawn_at(kind, rest[1:])
        if w[k + 1] != "with":
            raise Problem(f"Say its numbers after 'with', like: make a {kind.name} with {kind.fields[0]} 5")
        return kind, self.field_values(kind, rest[1:])

    def spawn_at(self, kind, words):
        from reader import Word
        game = getattr(self, "game", None)
        said = [x.word for x in words]
        name = said[-1] if said else None
        if game and said[:1] in (["the"], [name]) and len(said) <= 2 and name in game.sprites:
            other, me = game.sprites[name], game.sprites.get(kind.name)
            dx = (other.w - (me.w if me else 0)) // 2       # its middle, along the top
            return [("x", [Word(f"{name}_x"), Word("plus"), Word(str(dx))]), ("y", [Word(f"{name}_y")])]
        cut = said.index("and") if "and" in said else 1 if len(words) == 2 else None
        if cut is None or not words[:cut] or not words[cut + (said[cut:cut + 1] == ["and"]):]:
            raise Problem(f"Where should it be made? Like: make a {kind.name} at 40 and 0, or at the player")
        return [("x", words[:cut]), ("y", words[cut + (said[cut:cut + 1] == ["and"]):])]

    def field_values(self, kind, words):
        """'x 5, y 0 and speed 1' -> [("x", [5]), ("y", [0]), ("speed", [1])]."""
        out, k = [], 0
        while k < len(words):
            field = next((f for f in sorted(kind.fields, key=len, reverse=True)
                          if [x.word for x in words[k:k + len(f.split("_"))]] == f.split("_")), None)
            if field is None:
                raise Problem(f"A {kind.name} has {', '.join(kind.fields)}. Which is '{words[k].raw}'?")
            k += len(field.split("_"))
            start = k
            while k < len(words) and not (words[k - 1].after.endswith(",") and k > start or
                                          words[k].word == "and" and k > start):
                k += 1
            out.append((field, words[start:k]))
            if k < len(words) and words[k].word == "and":
                k += 1
        return out

    def spawn(self, kind, values):
        a = self.a
        skip = a.new_label("spawn_full")
        a.address(RCX, kind.pool)
        a.load(RAX, RCX)
        a.op_n("cmp", RAX, POOL)
        a.jump_if(NOT_LESS, skip)                        # 1000 alive: no new one
        a.load(RDX, RCX)
        a.op_n("add", RDX, 1)
        a.store(RCX, 0, RDX)                              # one more alive
        a.multiply_n(RAX, RAX, kind.size)
        a.op("add", RAX, RCX)                            # rax = its place (its numbers start 8 bytes on)
        a.set(RDX, 0)
        for j in range(len(kind.fields)):
            a.store(RAX, 8 + 8 * j, RDX)
        a.push(RAX)
        for field, words in values:
            self.set_field(kind, field, words)
        a.pop(RAX)
        a.label(skip)

    def set_field(self, kind, field, words):
        """The value of words into the field of the star whose place is on top of the stack."""
        a = self.a
        if not words:
            raise Problem(f"What should its {field.replace('_', ' ')} be? Like: {field.replace('_', ' ')} 5")
        got = self.emitter.emit(read_value(words, self.kind_of))
        if got not in ("number", "decimal"):
            raise Problem(f"A {kind.name}'s {field.replace('_', ' ')} is a number. Text can't go in it yet.")
        if kind.kinds[field] is None:
            kind.kinds[field] = got
        elif got != kind.kinds[field]:
            if kind.kinds[field] == "number":
                self.emitter.whole(got)
            else:
                raise Problem(f"A {kind.name}'s {field.replace('_', ' ')} has been a decimal so far. "
                              "Write this one as a decimal too, like 5.0")
        a.pop(RCX)
        a.push(RCX)
        a.store(RCX, 8 + 8 * kind.fields.index(field), RAX)

    # ---- for each star ----

    def kind_place(self, kind, position):
        """rax = the place of the star at position (a space label holding its number)."""
        a = self.a
        a.address(RAX, position)
        a.load(RAX, RAX)
        a.multiply_n(RAX, RAX, kind.size)
        a.address(RCX, kind.pool)
        a.op("add", RAX, RCX)

    def copy_fields(self, kind, own, back):
        """Copy the star at rax's numbers into its x, its y ... (or back into the star)."""
        a = self.a
        for j, var in enumerate(own):
            a.address(RCX, var.place)
            if back:
                a.load(RDX, RCX)
                a.store(RAX, 8 + 8 * j, RDX)
            else:
                a.load(RDX, RAX, 8 + 8 * j)
                a.store(RCX, 0, RDX)

    def write_back(self, kind, own, position, removed):
        """If this star wasn't removed, put its numbers back."""
        a = self.a
        gone = a.new_label("removed")
        a.address(RCX, removed)
        a.load(RCX, RCX)
        a.op("test", RCX, RCX)
        a.jump_if(NOT_EQUAL, gone)
        self.kind_place(kind, position)
        self.copy_fields(kind, own, back=True)
        a.label(gone)

    def kind_loop(self, kind, body):
        a = self.a
        position, stop, removed = a.reserve(8, "kind_position"), a.reserve(8, "kind_stop"), a.reserve(8, "kind_removed")
        scope = {}
        own = [self.new_var("its_" + f, kind.kinds[f] or "number", scope) for f in kind.fields]
        top, next_one, leave, done = (a.new_label(x) for x in ("kind_each", "kind_next", "kind_leave", "kind_done"))
        a.set(RAX, 0)
        a.address(RCX, position)
        a.store(RCX, 0, RAX)
        a.address(RCX, kind.pool)
        a.load(RAX, RCX)
        a.address(RCX, stop)
        a.store(RCX, 0, RAX)                             # the ones alive now: one made meanwhile waits
        a.label(top)
        a.address(RCX, position)
        a.load(RAX, RCX)
        a.address(RCX, stop)
        a.load(RCX, RCX)
        a.op("cmp", RAX, RCX)
        a.jump_if(NOT_LESS, done)
        a.set(RAX, 0)
        a.address(RCX, removed)
        a.store(RCX, 0, RAX)
        self.kind_place(kind, position)
        self.copy_fields(kind, own, back=False)
        self.scopes.append(scope)
        self.loop_ends.append(leave)
        self.kind_loops.append((kind, position, stop, removed))
        try:
            body()
        finally:
            self.scopes.pop()
            self.loop_ends.pop()
            self.kind_loops.pop()
        a.label(next_one)
        self.write_back(kind, own, position, removed)
        a.address(RCX, removed)
        a.load(RAX, RCX)
        a.op("test", RAX, RAX)
        a.jump_if(NOT_EQUAL, top)                        # removed: the next one has moved into this place
        a.address(RCX, position)
        a.load(RAX, RCX)
        a.op_n("add", RAX, 1)
        a.store(RCX, 0, RAX)
        a.jump(top)
        a.label(leave)                                   # 'leave the loop': this star's numbers still go back
        self.write_back(kind, own, position, removed)
        a.label(done)

    # ---- remove that star ----

    def read_remove(self, words):
        """The 'for each' a 'remove that star' / 'remove it' is about, else None."""
        w = [x.word for x in words]
        if not w or w[0] not in REMOVE or not getattr(self, "kinds", None):
            return None
        rest = w[1:]
        if rest == ["it"]:
            named = None
        elif len(rest) in (1, 2) and rest[-1] in self.kinds and (len(rest) == 1 or rest[0] in ("that", "this", "the")):
            named = rest[-1]
        else:
            return None
        loops = [loop for loop in self.kind_loops if named in (None, loop[0].name)]
        if not loops:
            if named is None:
                return None                              # 'remove it' about something else
            raise Problem(f"'remove that {named}' only works inside 'for each {named}', where it means the "
                          f"{named} it's on.")
        return loops[-1]

    def remove_one(self, loop):
        kind, position, stop, removed = loop
        a = self.a
        skip = a.new_label("already_removed")
        a.address(RCX, removed)
        a.load(RCX, RCX)
        a.op("test", RCX, RCX)
        a.jump_if(NOT_EQUAL, skip)                       # removed once already this turn
        self.kind_place(kind, position)
        a.lea(RDI, RAX, 8)                               # its numbers
        a.lea(RSI, RAX, 8 + kind.size)                   # the ones after it move down a place
        a.address(RCX, kind.pool)
        a.load(RCX, RCX)
        a.address(RDX, position)
        a.load(RDX, RDX)
        a.op("sub", RCX, RDX)
        a.op_n("sub", RCX, 1)
        a.multiply_n(RCX, RCX, kind.size)
        a.copy_bytes()
        for place in (kind.pool, stop):                  # one fewer alive, one fewer to go through
            a.address(RCX, place)
            a.load(RAX, RCX)
            a.op_n("sub", RAX, 1)
            a.store(RCX, 0, RAX)
        a.set(RAX, 1)
        a.address(RCX, removed)
        a.store(RCX, 0, RAX)
        a.label(skip)

