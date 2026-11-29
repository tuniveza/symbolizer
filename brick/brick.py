"""Turn a plain-English file into a runnable Linux program.

  brick game.txt              makes ./game and runs it (brick game works too); a program
                              that uses console words (put the console on the left...) gets
                              a console window of its own
  brick console game.txt      makes it and runs it in a new console window (brick window works too)
  brick here game.txt         makes it and runs it right here, in this terminal
  brick build game.txt        only makes ./game
  brick gui                   Symbolizer's brick mode: write, run and watch it being made (brick gui game.txt;
                              the same as sy brick game.txt). brick gui --app: in a kitty window of its own
  brick export game.txt       writes game.brick: the program and everything brick made from it,
                              as plain text, to give to Claude to read (Save .brick in brick gui)
  brick bits game.txt         writes the program as brick materials, next to game.txt (Save bits in
                              brick gui): game.sand  the bare 1s and 0s, one unbroken stream
                                          game.clay  the 1s and 0s row by row, each stretch labelled
                                          game.shale the same rows in hex
                                          game.cement the actual program file, byte for byte (it runs)
                              brick sand game.txt (or clay, shale, cement) writes just that one
  brick teach zap means write a new word for every program: zap hello in red works like write.
                              brick teach: the words you taught; brick unteach zap: forget one.
                              In one program only: write the line zap means write at its top
  brick map game.txt          the universe: every thing the program has (console 1, window 1, button 1 ...),
                              every brick it became, in order (its moves), and the bricks that would fit next.
                              Every build adds its moves to ~/.local/share/symbolizer/brick/moves.log
  brick book                  the brick book (brickbook.txt): every brick, what it needs, creates and changes
  brick open game.txt         brick's builder, to build it by hand: graphical (a GPU window) or textual (in
                              the terminal, in Symbolizer), the way it was opened last time. --gui / --text
                              choose. Each has a button for the other. With no file: the last program
  brick language "words"      the language layer: the block the brain reads the words as, and the bricks the
                              words point at, counted from every move logged (brick language learn: the counts)
  brick help                  every phrase it understands
  brick help dictionary       every everyday word it knows, and what each means here
                              (brick help dictionary colours: just one group)
  brick director              the English Director: scrambles a batch of directions and reports what brick
                              gets wrong (texts/director-report.txt). With Claude Code installed, Claude
                              then fixes brick's code for them (instructions: texts/director.txt)

The trainer: everything brick learns, in one place (the code in trainer/, what it learned in trainer/data)
  brick trainer               run the trainer here, to watch it: it makes and watches directions, and
                              teaches the dictionary, the brain and the universes. It runs by itself while
                              brick gui is open or a program runs here
  brick trainer always / off  keep it running all the time, or stop that (brick trainer status)
  brick trainer neurons "put text at the top in brown"
                              the imagination neurons (the owner's design), view only: trained on brick's
                              dictionary groups and practice directions, they say what each word of the line
                              means there, proved by 16 energy percentages, or that none is relevant.
                              --as "mirror oracle" gives them an archetype's brain (--archetypes lists them);
                              the same is in Symbolizer's brick mode: the Neurons panel
  brick trainer brain         brick's brain: it links each word to how it's used, by itself, so a word
                              brick doesn't know can be read as one used the same way ('hi in vermilion'
                              like 'hi in red'). brick trainer brain: is it on, how much it knows;
                              brick trainer brain like red: the words used most like red;
                              brick trainer brain links red: its links; brick trainer brain learn: learn
                              from everything now; brick trainer brain off / on
  brick trainer learn notes.txt
                              learn from anything: a file, a folder, pictures, or "some words" in quotes.
                              brick trainer learn watch ~/Pictures: learn from new files there by itself
                              while brick runs; brick trainer learn unwatch / watching
  brick trainer digest x.brick
                              the trainer learns from these .brick (or .txt) files now
  brick trainer show apple.png as apple
                              teach brick a symbol by showing it: brick measures the picture (shape, size,
                              colours, symmetry), asks the vision model what it sees, and adds what it
                              knows (WordNet, ConceptNet) to apple's universe, trainer/data/universes/apple.txt
  brick trainer universe apple
                              apple's universe: one file per symbol, a neuron that keeps learning by
                              itself while brick runs. brick trainer universe apple forget: delete it;
                              brick trainer universes: list them; brick trainer sight setup: download
                              the vision model
  brick trainer imagine       brick's imagination: it draws 5 random pictures (shapes, colours, textures,
                              scenes) here in the terminal, its eye reads each back, and it says what each
                              could be (apple, ball ...) from its neurons, ConceptNet and WordNet.
                              brick trainer imagine apple: draw apple from what it knows and check the eye
                              reads it back; brick trainer imagine apple + ball: a blend; --open opens the
                              picture. It also dreams by itself while brick runs (trainer/data/imagination)
  brick trainer dream 20      20 dream rounds now, and how well the eye read them back, per channel
                              (trainer/data/imagination.txt); it tunes the eye where that's safe
  brick trainer imaginations  what it imagined lately, drawn here: own (by itself), mine (you asked),
                              learned (after brick trainer learn / show), today, or a number
                              (brick trainer imaginations 20)
  brick trainer neural setup  the neural reader: a language model on this computer (Ollama, started and
                              stopped with brick) that suggests readings brick isn't sure of.
                              brick trainer neural: is it ready; brick trainer neural off / on;
                              brick trainer neural model qwen2.5:7b
  brick trainer scramble 10   10 broken, errored paragraphs of directions, and how brick did with each
                              (the trainer practises on these by itself while brick runs)
  brick trainer voices 10     10 messy paragraphs the language model types in the voices of the 48
                              archetypes, each with a known meaning, and how brick did with each
                              (kept in trainer/data/voiced.txt; the trainer practises on these too)
  brick trainer narrator on   the brains say out loud what they're learning, each archetype in its own voice
                              and personality, softly (off / status; say hello The Ember Poet;
                              setup: download its Piper voices and install Piper on a new computer)
  brick trainer lessons 20    the language model's readings of your lines, taught to brick's own brain
  brick trainer review game.txt
                              the lines brick had to guess in game.txt: say if they're right, or fix them.
                              brick also asks after each run ("Did it do what you meant?")
  brick trainer feeder        the dictionary feeder: a batch of learning now, checked by the tests. With
                              Claude Code installed, Claude also settles words that need judgement
                              (instructions: trainer/feeder.txt)
  The older short forms still work (brick brain, brick learn, brick imagine, brick factory ...).
"""
import os
import shutil
import subprocess
import sys
import time

import dictionary
from actions import help_text
from compiler import Compiler
from expressions import Problem

# How to open a new console window with each terminal app: (app, its id for the window, its title, command)
TERMINALS = [
    ("kitty", lambda name, title, command: ["kitty", "--class", name] + command),
    ("foot", lambda name, title, command: ["foot", "--app-id", name, "--title", title] + command),
    ("alacritty", lambda name, title, command: ["alacritty", "--class", name, "--title", title, "-e"] + command),
    ("wezterm", lambda name, title, command: ["wezterm", "start", "--class", name, "--"] + command),
    ("konsole", lambda name, title, command: ["konsole", "-e"] + command),
    ("gnome-terminal", lambda name, title, command: ["gnome-terminal", "--title", title, "--"] + command),
    ("xterm", lambda name, title, command: ["xterm", "-class", name, "-T", title, "-e"] + command),
]
# Runs the program, then keeps the window open until Enter, so its last words can be read.
# Then asks about any lines brick had to guess (brick trainer review --ask), if it knows the program's .txt.
STAY_OPEN = '"$0"; [ -n "$3" ] && "$1" "$2" review --ask "$3"; ' \
            'printf "\\n(Finished. Press Enter to close this window.)"; read _'


def find_source(name):
    """game.txt, or game -> game.txt. None if there's no such file."""
    for path in (name, name + ".txt"):
        if os.path.isfile(path):
            return path
    return None


def build(source, output):
    """Returns the compiler if it built, else None."""
    with open(source, encoding="utf-8", errors="replace") as f:
        text = f.read()
    compiler = Compiler()
    from trainer import core as trainer
    try:
        program = compiler.compile(text)
    except Problem as problem:
        print(f"Not built. Fix these first:\n{problem}")
        print("\n".join(compiler.notes), end="\n" if compiler.notes else "")
        trainer.after_build(text, compiler, str(problem), os.path.basename(source))   # brick keeps working on it
        return None
    trainer.after_build(text, compiler, where=os.path.basename(source))      # what it fixed, it learns to keep
    compiler.world.log(os.path.abspath(source))                              # its moves, for learning words -> moves
    print("\n".join(compiler.notes), end="\n" if compiler.notes else "")     # likely typos: it still builds
    if os.path.isdir(output):
        print(f"Not built: there's already a folder called {output}. Rename the .txt file or the folder.")
        return None
    with open(output, "wb") as f:
        f.write(program)
    os.chmod(output, 0o755)
    again = output if "/" in output else "./" + output
    print(f"Built {output} ({len(program):,} bytes). Run it again any time with: {again}", flush=True)
    return compiler


def print_book():
    """brick book: every brick, one line each."""
    import brickbook
    for b in brickbook.bricks():
        kind = "piece " if b.piece else "frozen" if b.frozen() else "code  "
        parts = [f"needs {', '.join(b.needs)}" if b.needs else "", f"creates {', '.join(b.creates)}" if b.creates else "",
                 f"changes {', '.join(b.changes)}" if b.changes else ""]
        print(f"{b.name:<26} {kind}  " + " · ".join(p for p in parts if p))


def print_map(name):
    """brick map game.txt: the universe after building it, its moves, and what fits next."""
    source = find_source(name if name.endswith(".txt") else name + ".txt") or find_source(name)   # not ./game itself
    if source is None:
        print(f"I can't find {name} in {os.getcwd()}.")
        sys.exit(1)
    with open(source, encoding="utf-8", errors="replace") as f:
        text = f.read()
    compiler = Compiler()
    try:
        compiler.compile(text)
    except Problem as problem:
        print(f"It doesn't build yet, so this is the map up to there:\n{problem}\n")
    world = compiler.world
    print("The map\n" + "\n".join("  " + line for line in world.listing().splitlines()))
    if world.assumed:
        print("  (added by default: " + ", ".join(world.assumed) + ")")
    print("\nThe moves")
    depth = {}
    for m in world.moves:
        depth[m["number"]] = depth.get(m["inside"], -1) + 1 if m["inside"] else 0
        uses = ", ".join(m["uses"].values())
        made = ", ".join(m["made"])
        brick = "  " * depth[m["number"]] + m["brick"]
        print(f"  line {m['line']:<3} {brick:<26} {m['words']}" + (f"   on {uses}" if uses else "")
              + (f"   made {made}" if made else ""))
    print("\nBricks that fit next: " + ", ".join(world.fits()))


def open_window(program, title, source=None):
    """Run the program in a new console window. Returns False if there's no way to open one.
    source: its .txt, so the window can ask afterwards about lines brick had to guess."""
    if not (os.environ.get("WAYLAND_DISPLAY") or os.environ.get("DISPLAY")):
        return False
    for app, command in TERMINALS:
        if shutil.which(app):
            name = f"brick-{os.getpid()}"
            env = dict(os.environ, BRICK_WINDOW=f"class:^{name}$")     # tells the program which window is its own
            asks = [sys.executable, os.path.abspath(__file__), os.path.abspath(source) if source else ""]
            subprocess.Popen(command(name, title, ["sh", "-c", STAY_OPEN, program] + asks), env=env,
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                             start_new_session=True)
            print(f"Opened {title} in its own {app} window.")
            return True
    return False


def run_here(program):
    try:
        return subprocess.run([program]).returncode
    except KeyboardInterrupt:
        return 130


SERVICE = "brick-trainer.service"
UNIT = """[Unit]
Description=brick's trainer: the dictionary and textual universe, learning all the time

[Service]
WorkingDirectory={here}
ExecStart={python} {here}/trainer/core.py --quiet
Restart=on-failure

[Install]
WantedBy=default.target
"""


OPEN_STATE = os.path.expanduser("~/.local/share/symbolizer/brick/open.json")


def open_program(args):
    """brick open [game.txt] [--text | --gui]: brick's builder, textual (sy's brick mode, in a terminal) or
    graphical (the GPU window). With neither, the way it was opened last time (at first: graphical on a
    desktop, textual in a terminal with no desktop). With no file, the last program opened."""
    import json
    files = [a for a in args if not a.startswith("--")]
    try:
        with open(OPEN_STATE, encoding="utf-8") as f:
            state = json.load(f)
    except (OSError, ValueError):
        state = {}
    here = os.path.dirname(os.path.abspath(__file__))
    gpu = os.path.join(os.path.dirname(here), "builder", "brick-builder")
    desktop = bool(os.environ.get("WAYLAND_DISPLAY") or os.environ.get("DISPLAY"))
    mode = "text" if "--text" in args else "gui" if "--gui" in args else state.get("mode") or ("gui" if desktop else "text")
    if mode == "gui" and not (desktop and os.path.isfile(gpu)):
        print("No desktop (or the graphical builder isn't built), so it opens textual." if mode == "gui" else "")
        mode = "text"
    path = os.path.abspath(files[0]) if files else state.get("file")
    if not path:                                     # the very first: a new program in Documents/brick
        home = os.path.expanduser("~/Documents" if os.path.isdir(os.path.expanduser("~/Documents")) else "~")
        os.makedirs(os.path.join(home, "brick"), exist_ok=True)
        path = os.path.join(home, "brick", "untitled.txt")
    if not os.path.exists(path):
        open(path, "a").close()                      # a new program: an empty file to build in
    os.makedirs(os.path.dirname(OPEN_STATE), exist_ok=True)
    with open(OPEN_STATE, "w", encoding="utf-8") as f:
        json.dump({"mode": mode, "file": path}, f)
    if os.environ.get("BRICK_OPEN_DRY"):            # the tests: say what would open
        print(mode, path)
        return 0
    if mode == "gui":
        log = open(os.path.expanduser("~/.cache/brick-builder.log"), "a")   # what it says, and any crash
        log.write(f"--- {time.strftime('%Y-%m-%d %H:%M:%S')} open {path}\n")
        log.flush()
        subprocess.Popen([gpu, path], start_new_session=True, stdin=subprocess.DEVNULL, stdout=log, stderr=log)
        print(f"Opened {os.path.basename(path)}: graphical.")
        return 0
    sy = shutil.which("sy") or os.path.join(os.path.dirname(here), "sy")
    command = [sy, "brick", path]
    env = dict(os.environ, SY_BRICK_BUILDER="1")     # sy opens with the builder showing
    if "--app" in args or not sys.stdout.isatty():
        if shutil.which("kitty"):
            subprocess.Popen(["kitty", "--class", "symbolizer", "--title", "Symbolizer"] + command, env=env,
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                             start_new_session=True)
            return 0
    os.execve(sy, command, env)


def open_brick_mode(args):
    """brick gui [file] [--app]: Symbolizer in brick mode (sy brick file). From a terminal it opens right there;
    with --app (the launcher) or no terminal, in a kitty window of its own."""
    files = [a for a in args if not a.startswith("--")]
    here = os.path.dirname(os.path.abspath(__file__))
    sy = shutil.which("sy") or os.path.join(os.path.dirname(here), "sy")
    command = [sy, "brick"] + [os.path.abspath(f) for f in files]
    if "--app" in args or not sys.stdout.isatty():
        if shutil.which("kitty"):
            subprocess.Popen(["kitty", "--class", "symbolizer", "--title", "Symbolizer"] + command,
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                             start_new_session=True)
            return 0
    os.execv(sy, command)


TRAINER_COMMANDS = ("neurons", "brain", "neural", "learn", "imagine", "dream", "imaginations", "show", "look", "universe",
                    "universes", "sight", "scramble", "voices", "narrator", "lessons", "feeder", "review")


def trainer_command(args):
    """brick trainer: run it here; always / off: keep it running all the time, or stop that; status."""
    from trainer import core as trainer
    here = os.path.dirname(os.path.abspath(__file__))
    if not args:
        return trainer.main([])
    if args[0] == "digest":
        return trainer.main(["learn"] + args[1:])
    if args[0] in ("always", "off"):
        unit = os.path.expanduser(f"~/.config/systemd/user/{SERVICE}")
        if args[0] == "always":
            os.makedirs(os.path.dirname(unit), exist_ok=True)
            with open(unit, "w") as f:
                f.write(UNIT.format(here=here, python=sys.executable))
            subprocess.run(["systemctl", "--user", "daemon-reload"])
        done = subprocess.run(["systemctl", "--user", "enable" if args[0] == "always" else "disable", "--now", SERVICE],
                              capture_output=True, text=True)
        if done.returncode != 0 and args[0] == "always":
            print(f"Couldn't keep it running: {done.stderr.strip()}")
            sys.exit(1)
    elif args[0] != "status":
        print(__doc__)
        sys.exit(1)
    always = subprocess.run(["systemctl", "--user", "is-enabled", "--quiet", SERVICE]).returncode == 0
    print("The trainer is " + ("ON all the time (brick trainer off to stop that)." if always else
                               "on while brick runs (Symbolizer's brick mode, or a program running here)."))
    print("Right now it's " + ("running." if trainer.running() else "not running."))
    log = os.path.join(trainer.FOLDER, "log.txt")
    if os.path.isfile(log):
        with open(log, encoding="utf-8") as f:
            learned = [line.split("learned: ", 1)[1] for line in f if "learned: " in line]
        print(f"It has learned {len(learned)} words" + (": " + "; ".join(learned[-5:]) if learned else "."))
    if os.path.isfile(trainer.POOL):
        with open(trainer.POOL, encoding="utf-8", errors="replace") as f:
            print(f"sentence pool: {sum(1 for _ in f):,} lines in {trainer.POOL}")
    from trainer import outliers
    print(f"waiting for you to decide: {len(outliers.entries())} (the Decisions panel in Symbolizer's brick mode)")


TOOLS = ["Read", "Edit", "Write", "Grep", "Glob"] + [f"Bash({c}:*)" for c in (
    "python3", "mkdir", "ls", "cat", "head", "tail", "grep", "shuf", "cmp", "printf", "echo", "cd", "timeout", "wc")]


def helper(name, focus):
    """brick director / brick trainer feeder. brick does its own half first: the feeder learns a batch of words
    (the trainer); the director scrambles a batch of directions and reports what brick gets wrong. Then, if
    Claude Code is installed, Claude does what takes judgement, following texts/<name>.txt: fixing brick's
    code (director), or words brick couldn't settle (feeder). Without it, brick's own half still runs."""
    here = os.path.dirname(os.path.abspath(__file__))
    title = {"director": "The English Director", "feeder": "The dictionary feeder"}[name]
    print(f"{title} is working...", flush=True)
    if name == "feeder":
        from trainer import core as trainer
        if not trainer.only_one():
            print("The trainer is running alongside brick right now, and already does this all the time "
                  "(brick trainer status).")
            own = "The trainer was busy, so brick's own half ran in the background instead."
        else:
            own = trainer.Trainer(quiet=True).feed(int(focus[0]) if focus and focus[0].isdigit() else 20)
    else:
        from trainer import scrambler
        own = scrambler.findings(int(focus[0]) if focus and focus[0].isdigit() else 40)
    print(own, flush=True)
    report = own
    if shutil.which("claude"):
        with open(os.path.join(here, "trainer" if name == "feeder" else "texts", f"{name}.txt"), encoding="utf-8") as f:
            instructions = f.read()
        asked = instructions + (f"\n\nFocus this batch on: {' '.join(focus)}" if focus else "") + \
            f"\n\nbrick's own half just ran and found this:\n\n{own}\n\nRun one batch now, starting from those findings."
        print("\nClaude Code is installed, so Claude now takes it from there. That takes a while...", flush=True)
        done = subprocess.run(["claude", "-p", asked, "--permission-mode", "acceptEdits", "--allowedTools", *TOOLS],
                              cwd=here, capture_output=True, text=True)
        if done.returncode == 0 and done.stdout.strip():
            print(done.stdout.strip())
            report += "\n\nClaude's part:\n" + done.stdout.strip()
        else:
            print(f"Claude stopped early: {done.stderr.strip() or 'no report'}")
    else:
        print("\n(With Claude Code installed, Claude would also " +
              ("fix brick's code for these." if name == "director" else "settle the words that need judgement.") + ")")
    with open(os.path.join(here, *(("trainer", "data") if name == "feeder" else ("texts",)), f"{name}-report.txt"),
              "w", encoding="utf-8") as f:
        f.write(report + "\n")


def main():
    args = sys.argv[1:]
    if args[:1] == ["serve"]:                         # brick for Symbolizer's brick mode: JSON lines on stdin/stdout
        import serve
        return serve.main()
    if args[:1] == ["factory"]:                       # the trainer's old name
        args = ["trainer"] + (["digest"] + args[2:] if args[1:2] == ["learn"] else args[1:])
    if args[:1] == ["trainer"]:                       # brick trainer ...: everything brick learns
        if args[1:2] in ([], ["always"], ["off"], ["status"], ["digest"]):
            return trainer_command(args[1:])
        if args[1:2] == ["help"] or args[1] not in TRAINER_COMMANDS:
            print(__doc__[__doc__.index("The trainer:"):])
            sys.exit(0 if args[1:2] == ["help"] else 1)
        args = args[1:]
    if args[:1] == ["neurons"]:
        from trainer import neurons                   # brick trainer neurons "a line": the imagination neurons, view only
        return neurons.command(args[1:])
    if args[:1] == ["neural"]:
        from trainer import neural
        return neural.command(args[1:])
    if args[:1] == ["brain"]:
        from trainer import brain
        return brain.command(args[1:])
    if args[:1] == ["teach"]:
        import words                                  # brick teach zap means write
        return words.command(args[1:])
    if args[:1] == ["unteach"]:
        import words
        return words.unteach(args[1:])
    if args[:1] == ["learn"]:
        from trainer import senses                                 # brick trainer learn notes.txt / ~/Pictures / "some words"
        return senses.command(args[1:])
    if args[:1] in (["imagine"], ["dream"], ["imaginations"]):
        from trainer import imagine                                # brick trainer imagine / brick trainer imagine apple / brick trainer dream 20
        return imagine.main(args)
    if args[:1] in (["universe"], ["universes"], ["sight"], ["show"], ["look"]) or \
            (args and not find_source(args[0]) and len(args) > 1):
        from trainer import symbols                                # brick trainer show apple.png as apple, brick trainer universe apple
        if symbols.handles(args):
            done = symbols.main(args)
            if done == 0 and args[0] not in ("universe", "universes", "sight"):
                from trainer import imagine                        # the imagination reacts to the picture it was shown
                imagine.react_to_show(args)
            return done
    if args[:1] == ["scramble"]:
        from trainer import scrambler
        return scrambler.main(args[1:])
    if args[:1] == ["voices"]:
        from trainer import voices                                 # brick trainer voices 10: the archetypes' own messy lines
        return voices.main(args[1:])
    if args[:1] == ["lessons"]:
        from trainer import teacher                                # brick trainer lessons 20: the model teaches the brain
        return teacher.command(args[1:])
    if args[:1] == ["narrator"]:
        from trainer import narrator                               # brick trainer narrator on / off / status / say ...
        return narrator.command(args[1:])
    if args[:1] == ["review"] and len(args) in (2, 3):
        from trainer import review
        source = find_source(args[-1])
        if source is None:
            print(f"I can't find {args[-1]} in {os.getcwd()}.")
            sys.exit(1)
        return review.ask(source) if args[1] == "--ask" else review.panel(source)
    if args[:1] in (["director"], ["feeder"]):
        return helper(args[0], args[1:])
    if args[:2] == ["help", "dictionary"] or args[:1] == ["dictionary"]:
        print(dictionary.listing(args[2:] if args[0] == "help" else args[1:]))
        return
    if args[:1] == ["gui"]:                           # brick's window is Symbolizer's brick mode now
        return open_brick_mode(args[1:])
    if args[:1] == ["export"] and len(args) == 2:
        import kiln as gui
        source = find_source(args[1])
        if source is None:
            print(f"I can't find {args[1]} in {os.getcwd()}. Check the name, or cd to its folder first.")
            sys.exit(1)
        with open(source, encoding="utf-8", errors="replace") as f:
            text = f.read()
        where = gui.brick_path(os.path.abspath(source), os.getcwd())
        with open(where, "w", encoding="utf-8") as f:
            f.write(gui.export(text, os.path.abspath(source)))
        print(f"Wrote {where}. Give it to Claude and ask what the program is about.")
        return
    if args[:1] in (["bits"], ["sand"], ["clay"], ["shale"], ["cement"]) and len(args) == 2:
        import kiln as gui
        source = find_source(args[1])
        if source is None:
            print(f"I can't find {args[1]} in {os.getcwd()}. Check the name, or cd to its folder first.")
            sys.exit(1)
        with open(source, encoding="utf-8", errors="replace") as f:
            text = f.read()
        kinds = tuple(gui.MATERIALS) if args[0] == "bits" else (args[0],)
        written = gui.write_materials(text, os.path.abspath(source), os.getcwd(), kinds)
        if written is None:
            print(f"{args[1]} didn't build, so there are no bits to write. Try brick build {args[1]} to see why.")
            sys.exit(1)
        for where, kind in zip(written, kinds):
            print(f"Wrote {where}: {gui.MATERIALS[kind]}.")
        return
    if args[:1] == ["book"]:
        return print_book()
    if args[:1] == ["open"]:                         # brick open game.txt [--text | --gui]: the builder
        return open_program(args[1:])
    if args[:1] == ["builder"]:                      # the older name: graphical
        return open_program(args[1:] + ["--gui"])
    if args[:1] == ["language"]:
        import language                               # brick language "make it say hi twice" / brick language learn
        return language.command(args[1:])
    if args[:1] == ["map"] and len(args) == 2:
        return print_map(args[1])
    if args[:1] in (["help"], ["words"], ["--help"], ["-h"]):
        print(help_text())
        return
    if len(args) == 1:
        args.insert(0, "run")
    if len(args) < 2 or args[0] not in ("build", "run", "console", "window", "here"):
        print(__doc__)
        sys.exit(1)
    source = find_source(args[1])
    if source is None:
        print(f"I can't find {args[1]} in {os.getcwd()}. Check the name, or cd to its folder first.")
        sys.exit(1)
    output = args[2] if len(args) > 2 else os.path.splitext(source)[0]
    if output == source:
        output += ".program"
    compiler = build(source, output)
    if compiler is None:
        sys.exit(1)
    program = os.path.abspath(output)
    if args[0] in ("console", "window") or args[0] == "run" and compiler.uses_window:
        if open_window(program, os.path.basename(output), source):
            return
        print("(No graphical desktop here, so it runs in this terminal instead.)")
    if args[0] != "build":
        from trainer import core as trainer
        trainer.start_alongside(os.path.dirname(program))
        code = run_here(program)
        from trainer import review
        review.ask(source)                       # did brick's guesses mean what you meant?
        sys.exit(code)


if __name__ == "__main__":
    main()
