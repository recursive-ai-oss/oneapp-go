// Package highlight splits source code into coloured runs, one line at a time.
//
// The scanners approximate each language's grammar; they are not parsers. Input
// is never rejected: every character is read a bounded number of times, so
// scanning costs time in proportion to the input's length.
package highlight

import "strings"

// Language is a language the scanners know.
type Language uint8

// The languages. PlainText is not coloured.
const (
	PlainText Language = iota
	CSharp
	JavaScript
	TypeScript
	JSON
	HTML
	CSS
	Bash
	Python
	YAML
	SQL
	Markdown
	Diff
	Go
)

var names = [...]string{"PlainText", "CSharp", "JavaScript", "TypeScript", "Json", "Html", "Css", "Bash", "Python", "Yaml", "Sql", "Markdown", "Diff", "Go"}

// String is the language's name.
func (l Language) String() string {
	if int(l) < len(names) {
		return names[l]
	}
	return names[0]
}

var aliases = map[string]Language{
	"csharp": CSharp, "cs": CSharp, "c#": CSharp,
	"javascript": JavaScript, "js": JavaScript, "mjs": JavaScript, "cjs": JavaScript, "jsx": JavaScript,
	"typescript": TypeScript, "ts": TypeScript, "tsx": TypeScript,
	"json": JSON,
	"html": HTML, "htm": HTML, "xml": HTML, "svg": HTML,
	"css":  CSS,
	"bash": Bash, "sh": Bash, "shell": Bash, "zsh": Bash,
	"python": Python, "py": Python,
	"yaml": YAML, "yml": YAML,
	"sql":      SQL,
	"markdown": Markdown, "md": Markdown,
	"diff": Diff, "patch": Diff,
	"go": Go, "golang": Go,
}

// Parse maps a language name or file extension, in any case and with or without
// a leading dot, to a Language. Anything else is PlainText.
func Parse(name string) Language {
	if len(name) > 32 {
		return PlainText
	}
	return aliases[strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), ".")]
}

// Kind is what a run of characters is.
type Kind uint8

// The kinds of run.
const (
	Plain Kind = iota
	Keyword
	StringLiteral
	Number
	Comment
	Constant
	Type
	Function
	Property
	Tag
	Attribute
	Variable
	Meta
	Heading
	Added
	Removed
)

var kinds = [...]string{"Plain", "Keyword", "StringLiteral", "Number", "Comment", "Constant", "Type", "Function", "Property", "Tag", "Attribute", "Variable", "Meta", "Heading", "Added", "Removed"}

// String is the kind's name.
func (k Kind) String() string {
	if int(k) < len(kinds) {
		return kinds[k]
	}
	return kinds[0]
}

// Token is a run of one kind: Length bytes from Start.
type Token struct {
	// Start is the byte offset of the run and Length its length in bytes.
	Start, Length int
	// Kind is what the run is.
	Kind Kind
}

// State is what a line leaves open for the next: a block comment, a string that
// spans lines, or an element's content. The zero State is the start of a file.
type State uint32

// Tokenize returns the runs of text in order. They cover every byte but the
// line breaks, and no run spans one. Start counts from the start of text.
func Tokenize(text string, lang Language) []Token {
	var out []Token
	var state State
	for at := 0; at <= len(text); {
		end := strings.IndexByte(text[at:], '\n')
		if end < 0 {
			end = len(text) - at
		}
		line := strings.TrimSuffix(text[at:at+end], "\r")
		n := len(out)
		out, state = Line(lang, line, state, out)
		for i := n; i < len(out); i++ {
			out[i].Start += at
		}
		at += end + 1
	}
	return out
}

// Line appends the runs of one line, without its line break, to dst and returns
// them with the state the next line starts in. Start counts from the start of
// the line. A stream that grows rescans only from its first changed line.
func Line(lang Language, line string, state State, dst []Token) ([]Token, State) {
	s := &scanner{line: line, out: dst, base: len(dst)}
	switch lang {
	case CSharp, JavaScript, TypeScript, Go, SQL, Python:
		state = s.code(lang, state)
	case JSON:
		state = s.json(state)
	case Bash:
		state = s.bash(state)
	case YAML:
		s.yaml()
	case HTML:
		state = s.markup(state)
	case CSS:
		state = s.css(state)
	case Markdown:
		state = s.markdown(state)
	case Diff:
		s.diff()
	default:
		s.emit(len(line), Plain)
		state = 0
	}
	s.emit(len(line), Plain)
	return s.out, state
}
