"""Run the real sy program in a pretend terminal and press real key codes.

    python3 tests/e2e.py            (needs: pip install pyte)

Each check starts sy in a pseudo-terminal, sends the exact bytes a terminal
sends for each key, then reads the screen and the saved file.
"kitty" checks also answer sy's keyboard question the way kitty does, so
sy gets key-release events, as it does in your real kitty.
"""
import os
import pty
import re
import select
import signal
import subprocess
import sys
import tempfile
import time

import pyte

HERE = os.path.dirname(os.path.abspath(__file__))
SY = os.path.join(os.path.dirname(HERE), "sy")
ROWS, COLS = 30, 100
BAR = 1  # the bottom row is the build name's own bar (build_bar.go)
FAKE_HOME = tempfile.mkdtemp(prefix="sy-e2e-home-")

KEYS = {
    "up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
    "alt+up": "\x1b[1;3A", "alt+down": "\x1b[1;3B",
    "alt+right": "\x1b[1;3C", "alt+left": "\x1b[1;3D",
    "shift+right": "\x1b[1;2C", "shift+left": "\x1b[1;2D", "shift+down": "\x1b[1;2B",
    "ctrl+right": "\x1b[1;5C", "ctrl+left": "\x1b[1;5D", "ctrl+up": "\x1b[1;5A", "ctrl+down": "\x1b[1;5B",
    "ctrl+shift+right": "\x1b[1;6C", "ctrl+shift+left": "\x1b[1;6D",
    "alt+shift+up": "\x1b[1;4A", "alt+shift+down": "\x1b[1;4B",
    "alt+shift+right": "\x1b[1;4C", "alt+shift+left": "\x1b[1;4D",
    "enter": "\r", "esc": "\x1b", "backspace": "\x7f", "tab": "\t",
    "f1": "\x1bOP", "f3": "\x1bOR",
    "alt+l": "\x1bl", "alt+b": "\x1bb", "alt+e": "\x1be", "alt+s": "\x1bs",
    "ctrl+home": "\x1b[1;5H", "end": "\x1b[F",
    "alt+a": "\x1ba", "alt+d": "\x1bd",
}
for letter in "acdefgklnopqrsvxyz":
    KEYS["ctrl+" + letter] = chr(ord(letter) - 96)


class FullScreen(pyte.Screen):
    """pyte plus two codes real terminals (kitty) know and Bubble Tea uses:
    CBT, ESC[n Z (back n tab stops), and REP, ESC[n b (repeat the last letter)."""

    last_char = " "

    def draw(self, data):
        if data:
            self.last_char = data[-1]
        super().draw(data)

    def cursor_back_tab(self, count=None):
        for _ in range(max(count or 1, 1)):
            x = self.cursor.x
            stops = [s for s in sorted(self.tabstops) if s < x]
            self.cursor.x = stops[-1] if stops else 0

    def repeat_last(self, count=None):
        self.draw(self.last_char * max(count or 1, 1))


class FullStream(pyte.ByteStream):
    csi = dict(pyte.ByteStream.csi, Z="cursor_back_tab", b="repeat_last")


class Term:
    def __init__(self, args, kitty=False, env=None, cwd=None):
        self.screen = FullScreen(COLS, ROWS)
        self.stream = FullStream(self.screen)
        self.kitty = kitty
        pid, fd = pty.fork()
        if pid == 0:
            e = dict(os.environ, TERM="xterm-256color", COLORTERM="truecolor",
                     LINES=str(ROWS), COLUMNS=str(COLS))
            e.pop("WAYLAND_DISPLAY", None)   # keep the real clipboard untouched
            e.pop("DISPLAY", None)
            e["HOME"] = FAKE_HOME                # sessions never touch the real home
            e["XDG_DATA_HOME"] = os.path.join(FAKE_HOME, "data")
            e["SY_NO_NETWORK"] = "1"                 # weather only from the test's own file
            e.update(env or {})
            if cwd:
                os.chdir(cwd)
            os.execve(SY, [SY] + args, e)
        self.pid, self.fd = pid, fd
        import fcntl, struct, termios
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
        os.kill(pid, signal.SIGWINCH)
        self.raw = b""
        self.pump(0.6)

    def pump(self, wait=0.15):
        end = time.time() + wait
        while time.time() < end:
            r, _, _ = select.select([self.fd], [], [], max(0, end - time.time()))
            if not r:
                continue
            try:
                data = os.read(self.fd, 65536)
            except OSError:
                return
            self.raw += data
            if self.kitty and b"\x1b[?u" in data:
                # kitty's answer: "I support the keyboard protocol"
                os.write(self.fd, b"\x1b[?3u")
            self.stream.feed(data)

    def send(self, s, wait=0.12):
        os.write(self.fd, s.encode() if isinstance(s, str) else s)
        self.pump(wait)

    def key(self, *names, wait=0.12):
        for n in names:
            self.send(KEYS[n], wait)

    def type(self, text):
        for ch in text:
            self.send(ch, 0.02)
        self.pump(0.1)

    def text(self):
        return "\n".join(self.screen.display)

    def row(self, y):
        return self.screen.display[y]

    def close(self):
        try:
            os.kill(self.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        try:
            os.waitpid(self.pid, 0)
        except ChildProcessError:
            pass

    def exited(self, wait=1.0):
        end = time.time() + wait
        while time.time() < end:
            self.pump(0.05)
            pid, status = os.waitpid(self.pid, os.WNOHANG)
            if pid:
                return True
        return False


results = []


def check(name, ok, detail=""):
    results.append((name, ok))
    mark = "PASS" if ok else "FAIL"
    print(f"{mark}  {name}" + (f"   ({detail})" if detail and not ok else ""))


def cursor(t):
    return t.screen.cursor.y, t.screen.cursor.x



def near(got, want, tol=3):
    """Colours match within tol per channel (the margins have a fine grain)."""
    try:
        return all(abs(int(got[i:i + 2], 16) - int(want[i:i + 2], 16)) <= tol for i in (0, 2, 4))
    except ValueError:
        return False

def main():
    tmp = tempfile.mkdtemp(prefix="sy-e2e-")
    path = os.path.join(tmp, "demo.py")
    with open(path, "w") as f:
        f.write("def greet(name):\n    return 'hi ' + name  # say hi\n\nprint(greet('ember'))\n")

    # ---- screen and colours ----
    t = Term([path])
    top, status = t.row(0), t.row(ROWS - BAR - 2)
    check("top panel shows SYMBOLIZER and the mode at both ends",
          "S Y M B O L I Z E R" in top and top.strip().startswith("✎ Text") and top.strip().endswith("Text ✎"), top)
    check("tab row shows the file, without the old title", "demo.py" in t.row(1) and "Symbolizer" not in t.row(1), t.row(1))
    check("line numbers and text drawn", "1 def greet(name):" in t.row(2), t.row(2))
    check("status bar shows language and position", "Python" in status and "Ln 1, Col 1" in status, status)
    bg = t.screen.buffer[6][30].bg
    check("Emberistal background #161616", bg.lower() == "161616", bg)
    fg = t.screen.buffer[2][5].fg            # the 'def' keyword
    check("keyword coloured Emberistal #ff3704", fg.lower() == "ff3704", fg)
    fgs = t.screen.buffer[3][17].fg          # inside the 'hi ' string
    check("string coloured Emberistal #ff8a1a", fgs.lower() == "ff8a1a", fgs)

    # ---- your navigation keys ----
    t.send("\x1b[F")                                # End
    check("End = end of line", cursor(t) == (2, 5 + 16), cursor(t))
    t.key("alt+left")
    check("Alt+Left = start of line", cursor(t) == (2, 5), cursor(t))
    t.key("alt+e")
    check("Alt+E = end of file", cursor(t) == (5, 5 + 21), cursor(t))
    t.key("alt+left")
    check("Alt+Left = start of line", cursor(t) == (5, 5), cursor(t))
    t.key("alt+right")
    check("Alt+Right = end of line", cursor(t) == (5, 5 + 21), cursor(t))
    t.key("alt+e")
    t.key("alt+s")
    check("Alt+S = start of file", cursor(t) == (2, 5), cursor(t))
    t.key("alt+down")
    check("Alt+Down on def = end of its body", cursor(t) == (3, 9), cursor(t))
    t.key("alt+down")
    check("Alt+Down = down a block (past the empty line)", cursor(t) == (5, 5), cursor(t))
    t.key("alt+up")
    check("Alt+Up = up a block", cursor(t) == (2, 5), cursor(t))
    t.key("ctrl+e")
    check("Ctrl+E does nothing", cursor(t) == (2, 5), cursor(t))
    t.key("ctrl+home")
    check("Ctrl+Home = start of file", cursor(t) == (2, 5), cursor(t))
    t.key("alt+shift+right")
    check("Alt+Shift+Right moves the word right", "greet def(name):" in t.row(2) and cursor(t) == (2, 5 + 6),
          (t.row(2), cursor(t)))
    t.key("alt+shift+left")
    check("Alt+Shift+Left moves it back", "def greet(name):" in t.row(2) and cursor(t) == (2, 5), (t.row(2), cursor(t)))
    check("status bar: Alt + Shift shows movement", "movement" in t.row(ROWS - BAR - 2), t.row(ROWS - BAR - 2))
    time.sleep(0.2)
    t.key("alt+shift+down")
    check("Alt+Shift+Down moves the line down", "def greet" in t.row(3) and "return" in t.row(2)
          and cursor(t) == (3, 5), (t.row(2), t.row(3), cursor(t)))
    time.sleep(0.2)
    t.key("alt+shift+up")
    check("Alt+Shift+Up moves the line back up", "def greet" in t.row(2) and "return" in t.row(3)
          and cursor(t) == (2, 5), (t.row(2), t.row(3), cursor(t)))
    t.key("down")
    check("Down = cursor down a line", cursor(t) == (3, 5), cursor(t))
    check("status bar: a plain key shows text", "text" in t.row(ROWS - BAR - 2), t.row(ROWS - BAR - 2))
    t.key("up")
    check("Up = cursor up a line", cursor(t) == (2, 5), cursor(t))
    t.key("right", "shift+right")                 # " greet" highlighted
    t.key("alt+shift+down")
    check("Alt+Shift+Down moves only the highlighted text down", "def(name):" in t.row(2)
          and "    greet return" in t.row(3), (t.row(2), t.row(3)))
    t.key("alt+shift+up")
    check("Alt+Shift+Up moves it back", "def greet(name):" in t.row(2) and "    return 'hi '" in t.row(3),
          (t.row(2), t.row(3)))
    t.key("esc", "ctrl+home")

    # diagonal without key-release support: two keys pressed together
    t.key("down", "ctrl+right", "ctrl+right", "ctrl+right")      # line 2, col 3
    time.sleep(0.8)
    t.send(KEYS["ctrl+left"] + KEYS["ctrl+up"])     # both at once
    check("Ctrl+Left+Up together = up a line, left a letter", cursor(t) == (2, 5 + 2), cursor(t))
    time.sleep(0.8)
    t.send(KEYS["ctrl+right"] + KEYS["ctrl+down"])
    check("Ctrl+Right+Down together = down a line, right a letter", cursor(t) == (3, 5 + 3), cursor(t))

    # ---- highlighting ----
    t.key("ctrl+home")
    t.key("shift+right")
    check("Shift+Right highlights a word", "3 selected" in t.row(ROWS - BAR - 2), t.row(ROWS - BAR - 2))
    t.key("esc", "ctrl+home", "right", "right")
    check("Right moves one word, highlighting nothing", cursor(t) == (2, 5 + 9) and "selected" not in t.row(ROWS - BAR - 2),
          (cursor(t), t.row(ROWS - BAR - 2)))
    t.key("left")
    check("Left moves back one word", cursor(t) == (2, 5 + 4), cursor(t))
    t.key("ctrl+right")
    check("Ctrl+Right moves one character", cursor(t) == (2, 5 + 5) and "selected" not in t.row(ROWS - BAR - 2),
          (cursor(t), t.row(ROWS - BAR - 2)))
    t.key("ctrl+shift+right", "ctrl+shift+right")
    check("Ctrl+Shift+Right highlights one character at a time", "2 selected" in t.row(ROWS - BAR - 2), t.row(ROWS - BAR - 2))
    t.key("esc")
    t.key("esc")

    # ---- typing, copy, paste, save ----
    t.key("alt+e", "enter")
    t.type("x = 1")
    t.key("ctrl+c")                       # nothing selected: copies the line
    t.key("ctrl+p")                       # paste (fallback clipboard here)
    t.send("\x1b[200~# pasted\x1b[201~")  # what kitty's Ctrl+V sends
    t.key("ctrl+s", wait=0.3)
    saved = open(path).read()
    want = ("def greet(name):\n    return 'hi ' + name  # say hi\n\nprint(greet('ember'))\n"
            "x = 1\nx = 1# pasted\n")
    check("typing + Ctrl+C + Ctrl+P + paste + Ctrl+S saved right", saved == want, repr(saved))
    check("save message shown", "Saved demo.py" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))

    # ---- moving text ----
    t.key("alt+shift+up")
    t.key("ctrl+s", wait=0.3)
    lines = open(path).read().splitlines()
    check("Alt+Shift+Up moves the line up (saved to the file)", lines[-2] == "x = 1# pasted" and lines[-1] == "x = 1", lines[-2:])

    # ---- find ----
    t.key("ctrl+home", "ctrl+f")
    t.type("greet")
    check("Ctrl+F finds and counts", "Match 1 of 2" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))
    t.key("enter")
    t.key("f3")
    check("F3 goes to the next match", cursor(t)[0] == 5, cursor(t))

    # ---- undo ----
    t.key("ctrl+z", "ctrl+z")
    t.key("ctrl+s", wait=0.3)
    check("Ctrl+Z undoes", open(path).read().endswith("print(greet('ember'))\nx = 1\nx = 1\n"), repr(open(path).read()[-40:]))

    # ---- autosave: no Ctrl+S ----
    t.key("alt+e", "enter")
    t.type("# autosaved")
    time.sleep(0.4)
    check("saves by itself after a change (no Ctrl+S)", open(path).read().endswith("# autosaved\n"),
          repr(open(path).read()[-30:]))
    check("status bar shows the saving tick (words when there is room)", "✓" in t.row(ROWS - BAR - 2), t.row(ROWS - BAR - 2))

    # ---- load list (Alt+L) after the file changes on disk ----
    with open(path, "a") as f:
        f.write("# added outside\n")
    t.key("alt+l", wait=0.3)
    check("Alt+L shows the load list", "this file again from disk" in t.text(), t.text()[:300])
    t.key("enter", wait=0.3)
    check("loads the file again from disk", "# added outside" in t.text(), t.text()[-200:])

    # ---- help ----
    t.key("f1", wait=0.3)
    check("F1 shows the key list", "try me" in t.text() and "Ctrl + Left + Up" in t.text() and "highlighter" in t.text())
    t.key("esc")

    # ---- quit: saved already, so no question ----
    t.type("zz")
    t.key("ctrl+q")
    check("Ctrl+Q no longer quits", not t.exited(0.3))
    t.send("\x1bq")
    check("Alt+Q quits at once", t.exited(), t.row(ROWS - BAR - 1))
    check("the last letters were saved before quitting", "zz" in open(path).read())
    t.close()

    # ---- sessions: sy with no file ----
    s1 = Term(["--new"])
    check("sy --new starts a new session (status bar), with a made-up name on its tab",
          "new session" in s1.row(ROWS - BAR - 2) and ".txt" in s1.row(1), (s1.row(1), s1.row(ROWS - BAR - 2)))
    s1.type("#include <stdio.h>\nint main(void) {\nprintf(\"hi\");\n}")
    time.sleep(0.4)
    check("session coloured as C while typing", " C " in s1.row(ROWS - BAR - 2) or "·  C  ·" in s1.row(ROWS - BAR - 2), s1.row(ROWS - BAR - 2))
    s1.send("\x1bq")
    check("Alt+Q quits a session at once", s1.exited())
    sessions = os.listdir(os.path.join(FAKE_HOME, "data", "symbolizer", "sessions"))
    check("the session was kept on disk", len(sessions) == 1, sessions)
    s2 = Term([], cwd=FAKE_HOME)
    check("sy again opens today's session again (it was open last)", "printf" in s2.text(), s2.text()[:200])
    # Ctrl+S names it; .c is added because it looks like C
    s2.key("ctrl+s")
    check("Ctrl+S asks for a name and says .c", "Name it (C, .c is added)" in s2.row(ROWS - BAR - 1), s2.row(ROWS - BAR - 1))
    s2.type("hello")
    s2.key("enter", wait=0.4)
    named = os.path.join(FAKE_HOME, "hello.c")
    check("saved as hello.c, with its line breaks", os.path.exists(named) and "printf" in open(named).read()
          and open(named).read().count("\n") >= 3,
          os.listdir(FAKE_HOME))
    check("the session moved into hello.c", os.listdir(os.path.join(FAKE_HOME, "data", "symbolizer", "sessions")) == [])
    s2.close()

    # ---- a folder as a project: file manager and tabs (on a copy) ----
    proj = os.path.join(tmp, "proj")
    os.makedirs(os.path.join(proj, "src"))
    open(os.path.join(proj, "src", "main.go"), "w").write("package main\n\nfunc main() {}\n")
    open(os.path.join(proj, "README.md"), "w").write("# Project\n")
    p = Term([proj])
    check("sy FOLDER shows the file manager", "src/" in p.text() and "README.md" in p.text(), p.text()[:400])
    p.type("main")
    p.key("enter", wait=0.4)
    check("type to find + Enter opens the file", "main.go" in p.row(1) and "Go" in p.row(ROWS - BAR - 2), p.row(ROWS - BAR - 2))
    p.send("\x1bo", 0.2)                            # Alt+O
    p.type("read")
    p.key("enter", wait=0.4)
    check("second file opens in a second tab", "1 main.go" in p.row(1) and "2 README.md" in p.row(1), p.row(1))
    p.send("\x1b1", 0.3)                            # Alt+1
    check("Alt+1 goes to the first tab", "Go" in p.row(ROWS - BAR - 2), p.row(ROWS - BAR - 2))
    p.send("\x1b[<0;30;2M\x1b[<0;30;2m", 0.3)       # mouse click on the tab bar
    p.close()                                         # closed without Alt+Q, like closing the window
    r = Term([], cwd=FAKE_HOME)
    check("sy alone opens again what was open last: both files, and the project",
          "main.go" in r.row(1) and "README.md" in r.row(1) and "Project proj" in r.row(ROWS - BAR - 1),
          (r.row(1), r.row(ROWS - BAR - 1)))
    r.send("\x1bq", 0.3)
    r.close()
    check("tabs and file manager worked on a copy only", open(os.path.join(proj, "README.md")).read() == "# Project\n")

    # ---- kitty: real held keys ----
    path2 = os.path.join(tmp, "grid.go")                # code: left-aligned, so columns are fixed
    with open(path2, "w") as f:
        f.write("a0cdef\nb1cdef\nc2cdef\nd3cdef\n")
    k = Term([path2], kitty=True)
    asked = b"\x1b[?u" in k.raw
    check("sy asks the terminal for key-release events (kitty protocol)", asked)
    k.key("alt+e")                                  # line 4, col 6
    k.send("\x1b[1;5D")                             # Ctrl+Left pressed (held)
    time.sleep(0.4)                                 # a slow second key
    k.send("\x1b[1;5A")                             # Ctrl+Up pressed while Left held
    check("kitty: hold Ctrl+Left, then Up = up a line + left a letter",
          cursor(k) == (4, 5 + 5), cursor(k))
    k.send("\x1b[1;5:2A")                           # key repeat of Up
    check("kitty: keep holding = keeps moving diagonally", cursor(k) == (3, 5 + 4), cursor(k))
    k.send("\x1b[1;5:3A\x1b[1;5:3D")                # both let go
    time.sleep(0.2)
    k.send("\x1b[1;5A")                             # Ctrl+Up alone
    check("kitty: after letting go, Ctrl+Up alone moves up a line",
          cursor(k) == (2, 5 + 4) and "a0cdef" in k.row(2), (cursor(k), k.row(2)))
    k.send("\x1b[1;5:3A")
    for code, mod, word in ((57441, 2, "highlighter"), (57442, 5, "position"), (57443, 3, "line")):
        k.send(f"\x1b[{code};{mod}u", 0.2)           # Left Shift / Ctrl / Alt pressed on its own
        check(f"kitty: holding the key shows {word}", word in k.row(ROWS - BAR - 2), k.row(ROWS - BAR - 2))
        k.send(f"\x1b[{code};1:3u", 0.2)             # let go
        check(f"kitty: letting go shows text again", f" {word} " not in k.row(ROWS - BAR - 2).replace(" lines ", " ") and " text " in k.row(ROWS - BAR - 2),
              k.row(ROWS - BAR - 2))
    k.send("\x1b[57443;3u", 0.2)                    # Left Alt held
    k.send("\x1b[57441;4u", 0.2)                    # then Left Shift with it
    check("kitty: holding Alt + Shift shows movement", "movement" in k.row(ROWS - BAR - 2), k.row(ROWS - BAR - 2))
    k.send("\x1b[57441;3:3u", 0.2)
    k.send("\x1b[57443;1:3u", 0.2)
    check("kitty: letting go of both shows text again", "text" in k.row(ROWS - BAR - 2), k.row(ROWS - BAR - 2))
    k.send("\x1b[99;5u")                            # Ctrl+C (kitty's code) must not quit
    check("Ctrl+C does not close the editor", not k.exited(0.3))
    k.send("\x1b[113;3u")                           # Alt+Q (kitty's code)
    check("kitty: Alt+Q quits to the terminal", k.exited())
    k.close()

    # ---- UK keyboard: ß saves, ø opens (sent as typed text) ----
    uk = os.path.join(tmp, "uk.txt")
    u = Term([uk])
    u.type("hello")
    u.send("ß".encode(), 0.4)
    check("ß saves and is not typed (Right Alt+S on a UK keyboard)",
          os.path.exists(uk) and open(uk).read() == "hello\n")
    u.send("ø".encode(), 0.3)
    check("ø opens the file manager and is not typed (Right Alt+O)", "type letters to find" in u.text()
          and "ø" not in u.text(), u.text()[:300])
    u.close()

    # ---- tabs: tab mode (Alt+Tab), Alt+N, Alt+C (kitty's codes) ----
    proj2 = os.path.join(tmp, "proj2")
    os.makedirs(proj2)
    for n in ("a.txt", "b.txt", "c.txt"):
        open(os.path.join(proj2, n), "w").write(n + "\n")
    k2 = Term([proj2], kitty=True)
    for i, n in enumerate(("a.txt", "b.txt", "c.txt")):
        if i:                                          # a project starts in the file manager
            k2.send("\x1b[111;3u", 0.2)               # Alt+O
        k2.type(n)
        k2.key("enter", wait=0.3)
    on = lambda: k2.row(ROWS - BAR - 2)
    check("three files open in three tabs", "c.txt" in on() and "3 c.txt" in k2.row(1), k2.row(1))
    alt_tab = "\x1b[57443;3u\x1b[9;3u\x1b[57443;1:3u"   # Alt down, Tab, Alt up
    k2.send(alt_tab, 0.5)
    check("Alt+Tab opens tab mode", "tabs" in on(), on())
    k2.send("\x1b[C", 0.5)                           # Right
    check("tab mode: Right goes round to the first tab", "a.txt" in on(), on())
    k2.send("\x1b[D\x1b[D", 0.5)                     # Left, Left
    check("tab mode: Left goes back", "b.txt" in on(), on())
    k2.send("\r", 0.5)                               # Enter
    check("Enter keeps the file and leaves tab mode", "b.txt" in on() and "tabs" not in on(), on())
    k2.send(alt_tab + "\x1b[D\x1b[27u", 0.8)         # Alt+Tab, Left, Esc
    check("Esc goes back to where tab mode started", "b.txt" in on(), on())
    k2.send("\x1b[9;3u", 0.5)                        # Alt+Tab as one key, as Hyprland passes it on
    check("Alt+Tab on its own opens tab mode too", "tabs" in on(), on())
    k2.send("\x1b[C\r", 0.5)                         # Right, Enter
    check("and its arrows switch tabs", "c.txt" in on() and "tabs" not in on(), on())
    k2.send(alt_tab + "\x1b[D\r", 0.5)               # back to b.txt for the checks below
    k2.send("\t", 0.3)                               # Tab
    time.sleep(0.3)
    check("Tab types a real Tab (indent)", open(os.path.join(proj2, "b.txt")).read() == "    b.txt\n",
          repr(open(os.path.join(proj2, "b.txt")).read()))
    k2.send("\x1b[9;4u", 0.5)                        # Shift+Alt+Tab
    check("Shift+Alt+Tab un-indents", open(os.path.join(proj2, "b.txt")).read() == "b.txt\n",
          repr(open(os.path.join(proj2, "b.txt")).read()))
    k2.send(alt_tab, 0.5)                            # tab mode again
    k2.send("d", 0.4)                                # D = right
    check("tab mode: D goes to the next tab", "c.txt" in on() and "tabs" in on(), on())
    k2.send("a", 0.4)                                # A = left
    check("tab mode: A goes back", "b.txt" in on() and "tabs" in on(), on())
    k2.send("\x1b[57443;3u\x1b[57443;1:3u", 0.5)    # Left Alt tapped on its own
    check("a tap of Alt keeps the file and leaves tab mode", "b.txt" in on() and "tabs" not in on()
          and "ad" not in open(os.path.join(proj2, "b.txt")).read(), on())
    k2.send(alt_tab, 0.5)                            # tab mode again
    k2.send("\x1b[B", 0.5)                           # Down
    check("tab mode: Down keeps the file and leaves tab mode", "b.txt" in on() and "tabs" not in on(), on())
    bar = k2.row(1).replace("F1 help", "       ").rstrip()
    lead = len(bar) - len(bar.lstrip())
    check("the tabs sit in the middle of the tab row", abs(lead - (COLS - len(bar))) <= 1, (lead, COLS - len(bar), k2.row(1)))
    k2.send("\x1b[99;3u", 0.3)                       # Alt+C, kitty's code
    check("Alt+C closes the file", "3 " not in k2.row(1) and "b.txt" not in k2.row(1), k2.row(1))
    k2.send("\x1b[110;3u", 0.3)                      # Alt+N
    check("Alt+N opens a new tab with a made-up ember name", re.search(r"3 [a-z]+-[a-z]+\.txt", k2.row(1)) is not None, k2.row(1))
    k2.close()

    # ---- modes (Alt+M) ----
    md = Term([shot_file := os.path.join(tmp, "modes.txt")])
    md.type("keep me")
    md.send("\x1bm", 0.4)                             # Alt+M
    check("Alt+M shows the modes box", "M O D E S" in md.text() and "Design" in md.text() and "Draw" in md.text())
    md.send("2", 0.4)
    check("2 switches to Design (empty for now)", "Design mode" in md.text() and "Design" in md.row(0), md.row(0))
    md.type("zzz")
    md.send("\x1bm", 0.3)
    md.send("1", 0.4)
    time.sleep(0.3)
    check("back in Text; typing in Design changed nothing", open(shot_file).read() == "keep me\n" and "Text" in md.row(0),
          repr(open(shot_file).read()))
    md.close()

    # ---- sy design / slide / diary start in that mode ----
    for word, name in (("design", "Design"), ("slide", "Slides"), ("diary", "Diary"), ("book", "Book"), ("draw", "Draw")):
        w = Term([word])
        check(f"sy {word} starts in {name} mode", f"{name} mode" in w.text() and name in w.row(0), w.row(0))
        w.send("\x1bq", 0.2)
        w.close()
    w = Term(["--new"])
    check("sy --new starts in Text mode", "Text" in w.row(0) and "mode" not in w.row(ROWS // 2), w.row(0))
    w.close()

    # ---- the line from the screenshot: Left / Right steps ----
    shot = os.path.join(tmp, "shot.c")
    open(shot, "w").write("char *parts[MAX_PARTS];\n")
    c = Term([shot])
    got = []
    for _ in range(9):
        c.key("right", wait=0.08)
        got.append(cursor(c)[1] - 5)
    check("Right on char *parts[MAX_PARTS]; stops after char * parts [ MAX _ PARTS ] ;",
          got == [4, 6, 11, 12, 15, 16, 21, 22, 23], got)
    back = []
    for _ in range(9):
        c.key("left", wait=0.08)
        back.append(cursor(c)[1] - 5)
    check("Left goes back to the start of each step", back == [22, 21, 16, 15, 12, 11, 6, 5, 0], back)
    c.close()

    # ---- big file: colours follow the screen ----
    big = os.path.join(tmp, "big.py")
    with open(big, "w") as f:
        for i in range(20000):
            f.write(f"def f{i}(x):\n    return x + {i}  # line\n")
    b = Term([big])
    b.key("alt+e", wait=0.6)
    row = next((y for y in range(ROWS) if "def f19999" in b.row(y)), 0)
    line = b.row(row)
    kw = b.screen.buffer[row][line.index("def")].fg if "def" in line else ""
    check("big file: jump to the end, colours follow", kw.lower() == "ff3704", f"{line!r} {kw}")

    # ---- window resize ----
    import fcntl, struct, termios
    fcntl.ioctl(b.fd, termios.TIOCSWINSZ, struct.pack("HHHH", 20, 70, 0, 0))
    b.screen.resize(20, 70)
    os.kill(b.pid, signal.SIGWINCH)
    b.pump(0.5)
    check("redraws after the window is resized", "Ln 40000" in b.row(18 - BAR), b.row(18 - BAR))
    b.close()

    # ---- terminals with fewer colours ----
    for term, colorterm, label in (("xterm-256color", "", "256 colours"), ("linux", "", "16 colours (Linux console)")):
        c = Term([path], env={"TERM": term, "COLORTERM": colorterm})
        ok = "S Y M B O L I Z E R" in c.row(0) and "def greet" in c.row(2) and "Ln 1, Col 1" in c.row(ROWS - BAR - 2)
        c.send("\x1b[F")                            # End
        ok = ok and cursor(c)[1] > 5
        check(f"works in a {label} terminal", ok, c.row(0))
        c.send("\x1bq")                              # Alt+Q, older terminals' code
        check(f"Alt+Q quits at once when saved ({label})", c.exited())
        c.close()

    # ---- the central zone: drag a margin handle with the mouse ----
    zf = os.path.join(tmp, "zone.go")
    open(zf, "w").write("package main\n\nfunc main() {}\n")
    zt = Term([zf])
    start = zt.row(2).index("1 package")
    zt.screen.resize(ROWS, 160)
    import fcntl, struct, termios
    fcntl.ioctl(zt.fd, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, 160, 0, 0))
    os.kill(zt.pid, signal.SIGWINCH)
    zt.pump(0.5)
    wide_start = zt.row(2).index("1 package")
    check("on a wide window the text sits in a centred zone", wide_start > 20, (start, wide_start))
    handle = max(i for i, ch in enumerate(zt.row(3)[:wide_start]) if ch in "│┃")
    zt.send(f"\x1b[<0;{handle+1};4M\x1b[<32;{handle+11};4M\x1b[<0;{handle+11};4m", 0.5)
    moved = zt.row(2).index("1 package")
    check("dragging the left handle 10 columns in moves the text 10 columns", moved in (wide_start + 9, wide_start + 10), (wide_start, moved))
    check("the new width is shown and remembered", "Central zone:" in zt.text() and "Remembered" in zt.text(), zt.row(ROWS - BAR - 1))
    zt.close()

    # ---- lock-key lamps in the status bar (outside kitty) ----
    run = tempfile.mkdtemp()
    open(os.path.join(run, "emberline-locks.json"), "w").write('{"caps": false, "num": true, "scroll": false, "fn": true}')
    lp = Term([os.path.join(tmp, "lamps.txt")], env={"XDG_RUNTIME_DIR": run, "KITTY_WINDOW_ID": ""})
    time.sleep(1.2); lp.pump(0.2)
    row = lp.row(ROWS - BAR - 2)
    check("status bar shows the lock lamps", "A 1 ↕ ƒ" in row, row)
    i = row.index("A 1 ↕ ƒ")
    colours = [lp.screen.buffer[ROWS - BAR - 2][i + k].fg for k in (0, 2)]
    check("Caps off is ash, Num on is gold", colours == ["6a2814", "ff8a1a"], colours)
    open(os.path.join(run, "emberline-locks.json"), "w").write('{"caps": true, "num": true, "scroll": false, "fn": true}')
    time.sleep(1.3); lp.pump(0.2)
    check("pressing Caps Lock lights its lamp within a second", lp.screen.buffer[ROWS - BAR - 2][i].fg == "ff8a1a",
          lp.screen.buffer[ROWS - BAR - 2][i].fg)
    lp.close()

    # ---- the lock plate, when sy fills the screen ----
    import json, socket, threading
    run = tempfile.mkdtemp()
    answer = {"title": "plate.txt — Symbolizer", "fullscreen": 2, "pid": os.getpid()}
    os.makedirs(os.path.join(run, "hypr", "e2e"))
    hypr = socket.socket(socket.AF_UNIX)
    hypr.bind(os.path.join(run, "hypr", "e2e", ".socket.sock"))
    hypr.listen()

    def pretend_hyprland():
        while True:
            try:
                c, _ = hypr.accept()
            except OSError:
                return
            if c.recv(64) == b"j/activewindow":
                c.sendall(json.dumps(answer).encode())
            c.close()
    threading.Thread(target=pretend_hyprland, daemon=True).start()

    def locks(caps):   # written the way emberline-locks writes it: a new file renamed over the old
        state = os.path.join(run, "emberline-locks.json")
        open(state + ".tmp", "w").write(json.dumps({"caps": caps, "num": True, "scroll": False, "fn": True}))
        os.replace(state + ".tmp", state)
    locks(False)
    pl = Term([os.path.join(tmp, "plate.txt")], env={"XDG_RUNTIME_DIR": run, "HYPRLAND_INSTANCE_SIGNATURE": "e2e"})
    pl.pump(0.3)
    check("lock plate: not there at the start", "SCROLL" not in pl.text())
    locks(True)
    pl.pump(0.3)
    rows = [y for y in range(ROWS) if "SCROLL" in pl.row(y)]
    check("fullscreen: Caps Lock brings the plate up at once", rows != [] and "CAPS" in pl.row(rows[0]), pl.text())
    if rows:
        y = rows[0]
        check("it sits at the bottom right, just above the info line", y == ROWS - BAR - 3 - 4 and pl.row(y).rstrip().endswith("│"),
              (y, pl.row(y)))
        x = pl.row(y).index("CAPS")
        lit, dark = pl.screen.buffer[y][x].fg, pl.screen.buffer[y][pl.row(y).index("SCROLL")].fg
        check("Caps is lit gold, Scroll (off) is ash", int(lit[:2], 16) > 200 and int(dark[:2], 16) < 120, (lit, dark))
    pl.pump(2.3)
    check("the plate fades away by itself", "SCROLL" not in pl.text(), pl.text())
    answer["fullscreen"] = 0
    locks(False)
    pl.pump(0.4)
    check("not fullscreen: no plate in sy (the desktop shows its own)", "SCROLL" not in pl.text())
    answer["fullscreen"], answer["title"] = 2, "zsh"
    locks(True)
    pl.pump(0.4)
    check("another window fullscreen: no plate in sy", "SCROLL" not in pl.text())
    pl.close()
    hypr.close()

    # ---- web files: Emmet and auto-correct ----
    web = os.path.join(tmp, "web")
    os.makedirs(os.path.join(web, "images"))
    open(os.path.join(web, "images", "logo.png"), "wb").write(
        bytes.fromhex("89504e470d0a1a0a0000000d49484452000000030000000208020000001216f14d"))
    open(os.path.join(web, "page.html"), "w").write("")
    t = Term([os.path.join(web, "page.html")])
    t.type("ul>li.item$*2")
    t.key("tab", wait=0.3)
    check("Tab expands ul>li.item$*2", '<ul>' in t.row(2) and '<li class="item1"></li>' in t.row(3)
          and '<li class="item2"></li>' in t.row(4) and '</ul>' in t.row(5), t.text())
    t.type("one")
    t.key("tab")
    t.type("two")
    check("Tab jumps to the next empty place", "item1\">one</li>" in t.row(3) and "item2\">two</li>" in t.row(4),
          (t.row(3), t.row(4)))
    t.key("alt+e", "enter")
    t.type("<section>")
    check("typing <section> closes it", "<section></section>" in t.row(6), t.row(6))
    t.key("enter")
    t.type('<img src="Images/Logo.PNG"')
    check("path auto-correct fixes Images/Logo.PNG", '<img src="images/logo.png"' in t.row(7), t.row(7))
    check("the message says what was fixed", "images/logo.png" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))
    t.close()

    open(os.path.join(web, "style.css"), "w").write("a {\n    \n}\n")
    t = Term([os.path.join(web, "style.css")])
    t.key("down", "end")
    t.type("m10-20")
    t.key("tab", wait=0.3)
    check("CSS: Tab expands m10-20", "margin: 10px 20px;" in t.row(3), t.row(3))
    t.key("enter")
    t.type("colour:")
    check("CSS auto-correct: colour → color", "color:" in t.row(4) and "colour" not in t.row(4), t.row(4))
    t.key("ctrl+z", wait=0.3)
    check("Ctrl+Z puts the slip back", "colour:" in t.row(4), t.row(4))
    t.type(" red;")
    t.key("enter")
    t.type("dispaly: flx;")
    check("CSS auto-correct: dispaly: flx → display: flex", "display: flex;" in t.row(5), t.row(5))
    t.key("enter")
    t.type("backg")
    check("CSS: typing backg shows a list with background-color", "background-color" in t.text(), t.text())
    t.key("tab", wait=0.3)
    check("Tab takes background and adds : ;", "background: ;" in t.row(6), t.row(6))
    check("then the values list shows", "transparent" in t.text(), t.text())
    t.type("tom")
    t.key("tab", wait=0.3)
    check("Tab takes tomato", "background: tomato;" in t.row(6), t.row(6))
    t.type(";")
    t.key("enter")
    t.type("color:")
    check("color: adds the ; after the cursor", "color:;" in t.row(7), t.row(7))
    t.type(" red;")
    check("typing ; steps over the one there", "color: red;" in t.row(7) and ";;" not in t.row(7), t.row(7))
    t.close()

    open(os.path.join(tmp, "pairs.go"), "w").write("package main\n\nvar counterValue int\n\n")
    t = Term([os.path.join(tmp, "pairs.go")])
    t.key("down", "down", "down", "down")
    t.type("f(")
    check("( adds its )", "f()" in t.text(), t.text())
    t.type('"hi")')
    check('" adds its ", and ) steps over', 'f("hi")' in t.text() and 'f("hi"))' not in t.text(), t.text())
    t.key("enter")
    t.type("cou")
    check("Go: typing cou offers counterValue", t.text().count("counterValue") >= 2, t.text())
    t.key("tab", wait=0.3)
    check("Tab takes counterValue", sum("counterValue" in r and "var" not in r for r in t.screen.display) == 1
          and "cou\n" not in t.text(), t.text())
    t.close()

    # ---- CSS unit hints: a dim shadow with the recommended unit ----
    open(os.path.join(tmp, "units.css"), "w").write("a {\n    \n}\n")
    t = Term([os.path.join(tmp, "units.css")])
    t.key("down", "end")
    t.type("font-size: 16")
    check("typing font-size: 16 shows the shadow px → 1rem", "font-size: 16px → 1rem;" in t.text(), t.text())
    check("the message says why", "1rem" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))
    t.key("tab", wait=0.3)
    check("Tab writes 1rem", "font-size: 1rem;" in t.text() and "→" not in t.text(), t.text())
    t.key("end", "enter")
    t.type("height: ")
    check("an empty height shows auto as a shadow", "height: auto;" in t.text(), t.text())
    t.close()

    # ---- AltGr + L: the Learn card, open at what the cursor is on ----
    open(os.path.join(tmp, "learn.css"), "w").write("a {\n  font-size: 16px;\n}\n")
    t = Term([os.path.join(tmp, "learn.css")])
    t.key("down", "end", "left", "left")              # on the px of 16px
    t.send("ł".encode(), 0.4)
    check("AltGr+L opens the Learn box", "L E A R N" in t.text(), t.text())
    check("on 16px it opens Units at px", "Units: which to use" in t.text() and "▸ px" in t.text(), t.text())
    check("the line has What and Like", "What" in t.text() and "Like" in t.text(), t.text())
    t.key("right")
    check("Right goes to the next section", "Sizes that adapt" in t.text(), t.text())
    t.send("\t", 0.3)
    check("Tab shows another language", "HTML" in t.text(), t.text())
    t.key("esc")
    check("Esc closes it and leaves the text alone", "L E A R N" not in t.text() and "font-size: 16px" in t.text(), t.text())
    t.close()

    # ---- a file another program changes reloads by itself ----
    watched = os.path.join(tmp, "watched.txt")
    open(watched, "w").write("first line\nsecond line\n")
    t = Term([watched])
    time.sleep(0.3)
    open(watched, "w").write("first line\nchanged by git\nsecond line\n")
    os.utime(watched, (time.time() + 2, time.time() + 2))
    t.pump(1.5)
    check("a file changed by another program reloads by itself", "changed by git" in t.text(), t.text())
    check("the message says so", "Another program changed" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))
    t.key("ctrl+z", wait=0.3)
    check("Ctrl+Z takes the outside change back", "changed by git" not in t.text(), t.text())
    t.pump(0.5)
    check("and that is saved too", "changed by git" not in open(watched).read(), open(watched).read())
    t.close()

    # ---- Alt+D deletes a line, Alt+B a block (bracket to bracket) ----
    open(os.path.join(tmp, "blocks.go"), "w").write(
        "package main\n\nfunc f() {\n\tif x {\n\t\ty()\n\t}\n\tz()\n}\n\nfunc g() {}\n")
    t = Term([os.path.join(tmp, "blocks.go")])
    t.key("down", "down")                                   # on func f() {
    col = cursor(t)[1]
    t.key("alt+down")
    check("Alt+Down on func f() { = its closing }", cursor(t) == (9, col), cursor(t))
    t.key("alt+up")
    check("Alt+Up on the closing } = back to func f() {", cursor(t) == (4, col), cursor(t))
    t.key("down", "down", "down", "down")                   # on z()
    t.key("alt+d")
    check("Alt+D deletes the line", "z()" not in t.text() and "}" in t.row(8), t.text())
    t.key("up", "up")                                       # on y()
    t.key("alt+b")
    check("Alt+B deletes the if block, bracket to bracket", "if x" not in t.text() and "y()" not in t.text()
          and "func f() {" in t.row(4) and "}" in t.row(5), t.text())
    check("Alt+B says what it deleted", "Deleted the block" in t.row(ROWS - BAR - 1), t.row(ROWS - BAR - 1))
    t.key("ctrl+z", wait=0.3)
    check("one Ctrl+Z brings the block back", "if x {" in t.row(5) and "y()" in t.row(6), t.text())
    t.close()

    open(os.path.join(tmp, "digits.go"), "w").write("i = 10\n")
    t = Term([os.path.join(tmp, "digits.go")])
    col = cursor(t)[1]
    t.key("right", "right")                                 # past i, past =
    t.key("right")
    check("Right stops after the 1 of 10", cursor(t) == (2, col + 5), cursor(t))
    t.key("right")
    check("Right stops after the 0 of 10", cursor(t) == (2, col + 6), cursor(t))
    t.close()

    open(os.path.join(tmp, "blocks.html"), "w").write(
        "<body>\n<main>\n  <p>a</p>\n\n  <p>b</p>\n</main>\n</body>\n")
    t = Term([os.path.join(tmp, "blocks.html")])
    t.key("down")                                           # on <main>
    col = cursor(t)[1]
    t.key("alt+down")
    check("Alt+Down on <main> = its </main>", cursor(t) == (7, col), cursor(t))
    t.key("alt+up")
    check("Alt+Up on </main> = back to <main>", cursor(t) == (3, col), cursor(t))
    t.close()

    # ---- word wrap and the build number ----
    longp = os.path.join(tmp, "long.go")
    open(longp, "w").write("package main\n\n// " + " ".join(f"w{i:02d}" for i in range(60)) + " end\nvar x = 1\n")
    t = Term([longp])
    check("word wrap: the whole long line shows, its last word too", "w59 end" in t.text() and "w00" in t.text(), t.text()[:600])
    check("word wrap: it carries on in the next row, with no line number",
          re.search(r"│ +w19 ", t.row(5)) is not None, t.row(5))
    rows = [t.row(y) for y in range(ROWS)]
    end_y = next(y for y, r in enumerate(rows) if "w59 end" in r)
    check("word wrap: the next line comes after all its rows", "4 var x = 1" in rows[end_y + 1], rows[end_y + 1])
    t.key("down", "down")
    col = cursor(t)[1]
    t.key("down")
    check("word wrap: Down goes into the line's second row", cursor(t) == (5, col), cursor(t))
    status = t.row(ROWS - BAR - 2)
    check("status bar shows the build number", "build " in status, status)
    t.close()

    # ---- file manager: Right opens a folder's files, Shift+Right only text ----
    proj3 = os.path.join(tmp, "proj3")
    os.makedirs(os.path.join(proj3, "pics"))
    for name, data in [("a.go", b"package a\n"), ("notes.txt", b"notes\n"), ("empty.md", b""),
                       ("logo.svg", b"<svg></svg>\n"), ("photo.png", b"\x89PNG\r\n\x1a\n\x00\x00")]:
        open(os.path.join(proj3, "pics", name), "wb").write(data)
    t = Term([proj3])
    t.key("down")                                           # on pics/
    t.key("right", wait=0.4)
    check("Right on a folder opens every file in it as tabs",
          "Opened 5 files" in t.row(ROWS - BAR - 1) and "photo.png" in t.row(1) and "a.go" in t.row(1),
          (t.row(1), t.row(ROWS - BAR - 1)))
    t.close()
    t = Term([proj3])
    t.key("down")
    t.send("\x1b[1;2C", 0.4)                                # Shift+Right
    check("Shift+Right opens only text with something in it",
          "Opened 2 files" in t.row(ROWS - BAR - 1) and "Skipped 3" in t.row(ROWS - BAR - 1) and "photo" not in t.row(1),
          (t.row(1), t.row(ROWS - BAR - 1)))
    t.close()
    check("opening the folder changed no file", open(os.path.join(proj3, "pics", "photo.png"), "rb").read()
          == b"\x89PNG\r\n\x1a\n\x00\x00")

    # ---- info line, weather and colours (at the end: themes are remembered) ----
    os.makedirs(os.path.join(FAKE_HOME, ".cache", "emberline"), exist_ok=True)
    open(os.path.join(FAKE_HOME, ".cache", "emberline", "weather.json"), "w").write(
        '{"latitude": 51.5, "longitude": -0.13, "_fetched": 1, "current": {"temperature_2m": 12, '
        '"apparent_temperature": 8, "relative_humidity_2m": 75, "is_day": 0, "weather_code": 51, '
        '"wind_speed_10m": 17, "wind_direction_10m": 266, "wind_gusts_10m": 36}, '
        '"daily": {"temperature_2m_max": [13], "temperature_2m_min": [9]}, "hourly": {"time": [], "precipitation_probability": []}}')
    e2e_wide = Term([os.path.join(tmp, "colour.txt")])
    time.sleep(0.5)
    e2e_wide.pump(0.3)
    info = e2e_wide.row(ROWS - BAR - 3)
    check("info line: time and date in words (the mode is in the top panel)", "Text mode" not in info and any(
        w in info for w in ("past", "to", "o'clock", "MIDNIGHT", "NOON")), info)
    check("info line: weather from the shared cache", "Light drizzle 12°" in info and "feels 8°" in info, info)
    e2e_wide.send("µ".encode(), 0.4)
    check("µ opens the colour switcher", "C O L O U R S" in e2e_wide.text())
    e2e_wide.send("\x1b[C", 0.4)
    check("moving shows the colours at once", near(e2e_wide.screen.buffer[4][2].bg, "1c1c1c"),
          e2e_wide.screen.buffer[4][2].bg)
    e2e_wide.send("\x1b", 0.4)
    check("Esc puts the old colours back", near(e2e_wide.screen.buffer[4][2].bg, "161616"),
          e2e_wide.screen.buffer[4][2].bg)
    e2e_wide.close()

    failed = [n for n, ok in results if not ok]
    print(f"\n{len(results) - len(failed)} of {len(results)} checks passed.")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
