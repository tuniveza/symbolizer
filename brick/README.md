<p align="center">
  <img src="docs/banner.svg" alt="brick: plain English in, a real Linux program out" width="100%">
</p>

<p align="center">
  <img alt="Linux x86-64" src="https://img.shields.io/badge/makes-Linux%20x86--64%20programs-e2402a?style=flat-square">
  <img alt="Python 3, standard library only" src="https://img.shields.io/badge/python-3%20·%20standard%20library%20only-ff8a3d?style=flat-square">
  <img alt="No C compiler, no libc" src="https://img.shields.io/badge/no%20C%20compiler-no%20libc-ffb15c?style=flat-square">
</p>

<h3 align="center">Write it in English. Run it on Linux.</h3>

<p align="center">
  brick turns everyday English into a real program:<br>
  a few kilobytes of machine code, every byte written by brick itself.
</p>

<p align="center">
  <a href="#-try-it">Try it</a> ·
  <a href="#-the-language">The language</a> ·
  <a href="#-brick-mode">Brick mode</a> ·
  <a href="#-how-it-works">How it works</a> ·
  <a href="#-it-learns">It learns</a> ·
  <a href="#-commands">Commands</a>
</p>

<br>

## ✨ Try it

`game.txt`:

```text
write get ready, wait a random number from 1 to 5 seconds, write GO in green,
start a timer as t, wait for a key, write you took t seconds
```

```console
$ brick game.txt
```

That's a reaction-time game, in one sentence.
`./game` is a few hundred bytes to a few KB: only the routines it uses go in. No Python inside, no C compiler, no libraries.

<br>

## 🚀 Get it

brick lives in [Symbolizer](https://github.com/tuniveza/symbolizer)'s `brick/` folder.
It needs **Linux on x86-64** and **Python 3**. Nothing to install.

```console
$ git clone https://github.com/tuniveza/symbolizer.git
$ cd symbolizer/brick
$ python3 brick.py texts/examples/hello.txt
```

`brick help` lists everything it understands.

<br>

## 📖 The language

One direction or many per line. Join them with commas, `then` or `and`.

```text
write hello there in bold red
set x to 7, write x divided by 2                       → 3.50
ask "What is your name?" as name
if score is more than 10, write well done, otherwise write keep going
repeat 3 times: write hello
for each name in names write hello name
save score to best.txt
wait 500 milliseconds
put the console on the left side of the screen
```

**Windows of its own.** The program speaks Wayland and paints every pixel itself:

```text
open a window called Painter, 500 by 360, in navy
make a button called go saying Go at 20 20, 120 by 40, in orange with round corners
make a canvas called board below go, 400 by 240
when board is clicked, draw a red dot on board at the mouse x and the mouse y
```

Short is fine too: `write red text on window at left side` writes "red text" in red at the window's left.

**Your own words:**

```text
zap means write
to greet someone means write hi someone in green
```

**Messy is fine.** This builds the same program as the tidy version:

```text
ok so TOP of screen hello there in red;bg blue   then 2 secs wait lol
```

Finished programs to read and run are in [`texts/examples`](texts/examples).

<br>

## 🧱 Brick mode

`sy brick` opens brick inside Symbolizer.
Every word is coloured by what brick reads it as. Under it, a panel shows brick's whole system.

| Key | |
|:---:|:---|
| **Alt + R** | run it: the brain checks it first and writes in its fix |
| **Alt + C** | check it, and fix missing or misread steps |
| **Alt + P** | keys to the panel and back |
| **Alt + B** | the builder: blocks instead of text, and a tray of only the bricks that fit there |
| **Alt + N** | next panel: Bricks · Words · Decisions · Imagination · Neurons · Learning |
| **AltGr + D** | learning from your diary on / off |
| **AltGr + V** | the brains' voices on / off |
| **F12** | learning on / off, in any Symbolizer mode |

The **Bricks** panel shows every brick in use, live as you type, and what the brain thinks of each line.

The **builder** (**Alt + B**) shows the program as blocks. Lines indented under a loop sit inside it.
**Enter** opens the tray: only the bricks that fit there, your own blocks first. Fill in the holes and it writes the line.
**Shift + ↑↓** and **G** bundle blocks into a block of your own. It saves as the same English text.
A program with a window runs live beside the builder, with a text border (`+--[ title ]--`). It follows every block.
The mouse works too: a toolbar to click, blocks to drag, bricks to drag from the tray, and **⊞ Layout**:
the window drawn in text, its buttons and sprites drawn as what they are, to drag about or give an action.

**The GPU builder** (`brick builder game.txt`, or ◆ in sy's toolbar) is the same builder as its own window,
drawn on the graphics card: a factory of brick, iron and slate. Drag bricks in, move things on its stage,
fill in holes in the inspector. It edits the same file, so sy and the builder follow each other.

<br>

## ⚙️ How it works

No C, no Python in between. Straight from words to machine code.

```text
English  →  read  →  split into actions  →  x86-64 code  →  ELF file  →  ./game
```

Unsure of a word? The dictionary, WordNet, ConceptNet and the neurons help.
Every guess is built and checked before it's used.
When brick guessed, it tells you how it read the line.

**Bricks.** Every action is a brick: a piece of program with holes.
[`brickbook.txt`](brickbook.txt) lists them all. Each says what it **needs**, **creates** and **changes**.
Simple bricks are frozen bytes, like `48 B8 <text:text> E8 ->write_text`.

**The universe.** While it builds, brick keeps a map of every thing the program has
(`console 1`, `window 1`, `button 1 called start`). A brick only fits if what it needs is on the map.
Like Lego studs: plain label matching, no guessing. `brick map game.txt` shows the map.

**Things that come and go.** Bullets, enemies, stars: a kind and its pool of up to 1000.

```text
a star has x, y and speed
make a star with x 5 and speed 1
for each star:
  add its speed to its y
  if its y is more than 20, remove that star
write how many stars
```

**Games.** A 2D game world on top: a game loop, sprites, held keys, collisions.

```text
make a game called Space, 480 by 360 in black
the player is a green square 24 by 24 at 228 320
bullets are yellow dots 6 by 6
enemies are red circles 24 by 24
the arrow keys move the player 5
every bullet moves up 8
when space is pressed, make a bullet at the player
when a bullet touches an enemy:
  remove that bullet
  remove that enemy
  add 1 to score
show score
```

**Moves.** Every brick built is a move. A loop's bricks are moves inside it.

**Words to blocks.** Type words in the builder's tray, or `brick language "make it say hello twice"`.
The brain reads the line; when that builds, it's the block. Then come the bricks the words point at,
counted from every move in the log. It gets better the more brick is used. Each build adds its moves to
`~/.local/share/symbolizer/brick/moves.log`, ready for learning which words go with which moves.

<br>

## 🧠 It learns

brick keeps learning from what you write, by itself. **How a messy line is read is decided by the digital brain
alone** (`python3 -m trainer.mind "a line"`); brick's own language builds as written.

- **The archetypes make the practice.** Each of the brain's 48 archetypes says directions in its own way, with its
  own neuronal brain: the meaning's words are stimulated, heat spreads, words used alike light up, Ni's
  predictions set the order (`python3 -m trainer.speech "write hello in red at the top"`). Your own two archetypes
  type the way you do. The language model only adds to it now and then. Every saying keeps its meaning exactly.
- **One universal linkage decides.** Every word, role (words to show, colour, place, time, file ...), action and
  neighbour is a node; the practice links them, and lines that lead to wrong readings fade. A reading is right
  when its links hold together: `orange juice` stays together as words, `juice in orange` is a colour
  (`python3 -m trainer.links "a line"`). Every linked word must be accounted for, and too-close readings are
  left alone.
- **Every night at 3am** the archetypes make thousands of new practice lines, practise hardest on your lines it
  read wrong (each "Not what I meant" answer joins those), and the brain learns again (`brick-imagination.timer`).
- **Imagination neurons** predict the next word and propose new links. The compiler approves or rejects each one.
- **New bricks** are made from what it finds, only when they build exactly right.
- **A daemon** keeps learning in the background, at the lowest priority.
- **New actions**: a word brick has no action for gets one made of what brick can already do
  (`to shout something means write something in bold then beep`), proved by building it.
- **Voices** (off by default): each archetype says out loud what it's learning, in its own voice.
- **Everything stays on your computer.** Only single words go to a public dictionary.

All it learns is plain text in `trainer/data/`, to read, change or delete.

<br>

## 📟 Commands

| | |
|:---|:---|
| `brick game.txt` | build and run |
| `brick build game.txt` | build only |
| `brick gui` | open Brick mode in Symbolizer |
| `brick teach zap means write` | a new word, for every program |
| `brick export game.txt` | everything brick made, as plain text |
| `brick trainer neurons learn` | learn now (`score`, `repair FILE`, `words 20`) |
| `brick trainer neurons always` | keep learning in the background (`off`, `status`) |
| `brick trainer lessons 20` | the language model's readings, taught to the brain |
| `brick trainer voices 10` | 10 practice lines in the archetypes' voices |
| `brick trainer narrator on` | the brains' voices (`off`, `status`) |
| `brick map game.txt` | the universe: its things, its moves, what fits next |
| `brick book` | every brick, and what it needs, creates and changes |
| `brick help` | every phrase it knows |

<br>

## ⚠️ Good to know

- Programs run on **64-bit Linux (x86-64)** only.
- **Moving the console** needs the Hyprland desktop. Elsewhere it's skipped.
- The optional **neural reader** needs Ollama and a graphics card.

<br>

## 🙏 Credits

Two open sources of English, both in `trainer/data/sources`:

- **WordNet 3.0** © 2006 Princeton University. All rights reserved. Used under the WordNet licence, included at the top of every file in [`trainer/data/sources/wordnet`](trainer/data/sources/wordnet). https://wordnet.princeton.edu
- **ConceptNet 5.7**, Commonsense Computing Initiative, https://conceptnet.io, under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). [`conceptnet.tsv`](trainer/data/sources/conceptnet.tsv) is a filtered part (links touching brick's words), made by [`trainer/conceptnet.py`](trainer/conceptnet.py), shared under the same licence.

The optional neural reader uses [Ollama](https://ollama.com) and [Qwen 2.5](https://github.com/QwenLM/Qwen2.5), not included.

<br>

<p align="center">
  <sub>Made by <a href="https://github.com/tuniveza">tuniveza</a>. Fired in the kiln, one brick at a time. 🧱🔥</sub>
</p>
