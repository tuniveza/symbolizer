<div align="center">

<img src="docs/media/banner.svg" alt="Symbolizer" width="900">

<br>

<img src="https://img.shields.io/badge/Go-1.27-ff6600?style=for-the-badge&logo=go&logoColor=white&labelColor=161616" alt="Go 1.27">
<img src="https://img.shields.io/badge/Bubble%20Tea-v2-ff8a1a?style=for-the-badge&labelColor=161616" alt="Bubble Tea v2">
<img src="https://img.shields.io/badge/Lip%20Gloss-v2-ffb400?style=for-the-badge&labelColor=161616" alt="Lip Gloss v2">
<img src="https://img.shields.io/badge/brick-inside-ff3704?style=for-the-badge&labelColor=161616" alt="brick inside">

### Your whole workspace, in the terminal.

Write and code · keep a diary · design rooms · draw<br>
read your PDFs · stamp pages into books<br>
build websites by pointing at them<br>
make programs from plain English

Embers on charcoal.<br>
It saves by itself.

[Install](#-install) · [Keys](#-keys) · [Modes](#-modes) · [Stamper](#-stamper) · [Web](#-web) · [Brick](#-brick) · [Design](#-design) · [More](#-more)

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

Needs **Go 1.27**.\
Best in **[kitty](https://sw.kovidgoyal.net/kitty/)** with a **Nerd Font**.

```text
sy                 carry on where you left off
sy notes.txt       open a file          sy ~/web     the folder's own session
sy --new           a new session        sy -t        every text file here, as tabs
sy diary           Diary                sy manager   Manager
sy brick           Brick                sy design    Design
sy draw            Draw                 sy book.stamped   Stamper
sy web             Web: your websites
```

**F1** shows every key · **Alt&nbsp;+&nbsp;Q** quits · nothing is ever unsaved

<br>

## ✦ Keys

Hold a key and the arrows change what they do.\
The status bar always says which.

<div align="center">
<img src="docs/media/keymodes.svg" alt="Key modes: no key is text, Shift is highlighter, Ctrl is position, Alt is line, Alt and Shift is movement" width="880">
</div>

| Hold | The arrows |
|:---:|:---|
| — | step a word |
| **Shift** | highlight |
| **Ctrl** | step a letter |
| **Alt** | jump to the line's ends, or a block |
| **Alt&nbsp;+&nbsp;Shift** | move the text or the line |

<div align="center">
<img src="docs/media/moving.gif" alt="Stepping by word and by letter, to the line's end, highlighting, then moving and indenting a line" width="880">
</div>

<br>

## ✦ Modes

**Alt&nbsp;+&nbsp;M** switches between them.\
Or press **Alt&nbsp;+&nbsp;M**, then the mode's number.

**✎ Text**\
The editor: a centred column with syntax colours.\
Emmet works in web files, and brackets close themselves.

**◧ Design**\
A board made of text: rooms with walls, a floor and windows.\
[See below](#-design).

**▣ Diary**\
A chapter a day, in plain-text pages.\
**Left&nbsp;/&nbsp;Right** turn the pages, and **Alt&nbsp;+&nbsp;N** starts a new one.

**✐ Draw**\
Draw with the terminal.\
It has a pen, a fineliner, a pencil and a marker.\
It also has a highlighter, a glitter pen and a brush.\
Draw on a blank drawing, or as a layer over a note.

**▦ Manager**\
Everything in `~/an` on one screen.\
Each folder shows its size and last change.\
Type to search.\
**F6** runs a project, and **F7** builds it.

**⧈ Brick**\
Programs written in plain English.\
[See below](#-brick).

**▥ Codex**\
Books you can play.\
Pages hold text, pictures, drawings, symbols and buttons.\
**E** edits, and **Alt&nbsp;+&nbsp;arrows** move a thing.\
**B** gives any thing a border (16 kinds).\
**Y** changes a button's look (16 kinds).\
**+&nbsp;/&nbsp;−** make a thing bigger or smaller.\
Or drag its corner **◢** with the mouse.\
Pictures fill their space, and **Z** shows one whole.\
On the cover, **B** picks its frame, and **Alt&nbsp;+&nbsp;B** every page's border.\
**Q** goes back to Design when the codex was opened there.

**❏ Read**\
Every PDF on the computer, on shelves, each page in full colour.\
**AltGr&nbsp;+&nbsp;R** opens the reader beside the code.\
Click a line on a contents page to go to that page.

**✠ Stamper**\
Write as in Text mode.\
Then stamp titles, text blocks, tables, diagrams and footers.\
The stamps turn into codex pages.\
[See below](#-stamper).

**◈ Web**\
A textual web browser for your own websites and the internet.\
Edit any page right on the page: no HTML or CSS to type.\
[See below](#-web).

<div align="center">
<img src="docs/media/diary.gif" alt="Diary pages turned one by one, the all-pages view, a new page written, then the modes box" width="880">
</div>

<br>

## ✦ Stamper

Write as you would in Text mode.\
Then **stamp** each part of the page with what it is.\
Each kind gets its own frame.\
The stamps turn into finished **codex pages**.

<div align="center">
<img src="docs/media/stamper.gif" alt="Stamper: plain paragraphs stamped in one go as a title, text blocks and a footer, a table made and filled in the table editor, then made into a codex page and opened" width="880">
</div>

| Key | |
|:---:|:---|
| **Alt&nbsp;+&nbsp;1&nbsp;…&nbsp;5** | ◆ title · ¶ text · ╬ table · ◇ diagram · ▁ footer |
| **Alt&nbsp;+&nbsp;0** | take the stamp off |
| **Ctrl&nbsp;+&nbsp;T** | the stamp panel: a small drawing of every frame, to pick from |
| **Alt&nbsp;+&nbsp;Shift&nbsp;+&nbsp;A** | stamp the rest: titles, text blocks and footers |
| **Alt&nbsp;+&nbsp;Shift&nbsp;+&nbsp;C** | make the codex, or update it |
| **Alt&nbsp;+&nbsp;Shift&nbsp;+&nbsp;W** | make a one-page website of it |

**Stamp by pointing**\
The toolbar under the text holds every stamp, each in its own colour.\
**Click** one to stamp the paragraph you are in.\
Highlight some lines first, and the stamp covers exactly those lines.\
**Drag** a frame's top or bottom edge to make its area bigger or smaller.\
Every click and drag is one **Ctrl&nbsp;+&nbsp;Z**.

Stamping the rest follows three rules.\
Each page starts with a title.\
Each paragraph is a text block.\
A footer ends the page.

**Alt&nbsp;+&nbsp;3** on a table opens the **table editor**.\
The table sits in the middle of the screen.\
Type in a cell, and **Tab** to the next one.\
**Alt&nbsp;+&nbsp;arrows** add a row or a column.\
**Alt&nbsp;+&nbsp;Shift&nbsp;+&nbsp;arrows** move one, and **Alt&nbsp;+&nbsp;D** deletes a row.\
**Alt&nbsp;+&nbsp;I** puts a picture in a cell, and copies it next to the file.\
**Alt&nbsp;+&nbsp;S** inserts a symbol.

Stamps are plain lines in the file, like `◆ title`.\
So a `.stamped` file is still a text file.\
Opening a `.stamped` file starts Stamper by itself.

<br>

## ✦ Web

A textual web browser, in ember colours.\
Your websites live in `~/web`, each one a single `.website` file.\
Pages from the internet open here too, as calm centred text.

<div align="center">
<img src="docs/media/web.gif" alt="Web mode: a website's page edited on the page. A paragraph's words typed in place, its colour picked in the look panel, a heading dragged in from the parts tray, and a block dragged to a new place" width="880">
</div>

**Edit on the page**\
Press **W** on any page of your site.\
**↑&nbsp;↓** choose a block: a heading, a paragraph, a picture, a button.\
Type, and its words change right there.\
`**bold**`, `*slanted*` and `[words](page)` are all the markup you need.

**Drag and drop**\
**Drag a block** up or down the page to move it.\
A tray of parts sits beside the page: headings, words, buttons, pictures, cards, tables.\
**Drag a part** onto the page, and it goes in where the line glows.\
Its words are ready to type.

| Key | |
|:---:|:---|
| **W** | edit on the page |
| **Enter**, or just type | change the chosen block's words |
| **Alt&nbsp;+&nbsp;S** | its look: colours, size, font, spacing, corners, border, width, shadow |
| **Alt&nbsp;+&nbsp;G** | the whole site's look |
| **Ctrl&nbsp;+&nbsp;T** | add a block: a heading, words, a button to a page, a card, a table … |
| **Drag** | move a block, or bring a part in from the tray |
| **Alt&nbsp;+&nbsp;↑&nbsp;↓** | move it up or down |
| **Alt&nbsp;+&nbsp;K** | make it a heading, a paragraph or a quote |
| **Delete** | take it out (press twice) |
| **Ctrl&nbsp;+&nbsp;Z** | undo |

The **look panel** lists every choice; **←&nbsp;→** pick one.\
Change just this block, every block like it on the page, or on every page.\
Colours show in sy at once.\
Sizes, fonts and spacing show in your browser: **Alt&nbsp;+&nbsp;O**.\
sy writes the HTML and CSS for you, and touches nothing else.

**The code is there when you want it**\
**E** opens the page's HTML and **S** its CSS, in sy's own editor with Emmet.\
**Alt&nbsp;+&nbsp;L** sends a button or a picture to another page of the site.\
**Alt&nbsp;+&nbsp;Shift&nbsp;+&nbsp;W** in Text mode or Stamper makes any file a one-page website.\
Videos play in a small floating window over sy.

<br>

## ✦ Brick

[brick](brick/) turns plain English into real Linux programs.\
It lives in this repo.\
In Brick mode, every word is coloured by what brick reads it as.

<img src="docs/media/brick.gif" alt="Brick mode: plain English typed line by line, the brain reading each line ('shout welcome' understood as 'write welcome'), then Alt+R building and running the program beside the code" width="880">

*Type plain English.*\
*The brain checks each line.*\
***Alt&nbsp;+&nbsp;R** writes in its fixes and runs it.*

| Key | |
|:---:|:---|
| **Alt&nbsp;+&nbsp;R** | run it: built while you type, so it starts at once |
| **Alt&nbsp;+&nbsp;C** | check every line again |
| **Alt&nbsp;+&nbsp;P** | pick one of the brain's fixes (**Esc** goes back) |
| **Alt&nbsp;+&nbsp;B** | the builder: the program as blocks.<br>Its tray holds only the bricks that fit. |
| **Alt,&nbsp;Alt,&nbsp;B** | tap Left Alt twice, then B: back to Design mode, from any mode |
| **F12** | brick learning on or off, in any mode |

A panel under the text shows the brain's reading of each line, live:

- **✓** read as written
- **→** understood as something else
- **✗** can't build yet, and why
- **?** may not do what you meant, with its fix under it

Each line shows how many bytes it builds.

When the brain has a fix, **Alt&nbsp;+&nbsp;R** writes it in before running.\
**Ctrl&nbsp;+&nbsp;Z** takes it back.\
The brain learned from thousands of scrambled paragraphs.\
It knows where messy directions end.\
So colours and places stay with the right line.

brick's hardest messy-English test has 40 run-on paragraphs.\
The test is `brick/tools/bench.py`.\
brick builds all 40 exactly as meant.\
On fresh scrambled paragraphs, it gets about 95% right.

Every word has its own universe: 1.4 million of them.\
They come from WordNet, Wiktionary and ConceptNet.\
The brain's own links add more.\
`python3 -m trainer.words position` shows one.

It also knows the whole English dictionary.\
That comes from WordNet and Wiktionary.\
That adds about 1,000 more verbs, each one test-built.\
For example, `holler hello` writes hello.\
It also knows colours, places and chatter it never shows.

The language model teaches the brain.\
What the brain reads right is learned.\
Next time, it reads it by itself.\
Programs carry only the routines they use: `write hello` is 335 bytes.\
An empty file shows lines to start with.\
**F1** has the rest.

brick learns from what you write.\
It stays on your computer.\
Your diary is read only when you switch it on.

<br>

## ✦ Design

A board you build with text.\
It holds shapes with pictures, pages and notes.\
It also holds cabinets, drawers, racks, boards and boxes.

- **Alt&nbsp;+&nbsp;N** places a new thing, and **drag** moves it.
- **X&nbsp;X** deletes, and **Ctrl&nbsp;+&nbsp;Z** undoes.
- **Arrows** jump between things, and **Tab** writes in one.
- In a container, **Tab** steps through its parts.
- **Q** closes the chosen container: drawers slide in, doors and lids shut.
- **Drop files** from your file manager onto the board.
- Every room has **4 walls** and a **floor**, each a board of its own.
- **AltGr&nbsp;+&nbsp;R** turns to the next wall.
- **AltGr&nbsp;+&nbsp;F** looks down at the floor, the place for unfinished things.
- Each room has a few **windows** with the town outside.
- Little text people go about in the town.
- **M** turns the chiptune music on or off.
- **AltGr&nbsp;+&nbsp;N**, then **R**, adds a room with a door to it.
- **AltGr&nbsp;+&nbsp;N**, then **W**, adds a wall, and **L** a level with stairs.
- **Enter** or **Space** on a door or stairs goes through.
- Labels and name plates are written **on the board**.
- **Tap Alt, then Space** adds the chosen thing to a selection.
- **Alt&nbsp;+&nbsp;A** gives the selection one name plate.

<div align="center">
<img src="docs/media/design.gif" alt="A picture in an octagon and its layouts, then a page and a note dragged onto a cabinet and filed" width="880">
<br><br>
<img src="docs/media/design4.gif" alt="A cabinet's doors open and shut; a drawer unit's drawers slide out one by one and a note is filed in one; on the next wall, notes pinned to a board are turned" width="880">
</div>

<br>

## ✦ More

**Files**\
**Alt&nbsp;+&nbsp;O** opens the file manager.\
Type to find any file.

**Terminal**\
**AltGr&nbsp;+&nbsp;T** opens a kitty terminal under the text.

**Themes**\
**Alt&nbsp;+&nbsp;T** or **AltGr&nbsp;+&nbsp;M** shows six themes, live on your text.

**Learn**\
**AltGr&nbsp;+&nbsp;L** shows how to write the language you're in, today.

**Sessions**\
Everything open together stays open until you close it.\
It stays open even when sy closes.\
That means the tabs, the folder and the panels.\
**AltGr&nbsp;+&nbsp;S** shows the sessions: **N** makes a new one, **Q** closes one.\
Text with no name is kept anyway, and named from what it says.

**Panels**\
**AltGr&nbsp;+&nbsp;P** is panel mode: **N** new, **Q** close, **R** resize, **Esc** leaves.\
**Alt&nbsp;+&nbsp;arrows** go to a panel.\
**Shift&nbsp;+&nbsp;arrows** move it to any side.\
**AltGr&nbsp;+&nbsp;Shift&nbsp;+&nbsp;P** grabs a panel: the arrows move it, and **P** lets go.

**Build and run**\
**F5** or **AltGr&nbsp;+&nbsp;B** in Text mode builds the folder.\
Then it runs the program over the code.\
It uses the folder's own `make.sh` or `Makefile`.\
**F6** moves the program between sy and its own window.\
**Shift&nbsp;+&nbsp;F5** stops it.

**Micro**\
**Alt&nbsp;+&nbsp;Space** opens a stopwatch, a pomodoro, a timer and a tally.\
They all speak in words: "four minutes and twelve seconds".\
The stopwatch says each minute that goes by.

<div align="center">
<img src="docs/media/themes.gif" alt="The six themes shown on the editor in turn" width="880">
<br>
<sub>Emberistal · Emberline · Molten · Ash · Cinder · Daybreak</sub>
</div>

<details>
<summary><b>kitty and Hyprland setup</b></summary>

<br>

kitty keeps **Ctrl&nbsp;+&nbsp;Shift&nbsp;+&nbsp;arrows** for itself.\
Give them to Symbolizer in `kitty.conf`:

```conf
map --when-focus-on title:Symbolizer kitty_mod+left
map --when-focus-on title:Symbolizer kitty_mod+right
map --when-focus-on title:Symbolizer kitty_mod+up
map --when-focus-on title:Symbolizer kitty_mod+down
```

In Hyprland, let **Alt&nbsp;+&nbsp;Tab** through to Symbolizer.\
Match windows whose title ends in "— Symbolizer".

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
