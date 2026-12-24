package highlight

import "strings"

// The states a line may leave open.
const (
	inComment  State = iota + 1
	inTemplate       // a JavaScript template literal
	inRaw            // a Go raw string
	inTriple         // a Python """ string
	inSingle         // a Python ''' string
	inVerbatim       // a C# @" string
	inRawCS          // a C# """ string
	inQuote          // a SQL ' string
)

type grammar struct {
	keywords, constants, types map[string]bool
	line, open, close          string
	foldCase                   bool
}

var common = "true false null"

var grammars = map[Language]*grammar{
	CSharp: {
		keywords:  words("abstract as async await base break case catch checked class const continue default delegate do else enum event explicit extern finally fixed for foreach get goto if implicit in init interface internal is lock namespace new operator out override params private protected public readonly record ref required return sealed set sizeof stackalloc static struct switch this throw try typeof unchecked unsafe using var virtual void volatile when where while with yield"),
		constants: words(common),
		types:     words("bool byte sbyte char decimal double float int uint nint long ulong object short ushort string dynamic"),
		line:      "//", open: "/*", close: "*/",
	},
	JavaScript: {
		keywords:  words("async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield"),
		constants: words(common + " undefined NaN Infinity"),
		line:      "//", open: "/*", close: "*/",
	},
	TypeScript: {
		keywords:  words("abstract any as asserts async await break case catch class const continue debugger declare default delete do else enum export extends finally for from function get if implements import in infer instanceof interface is keyof let namespace new of private protected public readonly return satisfies set static super switch this throw try type typeof var void while with yield"),
		constants: words(common + " undefined NaN Infinity"),
		types:     words("string number boolean unknown never object symbol bigint"),
		line:      "//", open: "/*", close: "*/",
	},
	Go: {
		keywords:  words("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var"),
		constants: words("true false nil iota"),
		types:     words("any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr"),
		line:      "//", open: "/*", close: "*/",
	},
	SQL: {
		keywords:  words("add all alter and as asc begin between by case check column commit constraint create cross database default delete desc distinct drop else end exists foreign from full group having in index inner insert into is join key left like limit not offset on or order outer primary references returning right rollback select set table then transaction union unique update using values view when where with"),
		constants: words(common),
		types:     words("bigint binary bit blob boolean char date datetime decimal double float int integer numeric real smallint text time timestamp uuid varchar"),
		line:      "--", open: "/*", close: "*/", foldCase: true,
	},
	Python: {
		keywords:  words("and as assert async await break case class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield"),
		constants: words("True False None"),
		types:     words("bool bytes dict float frozenset int list object set str tuple"),
		line:      "#",
	},
}

// open reports the delimiter of the string a state is inside.
func closing(state State) (end string, escapes bool) {
	switch state {
	case inTemplate:
		return "`", true
	case inRaw:
		return "`", false
	case inTriple, inRawCS:
		return `"""`, state == inTriple
	case inSingle:
		return "'''", true
	case inVerbatim:
		return `"`, false
	case inQuote:
		return "'", false
	}
	return "", false
}

// long scans a construct that may run over lines, from i, and returns the state
// it leaves.
func (s *scanner) long(i int, state State, g *grammar) State {
	end, escapes, kind := g.close, false, Comment
	if state != inComment {
		end, escapes = closing(state)
		kind = StringLiteral
	}
	to, closed := quoted(s.line, i, end, escapes)
	s.emit(to, kind)
	if closed {
		return 0
	}
	return state
}

func (s *scanner) code(lang Language, state State) State {
	g := grammars[lang]
	line := s.line
	if state != 0 {
		if state = s.long(0, state, g); state != 0 {
			return state
		}
	}
	js := lang == JavaScript || lang == TypeScript
	last := byte(0) // the last significant byte, to tell / from a regular expression
	name := ""      // the word before, for def and class
	if lang == CSharp && strings.HasPrefix(strings.TrimSpace(line), "#") {
		s.run(strings.IndexByte(line, '#'), len(line), Meta)
		return 0
	}
	for i := s.at; i < len(line); {
		if i < s.at {
			i = s.at
			continue
		}
		c, rest := line[i], line[i:]
		var open State
		skip := 0
		switch {
		case strings.HasPrefix(rest, g.line):
			s.run(i, len(line), Comment)
			return 0
		case g.open != "" && strings.HasPrefix(rest, g.open):
			open, skip = inComment, len(g.open)
		case js && c == '`':
			open, skip = inTemplate, 1
		case lang == Go && c == '`':
			open, skip = inRaw, 1
		case lang == Python && strings.HasPrefix(rest, `"""`):
			open, skip = inTriple, 3
		case lang == Python && strings.HasPrefix(rest, "'''"):
			open, skip = inSingle, 3
		case lang == CSharp && strings.HasPrefix(rest, `"""`):
			open, skip = inRawCS, 3
		case lang == CSharp && (strings.HasPrefix(rest, `@"`) || strings.HasPrefix(rest, `$@"`)):
			open, skip = inVerbatim, strings.IndexByte(rest, '"')+1
		case lang == SQL && c == '\'':
			open, skip = inQuote, 1
		}
		if open != 0 {
			s.emit(i, Plain)
			to := i + skip
			end, escapes, kind := g.close, false, Comment
			if open != inComment {
				end, escapes = closing(open)
				kind = StringLiteral
			}
			to, closed := quoted(line, to, end, escapes)
			s.emit(to, kind)
			if !closed {
				return open
			}
			i, last = to, 'a'
			continue
		}
		switch {
		case c == '"' || c == '\'':
			to, _ := quoted(line, i+1, string(c), true)
			s.run(i, to, StringLiteral)
			i, last = to, 'a'
		case digit(c):
			to := number(line, i)
			s.run(i, to, Number)
			i, last = to, 'a'
		case js && c == '/' && !(last == 'a' || last == ')' || last == ']'):
			to, closed := quoted(line, i+1, "/", true)
			if !closed {
				i, last = i+1, c
				continue
			}
			for to < len(line) && line[to]|0x20 >= 'a' && line[to]|0x20 <= 'z' {
				to++
			}
			s.run(i, to, StringLiteral)
			i, last = to, 'a'
		case lang == Python && c == '@':
			to := ident(line, i+1)
			s.run(i, to, Meta)
			i = max(to, i+1)
		default:
			to := ident(line, i)
			if to == i {
				if c != ' ' && c != '\t' {
					last = c
				}
				i++
				continue
			}
			word := line[i:to]
			if g.foldCase {
				word = strings.ToLower(word)
			}
			switch {
			case g.keywords[word]:
				s.run(i, to, Keyword)
				last = '='
			case g.constants[word]:
				s.run(i, to, Constant)
				last = 'a'
			case g.types[word]:
				s.run(i, to, Type)
				last = 'a'
			case name == "def" || name == "func" || next(line, to) == '(':
				s.run(i, to, Function)
				last = 'a'
			case name == "class" || word[0] >= 'A' && word[0] <= 'Z' && lang != SQL:
				s.run(i, to, Type)
				last = 'a'
			case js && next(line, to) == ':' && (last == '{' || last == ',' || last == 0):
				s.run(i, to, Property)
				last = 'a'
			default:
				last = 'a'
			}
			name, i = word, to
		}
	}
	return 0
}

func (s *scanner) json(state State) State {
	line := s.line
	if state == inComment {
		to, closed := quoted(line, 0, "*/", false)
		s.emit(to, Comment)
		if !closed {
			return inComment
		}
	}
	for i := s.at; i < len(line); {
		c := line[i]
		switch {
		case strings.HasPrefix(line[i:], "//"):
			s.run(i, len(line), Comment)
			return 0
		case strings.HasPrefix(line[i:], "/*"):
			to, closed := quoted(line, i+2, "*/", false)
			s.run(i, to, Comment)
			if !closed {
				return inComment
			}
			i = to
		case c == '"':
			to, _ := quoted(line, i+1, `"`, true)
			k := StringLiteral
			if next(line, to) == ':' {
				k = Property
			}
			s.run(i, to, k)
			i = to
		case digit(c) || c == '-' && i+1 < len(line) && digit(line[i+1]):
			to := number(line, i)
			s.run(i, to, Number)
			i = to
		default:
			to := ident(line, i)
			if w := line[i:to]; w == "true" || w == "false" || w == "null" {
				s.run(i, to, Constant)
			}
			i = max(to, i+1)
		}
	}
	return 0
}
