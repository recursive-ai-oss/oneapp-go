package highlight

import "strings"

var bashWords = words("case do done elif else esac fi for function if in select then time until while export local return set unset readonly source")

const (
	inDouble     State = iota + 16 // a shell "" string
	inApostrophe                   // a shell '' string
)

func (s *scanner) bash(state State) State {
	line := s.line
	command := true
	i := 0
	if state == inDouble || state == inApostrophe {
		end := `"`
		if state == inApostrophe {
			end = "'"
		}
		to, closed := quoted(line, 0, end, state == inDouble)
		s.emit(to, StringLiteral)
		if !closed {
			return state
		}
		i, command = to, false
	} else if strings.HasPrefix(line, "$ ") {
		s.emit(1, Meta)
		i = 2
	}
	for i < len(line) {
		c := line[i]
		switch {
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			s.run(i, len(line), Comment)
			return 0
		case c == '"' || c == '\'':
			to, closed := quoted(line, i+1, string(c), c == '"')
			s.run(i, to, StringLiteral)
			if !closed {
				if c == '"' {
					return inDouble
				}
				return inApostrophe
			}
			i, command = to, false
		case c == '$':
			to := i + 1
			if to < len(line) && line[to] == '{' {
				to, _ = quoted(line, to, "}", false)
			} else if to = ident(line, i+1); to == i+1 && to < len(line) && line[to] != '(' {
				to++
			}
			s.run(i, to, Variable)
			i, command = to, false
		case c == '|' || c == ';' || c == '&' || c == '(':
			i, command = i+1, true
		case c == ' ' || c == '\t':
			i++
		default:
			to := i + 1
			for to < len(line) && !strings.ContainsRune(" \t|;&()<>\"'$=", rune(line[to])) {
				to++
			}
			word := line[i:to]
			switch {
			case command && to < len(line) && line[to] == '=':
				s.run(i, to, Variable)
				to++
			case bashWords[word]:
				s.run(i, to, Keyword)
			case strings.HasPrefix(word, "-"):
				s.run(i, to, Attribute)
				command = false
			case command:
				s.run(i, to, Function)
				command = false
			case digit(word[0]):
				s.run(i, to, Number)
			}
			i = to
		}
	}
	return 0
}

func (s *scanner) yaml() {
	line := s.line
	trim := strings.TrimSpace(line)
	if trim == "---" || trim == "..." {
		s.emit(len(line), Meta)
		return
	}
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '-' && i+1 < len(line) && line[i+1] == ' ') {
		i++
	}
	if colon := strings.IndexByte(line[i:], ':'); colon > 0 && line[i] != '#' && line[i] != '"' && line[i] != '\'' {
		if end := i + colon; end+1 == len(line) || line[end+1] == ' ' {
			s.run(i, end, Property)
			i = end + 1
		}
	}
	for i < len(line) {
		c := line[i]
		switch {
		case c == '#' && (i == 0 || line[i-1] == ' '):
			s.run(i, len(line), Comment)
			return
		case c == '"' || c == '\'':
			to, _ := quoted(line, i+1, string(c), c == '"')
			k := StringLiteral
			if next(line, to) == ':' {
				k = Property
			}
			s.run(i, to, k)
			i = to
		case c == ' ' || c == ',' || c == '[' || c == ']' || c == '{' || c == '}' || c == ':':
			i++
		default:
			to := i + 1
			for to < len(line) && !strings.ContainsRune(" ,[]{}", rune(line[to])) {
				to++
			}
			word := line[i:to]
			switch {
			case c == '&' || c == '*' || c == '!' || c == '|' || c == '>':
				s.run(i, to, Meta)
			case word == "true" || word == "false" || word == "null" || word == "~":
				s.run(i, to, Constant)
			case digit(c) || c == '-' && len(word) > 1 && digit(word[1]):
				s.run(i, to, Number)
			default:
				s.run(i, to, StringLiteral)
			}
			i = to
		}
	}
}

const (
	inTag State = iota + 32
	inMarkupComment
	inValueDouble
	inValueSingle
)

func (s *scanner) markup(state State) State {
	line := s.line
	i := 0
	for i <= len(line) {
		switch state {
		case inMarkupComment:
			to, closed := quoted(line, i, "-->", false)
			s.emit(to, Comment)
			if !closed {
				return state
			}
			i, state = to, 0
		case inValueDouble, inValueSingle:
			end := `"`
			if state == inValueSingle {
				end = "'"
			}
			to, closed := quoted(line, i, end, false)
			s.emit(to, StringLiteral)
			if !closed {
				return state
			}
			i, state = to, inTag
		case inTag:
			if i >= len(line) {
				return state
			}
			c := line[i]
			switch {
			case c == '>':
				i, state = i+1, 0
			case c == '"' || c == '\'':
				s.emit(i, Plain)
				state = inValueDouble
				if c == '\'' {
					state = inValueSingle
				}
				s.emit(i+1, StringLiteral)
				i++
			case c == ' ' || c == '=' || c == '/' || c == '\t':
				i++
			default:
				to := i + 1
				for to < len(line) && !strings.ContainsRune(" =/>\"'\t", rune(line[to])) {
					to++
				}
				s.run(i, to, Attribute)
				i = to
			}
		default:
			if i >= len(line) {
				return 0
			}
			switch {
			case strings.HasPrefix(line[i:], "<!--"):
				s.emit(i, Plain)
				state = inMarkupComment
				s.emit(i+4, Comment)
				i += 4
			case strings.HasPrefix(line[i:], "<!") || strings.HasPrefix(line[i:], "<?"):
				to, _ := quoted(line, i+2, ">", false)
				s.run(i, to, Meta)
				i = to
			case line[i] == '<':
				from := i + 1
				if from < len(line) && line[from] == '/' {
					from++
				}
				to := from
				for to < len(line) && !strings.ContainsRune(" />\t<", rune(line[to])) {
					to++
				}
				if to > from {
					s.run(from, to, Tag)
					state = inTag
				}
				i = max(to, i+1)
			case line[i] == '&':
				to := i + 1
				for to < len(line) && to-i < 12 && line[to] != ';' && line[to] != ' ' {
					to++
				}
				if to < len(line) && line[to] == ';' {
					s.run(i, to+1, Constant)
				}
				i = to
			default:
				i++
			}
		}
	}
	return state
}

// cssComment marks an open comment; the bits under it count open braces.
const cssComment State = 128

func (s *scanner) css(state State) State {
	line := s.line
	i := 0
	if state&cssComment != 0 {
		to, closed := quoted(line, 0, "*/", false)
		s.emit(to, Comment)
		if !closed {
			return state
		}
		i, state = to, state&^cssComment
	}
	depth := state & 63
	value := false
	for i < len(line) {
		c := line[i]
		switch {
		case strings.HasPrefix(line[i:], "/*"):
			to, closed := quoted(line, i+2, "*/", false)
			s.run(i, to, Comment)
			if !closed {
				return depth | cssComment
			}
			i = to
		case c == '"' || c == '\'':
			to, _ := quoted(line, i+1, string(c), true)
			s.run(i, to, StringLiteral)
			i = to
		case c == '{':
			depth, value, i = min(depth+1, 62), false, i+1
		case c == '}':
			if depth > 0 {
				depth--
			}
			value, i = false, i+1
		case c == ';':
			value, i = false, i+1
		case c == ':' && depth > 0:
			value, i = true, i+1
		case c == ' ' || c == '\t' || c == '(' || c == ')' || c == ',' || c == ':' || c == '>':
			i++
		default:
			to := i + 1
			for to < len(line) && !strings.ContainsRune(" \t{};:(),>\"'", rune(line[to])) {
				to++
			}
			switch {
			case c == '@':
				s.run(i, to, Keyword)
			case c == '!':
				s.run(i, to, Keyword)
			case value && (digit(c) || c == '#' || c == '.' || c == '-' && to-i > 1 && digit(line[i+1])):
				s.run(i, to, Number)
			case to < len(line) && line[to] == '(':
				s.run(i, to, Function)
			case depth > 0 && !value && strings.HasPrefix(line[i:], "--"):
				s.run(i, to, Variable)
			case depth > 0 && !value && next(line, to) == ':':
				s.run(i, to, Property)
			case value:
				if strings.HasPrefix(line[i:], "--") {
					s.run(i, to, Variable)
				}
			default:
				s.run(i, to, Tag)
			}
			i = to
		}
	}
	return depth
}

const inFence State = 200

func (s *scanner) markdown(state State) State {
	line := s.line
	trim := strings.TrimLeft(line, " ")
	if strings.HasPrefix(trim, "```") {
		s.emit(len(line), Meta)
		if state == inFence {
			return 0
		}
		return inFence
	}
	if state == inFence {
		return inFence
	}
	indent := len(line) - len(trim)
	switch {
	case strings.HasPrefix(trim, "#"):
		s.emit(len(line), Heading)
		return 0
	case strings.HasPrefix(trim, ">"):
		s.run(indent, indent+1, Meta)
	case strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ") || strings.HasPrefix(trim, "+ "):
		s.run(indent, indent+1, Meta)
	}
	for i := s.at; i < len(line); i++ {
		switch line[i] {
		case '`':
			if end := strings.IndexByte(line[i+1:], '`'); end >= 0 {
				s.run(i, i+end+2, StringLiteral)
				i += end + 1
			} else {
				return 0
			}
		case ']':
			if i+1 < len(line) && line[i+1] == '(' {
				to, _ := quoted(line, i+2, ")", false)
				s.run(i+1, to, Function)
				i = to - 1
			}
		}
	}
	return 0
}

func (s *scanner) diff() {
	line := s.line
	k := Plain
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "diff ") || strings.HasPrefix(line, "index ") || strings.HasPrefix(line, `\ `):
		k = Meta
	case strings.HasPrefix(line, "@@"):
		k = Function
	case strings.HasPrefix(line, "+"):
		k = Added
	case strings.HasPrefix(line, "-"):
		k = Removed
	}
	s.emit(len(line), k)
}
