<div align="center">

<img src="docs/media/banner.svg" alt="Symbolizer" width="900">

<br>

<img src="https://img.shields.io/badge/Go-1.27-ff6600?style=for-the-badge&logo=go&logoColor=white&labelColor=161616" alt="Go 1.27">
<img src="https://img.shields.io/badge/Bubble%20Tea-v2-ff8a1a?style=for-the-badge&labelColor=161616" alt="Bubble Tea v2">
<img src="https://img.shields.io/badge/Lip%20Gloss-v2-ffb400?style=for-the-badge&labelColor=161616" alt="Lip Gloss v2">
<img src="https://img.shields.io/badge/brick-inside-ff3704?style=for-the-badge&labelColor=161616" alt="brick inside">

### Your whole workspace, in the terminal.
Write and code · keep a diary · design rooms · draw · read your PDFs · stamp pages into books · make programs from plain English

Embers on charcoal. It saves by itself.

[Install](#-install) · [Keys](#-keys) · [Modes](#-modes) · [Stamper](#-stamper) · [Brick](#-brick) · [Design](#-design) · [More](#-more)

<br>

<img src="docs/media/hero.png" alt="Symbolizer editing a Go file: the SYMBOLIZER top panel, centred code, the time and date in words, and the status bar with the build name in the centre" width="880">

</div>

<br>

## ✦ Install

```sh
git clone https://github.com/tuniveza/symbolizer
cd symbolizer
go build -o sy .
ln -s "$PWD/sy" ~/.local/bin/sy
```

Needs **Go 1.27**. Best in **[kitty](https://sw.kovidgoyal.net/kitty/)** with a **Nerd Font**.

```text
sy                 carry on where you left off
sy notes.txt       open a file          sy ~/web     the folder's own session
sy --new           a new session        sy -t        every text file here, as tabs
sy diary           Diary                sy manager   Manager
sy brick           Brick                sy design    Design
sy draw            Draw                 sy book.stamped   Stamper
```

**F1** shows every key · **Alt + Q** quits · nothing is ever unsaved

<br>

## ✦ Keys

Hold a key and the arrows change what they do. The status bar always says which.

<div align="center">
<img src="docs/media/keymodes.svg" alt="Key modes: no key is text, Shift is highlighter, Ctrl is position, Alt is line, Alt + Shift is movement" width="880">
</div>

| Hold | The arrows |
|:---:|:---|
| — | step a word |
| **Shift** | highlight |
| **Ctrl** | step a letter |
| **Alt** | jump to the line's ends, or a block |
| **Alt + Shift** | move the text or the line |

<div align="center">
<img src="docs/media/moving.gif" alt="Stepping by word, by letter, to the line's ends, indenting, highlighting and moving lines" width="880">
</div>

<br>

## ✦ Modes

**Alt + M** switches between them (or **Alt + M**, then the mode's number).

| | |
|:---|:---|
| **Text** | The editor. A centred column, syntax colours, Emmet in web files, brackets that close themselves. |
| **Design** | A board made of text: rooms with walls, a floor and windows. [See below](#-design). |
| **Diary** | A chapter a day, plain-text pages. **Left / Right** turn pages, **Alt + N** a new one. |
| **Draw** | Draw with the terminal: pen, fineliner, pencil, marker, highlighter, glitter pen and brush, on a blank drawing or as a layer over a note. |
| **Manager** | Everything in `~/an` on one screen: each category, project and folder, its size and last change. Type to search, **F6** run, **F7** build. |
| **Brick** | Programs written in plain English. [See below](#-brick). |
| **Codex** | Books you can play: pages of text, pictures, drawings, symbols and buttons. **E** edits. **Alt + arrows** move a thing. **B** gives any thing a border (16 kinds). **Y** changes a button's look (16 kinds). **+ / −** make any thing bigger or smaller, or drag its corner **◢** with the mouse. Pictures fill their space; **Z** shows one whole. On the cover, **B** picks its frame (gilt, 16 borders, or none) and **Alt+B** every page's border. **Q** goes back to Design when the codex was opened there. |
| **Read** | Every PDF on the computer, on shelves, each page in full colour. **AltGr + R** opens the reader beside the code. Click a line on a contents page to go to that page: the printed page number is matched to the PDF's own page. |
| **Stamper** | Write as in Text, then stamp titles, text blocks, tables, diagrams and footers, and make codex pages from them. [See below](#-stamper). |

<div align="center">
<img src="docs/media/diary.gif" alt="Diary pages turned one by one, the all-pages view, then the modes box" width="880">
</div>

<br>

## ✦ Stamper

Write as you would in Text mode. Then **stamp** each part of the page with what it is.
Each kind gets its own frame, and the stamps turn into finished **codex pages**.

<div align="center">
<img src="docs/media/stamper.gif" alt="Stamper: plain paragraphs stamped in one go as a title, text blocks and a footer, a table made and filled in the table editor, then made into a codex page and opened" width="880">
</div>

| Key | |
|:---:|:---|
| **Alt + 1 … 5** | stamp a ◆ title · ¶ text block · ╬ table · ◇ diagram · ▁ footer |
| **Alt + 0** | take the stamp off |
| **Ctrl + T** | the stamp menu |
| **Alt + Shift + A** | stamp the rest: each page starts with a title, each paragraph is a text block, a footer ends the page |
| **Alt + Shift + C** | make the codex from the stamped pages (again: update it) |

**Alt + 3** on a table opens the **table editor**: type in a cell, **Tab** to the next one.
**Alt + arrows** add a row or column, **Alt + Shift + arrows** move one, **Alt + D** deletes a row.
**Alt + I** puts a picture in a cell; it is copied next to the file. **Alt + S** inserts a symbol.

Stamps are plain lines in the file (`◆ title`), so a `.stamped` file is still a text file.
Opening a `.stamped` file starts Stamper by itself.

<br>

## ✦ Brick

[brick](brick/) turns plain English into real Linux programs. It lives in this repo.
In Brick mode every word is coloured by what brick reads it as.

<img src="docs/media/brick.gif" alt="Brick mode: typing plain English, the bricks in use building up live, the brain inventing a 'splash' action, then Alt + R fixing the line and running the program" width="880">

*Type plain English. The brain checks each line. **Alt + R** writes in its fixes and runs it.*

| Key | |
|:---:|:---|
| **Alt + R** | run it: built while you type, so it starts at once |
| **Alt + C** | check every line again |
| **Alt + P** | pick one of the brain's fixes (**Esc** back) |
| **Alt + B** | the builder: the program as blocks, with a tray of only the bricks that fit |
| **Alt, Alt, B** | tap Left Alt twice, then B: brick mode from any mode |
| **F12** | brick learning on / off, in any mode |

One panel under the text shows the brain's reading of each line, live:
**✓** read as written · **→** understood as something else · **✗** can't build yet, and why · **?** may not do what you meant, with its fix under it.
Each line shows how many bytes it builds.

When the brain has a fix, **Alt + R** writes it in before running. **Ctrl + Z** takes it back.
The brain learned where messy directions end from thousands of scrambled paragraphs, so colours and places stay with the right line.
On brick's hardest messy-English test (40 run-on paragraphs, `brick/tools/bench.py`) it builds all 40 exactly as meant; on fresh scrambled paragraphs about 95%.
Every word has its own universe (1.4 million, from WordNet, Wiktionary, ConceptNet and the brain's own links): `python3 -m trainer.words position` shows one.
It also knows the whole English dictionary (WordNet and Wiktionary): about 1,000 more verbs, each test-built (`holler hello` writes hello), plus colours, places and chatter it never shows.
The language model teaches the brain: what it reads right is learned, so the brain reads it by itself next time.
Programs carry only the routines they use: `write hello` is 335 bytes.
An empty file shows lines to start with. **F1** has the rest.

brick learns from what you write. It stays on your computer.
Your diary is read only when you switch it on.

<br>

## ✦ Design

A board you build with text: shapes with pictures, pages, notes, cabinets, drawers, racks, boards and boxes.

- **Alt + N** places a new thing. **Drag** to move. **X X** deletes. **Ctrl + Z** undoes.
- **Arrows** jump between things. **Tab** writes in one.
- **Drop files** from your file manager onto the board.
- Every room has **4 walls** and a **floor**, each a board of its own. **AltGr + R** spins to the next wall; **AltGr + F** looks down at the floor, the place for unfinished things.
- Each room has a few **windows** with the town outside, and little text people going about.
- **M** plays chiptune music, on or off.
- **AltGr + N, then R** adds a room (with a door to it); **W** a wall; **L** a level (with stairs). **Enter** or **Space** on a door or stairs goes through.
- Labels and name plates are written **on the board**. **Tap Alt, then Space** adds the chosen one to a selection; **Alt + A** gives the selection one name plate.

<div align="center">
<img src="docs/media/design.gif" alt="A picture in an octagon, its layouts, a cabinet, a page and a note placed and filed" width="880">
<br><br>
<img src="docs/media/design4.gif" alt="A cabinet's doors open and shut; a drawer unit's drawers slide out one by one" width="880">
</div>

<br>

## ✦ More

| | |
|:---|:---|
| **Files** | **Alt + O** opens the file manager. Type to find any file. |
| **Terminal** | **AltGr + T** opens a kitty terminal under the text. |
| **Themes** | **Alt + T** or **AltGr + M**: six themes, shown live on your text. |
| **Learn** | **AltGr + L**: how to write the language you're in, today. |
| **Sessions** | Everything open together (tabs, folder, panels) stays open until you close it, even when sy closes. **AltGr + S** shows it; then **N** new, **Q** close. Text with no name is kept anyway, and given a name from what it says. |
| **Panels** | **AltGr + P** is panel mode: **N** new, **Q** close, **Alt + arrows** go to a panel, **Shift + arrows** move it to any side, **R** resize, **Esc** leaves. **AltGr + Shift + P** grabs a panel: the arrows move it, **P** leaves it. |
| **Build and run** | **F5** or **AltGr + B** in Text mode: builds the folder with its own `make.sh` (or `Makefile`) and runs it in a window over the code. **F6** moves the program between sy and its own window. **Shift + F5** stops it. |
| **Micro** | **Alt + Space**: a small panel with a stopwatch, a pomodoro, a timer and a tally, all in words ("four minutes and twelve seconds"). The stopwatch says each minute that goes by. |

<div align="center">
<img src="docs/media/themes.gif" alt="The six themes shown on the editor in turn" width="880">
<br>
<sub>Emberistal · Emberline · Molten · Ash · Cinder · Daybreak</sub>
</div>

<details>
<summary><b>kitty and Hyprland setup</b></summary>

<br>

kitty keeps **Ctrl + Shift + arrows** for itself. Give them to Symbolizer in `kitty.conf`:

```conf
map --when-focus-on title:Symbolizer kitty_mod+left
map --when-focus-on title:Symbolizer kitty_mod+right
map --when-focus-on title:Symbolizer kitty_mod+up
map --when-focus-on title:Symbolizer kitty_mod+down
```

In Hyprland, let **Alt + Tab** through when the active window's title ends in "— Symbolizer".

</details>

<details>
<summary><b>Tests</b></summary>

<br>

```sh
go test ./...          # every key and command
python3 tests/e2e.py   # the real sy in a test terminal (pip install pyte)
```

</details>

<br>

<div align="center">
<sub>Made by <a href="https://github.com/tuniveza">tuniveza</a> with Claude · Emberistal colours · ✦</sub>
</div>
