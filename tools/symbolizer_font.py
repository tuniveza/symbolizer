#!/usr/bin/env python3
"""Symbolizer Mono: sy's own font (owner asked, 11 Dec 2026: "make a custom
font for sy that looks better than Agave"; the soft and warm look, C).

Made from Recursive (SIL Open Font License 1.1, tools/font-src/), set the
Symbolizer way:
  - monospaced and casual (MONO 1, CASL 1): soft, warm letters
  - a dotted zero, so 0 and O never mix up (Recursive's ss10, built in)
  - cursive italics (CRSV 1)
  - Regular 420, Bold 700, Italic, Bold Italic, a little narrow (like Agave)
  - small capitals (ᴀʙᴄ…), made from the capitals of a heavier cut
  - the Nerd Font icons sy uses (from Symbols Nerd Font Mono, MIT), scaled
    to sit in one cell

    python3 tools/symbolizer_font.py   -> fonts/SymbolizerMono-*.ttf, copied into ~/.local/share/fonts

Then python3 tools/mirror_font.py makes the flipped icons to match.
"""

import os
import shutil
import subprocess

from fontTools.ttLib import TTFont
from fontTools.ttLib.tables._c_m_a_p import cmap_format_12
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools import subset
from fontTools.varLib import instancer

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SOURCE = os.path.join(HERE, "tools", "font-src", "Recursive_VF_1.085.ttf")
ICONS = "/usr/share/fonts/TTF/SymbolsNerdFontMono-Regular.ttf"
FAMILY = "Symbolizer Mono"
OUT = os.path.join(HERE, "fonts")
INSTALL = os.path.expanduser("~/.local/share/fonts")

# More like Agave (owner asked, 11 Dec 2026, after trying thick and round:
# Regular 580 / 500 and CRSV 1 were "a little too thick", then "make the
# font more agave"): a lighter line, Agave's plain upright letters (two-storey
# a, straight f; CRSV 0) and letters NARROW times as wide, as Agave's are.
# Italics keep their cursive letters.
STYLES = [  # name, weight, slant, cursive
    ("Regular", 420, 0, 0),
    ("Bold", 700, 0, 0),
    ("Italic", 420, -15, 1),
    ("Bold Italic", 700, -15, 1),
]
NARROW = 0.88  # Recursive's cell is 600 wide; this makes it 528 (Agave: 0.5 em)
BAKE = ["ss10"]  # dotted zero


def bake(font, tags):
    """Make the single substitutions of these features the default letters."""
    gsub = font["GSUB"].table
    lookups = set()
    for fr in gsub.FeatureList.FeatureRecord:
        if fr.FeatureTag in tags:
            lookups.update(fr.Feature.LookupListIndex)
    swap = {}
    for i in sorted(lookups):
        lk = gsub.LookupList.Lookup[i]
        for st in lk.SubTable:
            if lk.LookupType == 7:
                st = st.ExtSubTable
            if hasattr(st, "mapping"):
                swap.update(st.mapping)
    for t in font["cmap"].tables:
        for cp, g in list(t.cmap.items()):
            if g in swap:
                t.cmap[cp] = swap[g]
    return len(swap)


def walk_x(obj, k, seen):
    """Scale every sideways distance in GPOS (anchors, placements) by k."""
    if id(obj) in seen or obj is None or isinstance(obj, (int, float, str, bytes)):
        return
    seen.add(id(obj))
    if isinstance(obj, (list, tuple)):
        for o in obj:
            walk_x(o, k, seen)
        return
    if isinstance(obj, dict):
        for o in obj.values():
            walk_x(o, k, seen)
        return
    if not hasattr(obj, "__dict__"):
        return
    for a in ("XCoordinate", "XPlacement", "XAdvance"):
        if isinstance(getattr(obj, a, None), int):
            setattr(obj, a, round(getattr(obj, a) * k))
    for o in vars(obj).values():
        walk_x(o, k, seen)


def narrow(font, k):
    """Make every letter k times as wide (and its cell with it)."""
    glyf, hmtx = font["glyf"], font["hmtx"]
    order = font.getGlyphOrder()
    for g in order:
        gl = glyf[g]
        if gl.isComposite():
            for c in gl.components:
                c.x = round(c.x * k)
        elif gl.numberOfContours > 0:
            gl.coordinates.scale((k, 1))
            gl.coordinates.toInt()
    for g in order:
        glyf[g].recalcBounds(glyf)
        w = hmtx[g][0]
        hmtx[g] = (round(w * k), getattr(glyf[g], "xMin", 0))
    if "GPOS" in font:
        walk_x(font["GPOS"].table, k, set())
    font["OS/2"].xAvgCharWidth = hmtx["zero"][0]


def one_cell(font):
    """Drop what is wider than one cell (the code ligatures, ffi): a terminal
    font must be monospaced, or kitty will not take it."""
    cell = font["hmtx"]["zero"][0]
    wide = {g for g, (w, _) in font["hmtx"].metrics.items() if w not in (0, cell)}
    keep = [cp for cp, g in font.getBestCmap().items() if g not in wide]
    feats = sorted({fr.FeatureTag for fr in font["GSUB"].table.FeatureList.FeatureRecord} - {"dlig"})
    opts = subset.Options()
    opts.layout_features, opts.name_IDs, opts.name_languages = feats, ["*"], ["*"]
    opts.notdef_outline, opts.glyph_names, opts.hinting = True, True, True
    opts.drop_tables = []
    sub = subset.Subsetter(opts)
    sub.populate(unicodes=keep)
    sub.subset(font)
    # what is left (rare double letters like ǆ in italic, f_f_i) is squeezed into one cell
    glyf, gs = font["glyf"], font.getGlyphSet()
    left = [g for g, (w, _) in font["hmtx"].metrics.items() if w not in (0, cell)]
    for g in left:
        w = font["hmtx"][g][0]
        rec = DecomposingRecordingPen(gs)
        gs[g].draw(rec)
        pen = TTGlyphPen(None)
        rec.replay(TransformPen(pen, (cell / w, 0, 0, 1, 0, 0)))
        new = pen.glyph()
        new.recalcBounds(glyf)
        glyf[g] = new
        font["hmtx"][g] = (cell, getattr(new, "xMin", 0))
    left = [g for g, (w, _) in font["hmtx"].metrics.items() if w not in (0, cell)]
    return len(wide), left


# Unicode's small capitals (kitty's tab bar writes ᴄᴀᴘs, ɴᴜᴍ, sᴄʀᴏʟʟ in them); Recursive has none
SMALL_CAPS = {0x1D00: "A", 0x0299: "B", 0x1D04: "C", 0x1D05: "D", 0x1D07: "E", 0xA730: "F", 0x0262: "G",
              0x029C: "H", 0x026A: "I", 0x1D0A: "J", 0x1D0B: "K", 0x029F: "L", 0x1D0D: "M", 0x0274: "N",
              0x1D0F: "O", 0x1D18: "P", 0x0280: "R", 0xA731: "S", 0x1D1B: "T", 0x1D1C: "U", 0x1D20: "V",
              0x1D21: "W", 0x028F: "Y", 0x1D22: "Z"}


def add_small_caps(font, heavy):
    """Small capitals: the capitals of a heavier cut, shrunk to lowercase height,
    so their strokes come out as thick as the lowercase letters'."""
    have = font.getBestCmap()
    hcmap, hgs = heavy.getBestCmap(), heavy.getGlyphSet()
    os2 = font["OS/2"]
    k = os2.sxHeight / os2.sCapHeight
    cell = font["hmtx"]["zero"][0]
    glyf = font["glyf"]
    added = {}
    for cp, cap in SMALL_CAPS.items():
        if cp in have:
            continue
        rec = DecomposingRecordingPen(hgs)
        hgs[hcmap[ord(cap)]].draw(rec)
        pen = TTGlyphPen(None)
        rec.replay(TransformPen(pen, (k, 0, 0, k, cell * (1 - k) / 2, 0)))
        g = pen.glyph()
        name = "smcp." + cap
        glyf[name] = g
        g.recalcBounds(glyf)
        font["hmtx"][name] = (cell, getattr(g, "xMin", 0))
        added[cp] = name
    font.setGlyphOrder(glyf.glyphOrder)
    for t in font["cmap"].tables:
        if t.platformID == 3:
            t.cmap.update(added)
    font["maxp"].numGlyphs = len(glyf.glyphOrder)
    return len(added)


def add_icons(font):
    """Copy in every Nerd Font icon the font lacks, scaled into one cell."""
    src = TTFont(ICONS)
    gs = src.getGlyphSet()
    scmap = src.getBestCmap()
    have = font.getBestCmap()
    cell_w = font["hmtx"]["zero"][0]
    asc, desc = font["hhea"].ascent, font["hhea"].descent  # desc < 0
    s_w, s_asc, s_desc = 2048, src["hhea"].ascent, src["hhea"].descent
    scale = min(cell_w / s_w, (asc - desc) / (s_asc - s_desc))
    dx = (cell_w - s_w * scale) / 2
    dy = (asc + desc) / 2 - (s_asc + s_desc) / 2 * scale  # same middle
    glyf, hmtx = font["glyf"], font["hmtx"]
    made = {}  # icon font glyph -> ours (several code points can share one)
    added = {}
    for cp, name in sorted(scmap.items()):
        if cp in have or cp < 0xE000:
            continue
        if name in made:
            added[cp] = made[name]
            continue
        new = "nf" + name if ("nf" + name) not in glyf else "nf%X" % cp
        rec = DecomposingRecordingPen(gs)
        gs[name].draw(rec)
        pen = TTGlyphPen(None)
        rec.replay(TransformPen(pen, (scale, 0, 0, scale, dx, dy)))
        g = pen.glyph()
        glyf[new] = g  # adds it to the glyph order too
        g.recalcBounds(glyf)
        hmtx[new] = (cell_w, getattr(g, "xMin", 0))
        made[name] = added[cp] = new
    order = glyf.glyphOrder
    font.setGlyphOrder(order)
    font["post"].formatType = 3.0  # no glyph names kept: smaller, and nothing needs them
    for t in font["cmap"].tables:
        if t.platformID == 3 and t.platEncID == 1:
            t.cmap.update({cp: g for cp, g in added.items() if cp <= 0xFFFF})
    full = [t for t in font["cmap"].tables if t.platformID == 3 and t.platEncID == 10]
    if not full:
        t = cmap_format_12(12)
        t.platformID, t.platEncID, t.format, t.reserved, t.length, t.language = 3, 10, 12, 0, 0, 0
        t.cmap = dict(font.getBestCmap())
        font["cmap"].tables.append(t)
        full = [t]
    for t in full:
        t.cmap.update(added)
    font["maxp"].numGlyphs = len(order)
    return len(added)


def name(font, style, weight, italic):
    ps = FAMILY.replace(" ", "") + "-" + style.replace(" ", "")
    full = FAMILY + ("" if style == "Regular" else " " + style)
    nt = font["name"]
    keep = {0, 13, 14}  # copyright, licence, licence URL
    nt.names = [r for r in nt.names if r.nameID in keep]
    for nid, val in {
        1: FAMILY, 2: style, 3: ps + ";1.0", 4: full, 5: "Version 1.000; from Recursive 1.085",
        6: ps, 10: "Symbolizer Mono: sy's font, made from Recursive (OFL 1.1) and Nerd Font icons (MIT).",
    }.items():
        nt.setName(val, nid, 3, 1, 0x409)
    os2 = font["OS/2"]
    os2.usWeightClass = weight
    os2.fsType = 0
    sel = os2.fsSelection & ~0b1100001  # italic, bold, regular
    sel |= (1 if italic else 0) | (0b100000 if weight >= 700 else 0)
    if not italic and weight < 700:
        sel |= 0b1000000
    os2.fsSelection = sel
    os2.panose.bProportion = 9  # monospaced
    font["head"].macStyle = (1 if weight >= 700 else 0) | (2 if italic else 0)
    font["post"].isFixedPitch = 1
    font["post"].italicAngle = -15 if italic else 0
    return ps


def main():
    os.makedirs(OUT, exist_ok=True)
    made = []
    for style, weight, slant, crsv in STYLES:
        vf = TTFont(SOURCE)
        f = instancer.instantiateVariableFont(vf, {"MONO": 1, "CASL": 1, "wght": weight, "slnt": slant, "CRSV": crsv})
        for t in ("STAT", "fvar", "avar", "gvar", "HVAR", "MVAR", "cvar"):
            if t in f:
                del f[t]
        swapped = bake(f, BAKE)
        narrow(f, NARROW)
        dropped, left = one_cell(f)
        if left:
            raise SystemExit(f"{style}: still wider than one cell: {left[:10]}")
        heavy = instancer.instantiateVariableFont(TTFont(SOURCE), {"MONO": 1, "CASL": 1, "wght": min(1000, weight + 300), "slnt": slant, "CRSV": crsv})
        smcp = add_small_caps(f, heavy)
        icons = add_icons(f)
        # fontconfig and kitty should still see plain Regular (400) and Bold (700)
        ps = name(f, style, 700 if style.startswith("Bold") else 400, slant != 0)
        path = os.path.join(OUT, ps + ".ttf")
        f.save(path)
        made.append(path)
        print(f"{path}: {swapped} letters swapped, {dropped} wide shapes dropped, {smcp} small capitals, {icons} icons")
    os.makedirs(INSTALL, exist_ok=True)
    for p in made:
        shutil.copy(p, INSTALL)
    subprocess.run(["fc-cache", "-f", INSTALL], check=False)


if __name__ == "__main__":
    main()
