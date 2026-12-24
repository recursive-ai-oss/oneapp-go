package highlight

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type scanner struct {
	line string
	at   int // everything before at has been emitted
	out  []Token
	base int // the line's first token in out
}

// emit gives the bytes from at up to end the kind k, joining it to a run of the
// same kind before it when that is plain.
func (s *scanner) emit(end int, k Kind) {
	end = min(end, len(s.line))
	if end <= s.at {
		return
	}
	if n := len(s.out); k == Plain && n > s.base && s.out[n-1].Kind == Plain {
		s.out[n-1].Length += end - s.at
	} else {
		s.out = append(s.out, Token{Start: s.at, Length: end - s.at, Kind: k})
	}
	s.at = end
}

// run marks line[from:to] as k, leaving what lies before it plain.
func (s *scanner) run(from, to int, k Kind) {
	s.emit(from, Plain)
	s.emit(to, k)
}

func identStart(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) }
func identPart(r rune) bool  { return identStart(r) || unicode.IsDigit(r) }

// ident is the end of the identifier at i, or i when there is none.
func ident(line string, i int) int {
	r, n := utf8.DecodeRuneInString(line[i:])
	if n == 0 || !identStart(r) {
		return i
	}
	for i += n; i < len(line); i += n {
		r, n = utf8.DecodeRuneInString(line[i:])
		if !identPart(r) {
			break
		}
	}
	return i
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

// number is the end of the number at i: digits with radix, point, exponent and
// suffix.
func number(line string, i int) int {
	for i++; i < len(line); i++ {
		c := line[i]
		switch {
		case digit(c) || c == '_' || c == '.' || c|0x20 >= 'a' && c|0x20 <= 'z':
		case (c == '+' || c == '-') && line[i-1]|0x20 == 'e':
		default:
			return i
		}
	}
	return i
}

// quoted is the end of a string whose closing text is end, searching from i,
// and whether it closed on this line.
func quoted(line string, i int, end string, escapes bool) (int, bool) {
	for i < len(line) {
		if escapes && line[i] == '\\' {
			i += 2
			continue
		}
		if strings.HasPrefix(line[i:], end) {
			return i + len(end), true
		}
		i++
	}
	return len(line), false
}

// next is the first byte at or after i that is not a space, or 0.
func next(line string, i int) byte {
	for ; i < len(line); i++ {
		if line[i] != ' ' && line[i] != '\t' {
			return line[i]
		}
	}
	return 0
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}
