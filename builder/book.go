package main

// brick's book (brickbook.txt, through `serve`): every brick the builder can add, what it needs, and
// how to say it ("write {what to write}[ in {colour}]"). The universe's map (the check answer: which
// line made each thing) decides which bricks fit before a line.

import (
	"regexp"
	"sort"
	"strings"
)

type BookBrick struct {
	Name, Say string
	Needs     []string
	Holds     bool
}

type Book struct {
	Bricks   []BookBrick
	Families map[string]string
}

func readBook(d map[string]any) *Book {
	b := &Book{Families: map[string]string{}}
	for _, e := range list(d, "bricks") {
		o := obj(e)
		var needs []string
		for _, n := range list(o, "needs") {
			s, _ := n.(string)
			needs = append(needs, s)
		}
		b.Bricks = append(b.Bricks, BookBrick{Name: str(o, "name"), Say: str(o, "say"), Needs: needs, Holds: yes(o, "holds")})
	}
	for k, v := range obj(d["families"]) {
		s, _ := v.(string)
		b.Families[k] = s
	}
	return b
}

func (b *Book) isA(kind, wanted string) bool {
	for n := 0; kind != "" && n < 20; n++ {
		if kind == wanted {
			return true
		}
		kind = b.Families[kind]
	}
	return false
}

// Groups for the palette, by what a brick is for.
var groupOf = map[string]string{
	"write": "Console", "blank": "Console", "beep": "Console", "clear": "Console", "ask": "Console", "wait": "Console",
	"press": "Console", "colour": "Console", "bold": "Console", "plain": "Console", "move": "Console", "name": "Console",
	"count": "Console", "stop": "Console",
	"set": "Values", "make": "Values", "add": "Values", "take": "Values", "increase": "Values", "remove": "Values",
	"start": "Values", "save": "Files & brain", "load": "Files & brain", "delete": "Files & brain", "link": "Files & brain",
	"learn": "Files & brain",
	"repeat": "Flow", "forever": "Flow", "repeat while": "Flow", "repeat until": "Flow", "for each": "Flow", "if": "Flow",
	"leave": "Flow",
	"game": "Game", "sprite": "Game", "sprites": "Game", "controls": "Game", "mover": "Game", "every frame": "Game",
	"touches": "Game", "when pressed": "Game", "show": "Game", "kind": "Game", "spawn": "Game", "remove one": "Game",
}

var groupOrder = []string{"Yours", "Window", "Game", "Flow", "Console", "Values", "Files & brain"}

func brickGroup(name string) string {
	if g, ok := groupOf[name]; ok {
		return g
	}
	if strings.HasPrefix(name, "window") || strings.HasPrefix(name, "when ") || name == "every" {
		return "Window"
	}
	if name == "your word" {
		return "Yours"
	}
	return "Console"
}

// Thing: something on the universe's map (the check answer).
type Thing struct {
	Kind, Name, Called string
	Line               int
}

func readThings(d map[string]any) []Thing {
	var out []Thing
	for _, t := range list(d, "things") {
		o := obj(t)
		out = append(out, Thing{Kind: str(o, "kind"), Name: str(o, "name"), Called: str(o, "called"), Line: int(num(o, "line"))})
	}
	return out
}

// Item: one entry of the palette: a brick, maybe with a hole already filled ("when start is clicked:").
type Item struct {
	Label, Say, Brick, Group string
	Preset                   map[string]string
	Holds                    bool
}

// namedHoles: holes the palette fills itself, one entry for each thing of that kind on the map.
var namedHoles = map[string]string{"kind": "pool", "button": "button", "canvas": "canvas", "input box": "input box",
	"menu": "menu", "element": "gui element", "sprite": "sprite"}

var holeRE = regexp.MustCompile(`\{([^}]*)\}`)
var optRE = regexp.MustCompile(`\[([^\]]*)\]`)

// fits: the palette for a new line before row (1-based lines on the map: a thing made on line L is there
// for rows from L on).
func (b *Book) fits(row int, things []Thing, yours []string) []Item {
	have := func(need string) bool {
		if need == "window" || need == "console" {
			return true
		}
		for _, t := range things {
			if (t.Line == 0 || t.Line <= row) && b.isA(t.Kind, need) {
				return true
			}
		}
		return false
	}
	called := func(kind string) []string {
		var out []string
		for _, t := range things {
			if t.Line <= row && t.Called != "" && b.isA(t.Kind, kind) && !strings.HasPrefix(t.Called, "zz") {
				out = append(out, t.Called)
			}
		}
		return out
	}
	var out []Item
	for _, y := range yours {
		out = append(out, Item{Label: plainSay(y), Say: y, Brick: "your word", Group: "Yours"})
	}
	for _, br := range b.Bricks {
		ok := true
		for _, n := range br.Needs {
			ok = ok && have(n)
		}
		if !ok || br.Say == "" {
			continue
		}
		expanded := false
		for hole, kind := range namedHoles {
			if !strings.Contains(br.Say, "{"+hole+"}") {
				continue
			}
			for _, c := range called(kind) {
				preset := map[string]string{hole: c}
				out = append(out, Item{Label: labelOf(presetSay(br.Say, preset)), Say: br.Say, Brick: br.Name,
					Group: brickGroup(br.Name), Preset: preset, Holds: br.Holds})
			}
			expanded = true
			break
		}
		if !expanded {
			out = append(out, Item{Label: labelOf(br.Say), Say: br.Say, Brick: br.Name, Group: brickGroup(br.Name), Holds: br.Holds})
		}
	}
	rank := map[string]int{}
	for i, g := range groupOrder {
		rank[g] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Group] < rank[out[j].Group] })
	return out
}

func presetSay(say string, preset map[string]string) string {
	for h, v := range preset {
		say = strings.ReplaceAll(say, "{"+h+"}", v)
	}
	return anRE.ReplaceAllString(say, "${1}an $2") // "make a enemy" -> "make an enemy"
}

var anRE = regexp.MustCompile(`(^|\s)a ([aeiouAEIOU])`)

// labelOf: "make a {element kind, like button} called {name}" -> "make a button… called …"
func labelOf(say string) string {
	say = optRE.ReplaceAllString(say, "")
	say = holeRE.ReplaceAllStringFunc(say, func(h string) string {
		if i := strings.Index(h, ", like "); i > 0 {
			return strings.TrimSuffix(h[i+len(", like "):], "}") + "…"
		}
		return "…"
	})
	return anRE.ReplaceAllString(strings.Join(strings.Fields(say), " "), "${1}an $2")
}

// plainSay: "greet {someone}" -> "greet someone"
func plainSay(say string) string {
	say = optRE.ReplaceAllString(say, "")
	say = holeRE.ReplaceAllStringFunc(say, func(h string) string {
		h = strings.Trim(h, "{}")
		if i := strings.Index(h, ","); i > 0 {
			h = h[:i]
		}
		return h
	})
	return strings.Join(strings.Fields(say), " ")
}

// holesOf: the holes a brick's words ask for, in order (preset ones left out).
func holesOf(say string, preset map[string]string) []string {
	var out []string
	for _, h := range holeRE.FindAllStringSubmatch(say, -1) {
		if _, ok := preset[h[1]]; !ok {
			out = append(out, h[1])
		}
	}
	return out
}

// fillSay writes the line: each hole with its value, a [part] only when its holes are filled.
// Returns the line and the first hole left empty that must be filled ("" when none).
func fillSay(say string, values map[string]string) (string, string) {
	missing := ""
	say = optRE.ReplaceAllStringFunc(say, func(part string) string {
		inner := strings.Trim(part, "[]")
		for _, h := range holeRE.FindAllStringSubmatch(inner, -1) {
			if strings.TrimSpace(values[h[1]]) == "" {
				return ""
			}
		}
		return inner
	})
	say = holeRE.ReplaceAllStringFunc(say, func(h string) string {
		v := strings.TrimSpace(values[strings.Trim(h, "{}")])
		if v == "" && missing == "" {
			missing = strings.Trim(h, "{}")
		}
		return v
	})
	return strings.Join(strings.Fields(say), " "), missing
}

// matchSay reads a line back into a brick's holes: "write hi in red" with "write {what}[ in {colour}]"
// -> {what: hi, colour: red}. nil when the line isn't in that brick's words.
func matchSay(say, line string) map[string]string {
	var names []string
	var pat strings.Builder
	pat.WriteString("(?i)^")
	rest := say
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, "["):
			end := strings.Index(rest, "]")
			if end < 0 {
				return nil
			}
			inner := rest[1:end]
			pat.WriteString("(?:")
			for _, part := range splitHoles(inner) {
				if strings.HasPrefix(part, "{") {
					names = append(names, strings.Trim(part, "{}"))
					pat.WriteString("(.+?)")
				} else {
					pat.WriteString(regexp.QuoteMeta(part))
				}
			}
			pat.WriteString(")?")
			rest = rest[end+1:]
		case strings.HasPrefix(rest, "{"):
			end := strings.Index(rest, "}")
			names = append(names, rest[1:end])
			pat.WriteString("(.+?)")
			rest = rest[end+1:]
		default:
			next := strings.IndexAny(rest, "[{")
			if next < 0 {
				next = len(rest)
			}
			pat.WriteString(regexp.QuoteMeta(rest[:next]))
			rest = rest[next:]
		}
	}
	pat.WriteString("$")
	re, err := regexp.Compile(pat.String())
	if err != nil {
		return nil
	}
	m := re.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return nil
	}
	out := map[string]string{}
	for i, n := range names {
		out[n] = m[i+1]
	}
	return out
}

func splitHoles(s string) []string {
	var out []string
	for s != "" {
		i := strings.Index(s, "{")
		if i < 0 {
			return append(out, s)
		}
		if i > 0 {
			out = append(out, s[:i])
		}
		j := strings.Index(s, "}")
		if j < 0 {
			return append(out, s[i:])
		}
		out = append(out, s[i:j+1])
		s = s[j+1:]
	}
	return out
}
