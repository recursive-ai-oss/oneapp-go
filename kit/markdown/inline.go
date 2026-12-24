package markdown

import "strings"

// inline highlights the inline syntax of one line. Its scratch buffer is
// reused between lines.
type inline struct {
	st []Style
}

// line returns the spans of src[a:b] and whether a comment is still open at
// its end. A comment is >>text<<, which may run over several lines.
func (in *inline) line(src string, a, b int, inComment bool) ([]Span, bool) {
	if a == b {
		return nil, inComment
	}
	var out []Span
	add := func(from, to int, st Style) {
		if from >= to {
			return
		}
		if n := len(out); n > 0 && out[n-1].Style == st && out[n-1].End == from {
			out[n-1].End = to
			return
		}
		out = append(out, Span{from, to, st})
	}
	line := src[:b]
	pos := a
	if inComment {
		i := strings.Index(line[pos:], "<<")
		if i < 0 {
			add(pos, b, Comment)
			return out, true
		}
		add(pos, pos+i, Comment)
		add(pos+i, pos+i+2, CommentMarker)
		pos += i + 2
		inComment = false
	}
	for pos < b {
		i := strings.Index(line[pos:], ">>")
		if i < 0 {
			in.region(src, pos, b, add)
			break
		}
		open := pos + i
		in.region(src, pos, open, add)
		add(open, open+2, CommentMarker)
		pos = open + 2
		j := strings.Index(line[pos:], "<<")
		if j < 0 {
			add(pos, b, Comment)
			return out, true
		}
		add(pos, pos+j, Comment)
		add(pos+j, pos+j+2, CommentMarker)
		pos += j + 2
	}
	return out, false
}

// region styles src[a:b], text outside comments.
func (in *inline) region(src string, a, b int, add func(from, to int, st Style)) {
	if a >= b {
		return
	}
	n := b - a
	hl := min(n, MaxInlineBytes)
	if cap(in.st) < hl {
		in.st = make([]Style, hl)
	}
	st := in.st[:hl]
	clear(st)
	s := src[a : a+hl]
	if strings.ContainsAny(s, "`*_[") {
		codeSpans(s, st)
		pairs(s, st, "***", "___", Bold|Italic)
		pairs(s, st, "**", "__", Bold)
		italic(s, st, '*')
		italic(s, st, '_')
		links(s, st)
	}
	// Run-length encode the per-byte styles.
	from := 0
	for i := 1; i <= hl; i++ {
		if i == hl || st[i] != st[from] {
			add(a+from, a+i, st[from])
			from = i
		}
	}
	add(a+hl, b, 0)
}

// opaque reports whether byte i is part of a code span or already used syntax,
// and so cannot start or end another construct.
func opaque(st []Style, i int) bool { return st[i]&(Code|CodeTick|Delim) != 0 }

// codeSpans marks `code` spans: a run of backticks, a body without backticks,
// and a run of the same length. The body cannot contain a backtick, so the
// closer is the next run; when that run is shorter than the opener, the opener
// is shortened from its left (as the span "“a`" is code between the last
// backtick of the opener and the closer).
func codeSpans(s string, st []Style) {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		k := strings.IndexByte(s[j:], '`')
		if k < 0 {
			return // no more backticks to close with
		}
		c := j + k
		e := c
		for e < len(s) && s[e] == '`' {
			e++
		}
		t := min(j-i, e-c)
		for x := j - t; x < j; x++ {
			st[x] |= CodeTick | Delim
		}
		for x := j; x < c; x++ {
			st[x] |= Code
		}
		for x := c; x < c+t; x++ {
			st[x] |= CodeTick | Delim
		}
		i = c + t
	}
}

// pairs marks text between two equal delimiters, d1 or d2, with style sty and
// the delimiters themselves as Delim. The closer is the first later delimiter
// after at least one character of content, so "**a** **b**" is two spans.
func pairs(s string, st []Style, d1, d2 string, sty Style) {
	w := len(d1)
	at := func(i int, d string) bool {
		if i+w > len(s) || s[i:i+w] != d {
			return false
		}
		for x := i; x < i+w; x++ {
			if opaque(st, x) {
				return false
			}
		}
		return true
	}
	for i := 0; i+2*w < len(s)+0; {
		var d string
		switch {
		case at(i, d1):
			d = d1
		case at(i, d2):
			d = d2
		default:
			i++
			continue
		}
		j := i + w + 1
		for ; j+w <= len(s); j++ {
			if at(j, d) {
				break
			}
		}
		if j+w > len(s) {
			i++
			continue
		}
		for x := i; x < j+w; x++ {
			st[x] |= sty
		}
		for x := i; x < i+w; x++ {
			st[x] |= Delim
		}
		for x := j; x < j+w; x++ {
			st[x] |= Delim
		}
		i = j + w
	}
}

func isWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// italic marks *text* or _text_. An opener must not follow a word character or
// the same delimiter and must not be followed by it; a closer must not follow
// or precede the delimiter and must not be followed by a word character, so
// snake_case and 2*3*4 are not emphasis.
func italic(s string, st []Style, d byte) {
	for i := 0; i < len(s); i++ {
		if s[i] != d || opaque(st, i) || i > 0 && (isWord(s[i-1]) || s[i-1] == d) || i+1 < len(s) && s[i+1] == d {
			continue
		}
		j := i + 2
		for ; j < len(s); j++ {
			if s[j] == d && !opaque(st, j) && s[j-1] != d && (j+1 == len(s) || s[j+1] != d && !isWord(s[j+1])) {
				break
			}
		}
		if j >= len(s) {
			continue
		}
		for x := i; x <= j; x++ {
			st[x] |= Italic
		}
		st[i] |= Delim
		st[j] |= Delim
		i = j
	}
}

// links marks [text](destination): the destination has no space or ")".
func links(s string, st []Style) {
	for i := 0; i < len(s); i++ {
		if s[i] != '[' || opaque(st, i) {
			continue
		}
		c := strings.IndexByte(s[i+1:], ']')
		if c <= 0 {
			continue
		}
		c += i + 1
		if c+2 >= len(s) || s[c+1] != '(' {
			continue
		}
		e := c + 2
		for e < len(s) && s[e] != ')' && !isSpace(s[e]) {
			e++
		}
		if e == c+2 || e >= len(s) || s[e] != ')' {
			continue
		}
		for x := i; x <= c; x++ {
			st[x] |= LinkText
		}
		for x := c + 1; x <= e; x++ {
			st[x] |= LinkURL
		}
		i = e
	}
}
