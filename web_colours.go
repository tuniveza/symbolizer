package main

// ---- colours for Web mode's editor and its CSS panel ---------------------------------------

import (
	"strings"
	"unicode"
)

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' }

// webColours gives every letter of the lines a colour ("" plain), for lang.
func webColours(lines []string, lang string) [][]string {
	p := themes[currentTheme]
	out := make([][]string, len(lines))
	inComment := false // css /* … */ or html <!-- … -->
	inTag := false     // html: inside < … > across lines
	braces := 0        // css: inside { }
	sec := lang
	if lang == "website" {
		sec = ""
	}
	for i, l := range lines {
		rs := []rune(l)
		c := make([]string, len(rs))
		out[i] = c
		if lang == "website" {
			if word, _, ok := siteLine(l); ok {
				for j := range c {
					c[j] = cAccent
				}
				switch word {
				case "style":
					sec, braces = "css", 0
				case "markup":
					sec = "html"
				default:
					sec = ""
				}
				inComment, inTag = false, false
				continue
			}
			if sec == "" {
				for j := range c {
					c[j] = cStatusText
				}
				continue
			}
		}
		switch sec {
		case "css":
			inValue := false
			for j := 0; j < len(rs); j++ {
				if inComment {
					c[j] = p.Comment
					if rs[j] == '/' && j > 0 && rs[j-1] == '*' {
						inComment = false
					}
					continue
				}
				if rs[j] == '/' && j+1 < len(rs) && rs[j+1] == '*' {
					inComment = true
					c[j] = p.Comment
					continue
				}
				switch r := rs[j]; {
				case r == '{':
					braces++
					inValue = false
					c[j] = p.Operator
				case r == '}':
					braces = max(0, braces-1)
					inValue = false
					c[j] = p.Operator
				case r == ':' && braces > 0 && !inValue:
					inValue = true
					c[j] = p.Operator
				case r == ';':
					inValue = false
					c[j] = p.Operator
				case r == '"' || r == '\'':
					c[j] = p.String
					for j+1 < len(rs) {
						j++
						c[j] = p.String
						if rs[j] == r {
							break
						}
					}
				case braces == 0:
					if r == '@' || j > 0 && c[j-1] == p.Keyword && wordRune(r) {
						c[j] = p.Keyword
					} else {
						c[j] = p.Function
					}
				case inValue:
					if unicode.IsDigit(r) || r == '#' || r == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1]) {
						c[j] = p.Number
					} else if j > 0 && c[j-1] == p.Number && (unicode.IsLetter(r) || r == '%' || unicode.IsDigit(r)) {
						c[j] = p.Number
					} else {
						c[j] = p.String
					}
				default:
					c[j] = p.Variable
				}
			}
		default: // html
			inAttr := false
			for j := 0; j < len(rs); j++ {
				if inComment {
					c[j] = p.Comment
					if rs[j] == '>' && j >= 2 && rs[j-1] == '-' && rs[j-2] == '-' {
						inComment = false
					}
					continue
				}
				if !inTag {
					if rs[j] == '<' {
						if strings.HasPrefix(string(rs[j:]), "<!--") {
							inComment = true
							c[j] = p.Comment
							continue
						}
						inTag, inAttr = true, false
						c[j] = p.Operator
						for j+1 < len(rs) && (rs[j+1] == '/' || wordRune(rs[j+1]) || rs[j+1] == '!') {
							j++
							c[j] = p.Keyword
						}
						continue
					}
					if rs[j] == '&' {
						c[j] = p.Escape
						for j+1 < len(rs) && rs[j] != ';' && rs[j+1] != ' ' {
							j++
							c[j] = p.Escape
						}
						continue
					}
					c[j] = cStatusText
					continue
				}
				switch r := rs[j]; {
				case r == '>':
					inTag = false
					c[j] = p.Operator
				case r == '/':
					c[j] = p.Operator
				case r == '=':
					inAttr = true
					c[j] = p.Operator
				case r == '"' || r == '\'':
					c[j] = p.String
					for j+1 < len(rs) {
						j++
						c[j] = p.String
						if rs[j] == r {
							break
						}
					}
					inAttr = false
				case inAttr && r != ' ':
					c[j] = p.String
				default:
					inAttr = false
					c[j] = p.Function
				}
			}
		}
	}
	return out
}
