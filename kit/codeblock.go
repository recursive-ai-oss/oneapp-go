package kit

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneapp/kit/highlight"
	"recursiveai.org/go/oneui"
)

// CodeBlock shows code on the muted surface, coloured by its language, with a
// copy button. The kit does not use the clipboard: OnCopy receives the code.
// At most 20 000 lines are drawn.
type CodeBlock struct {
	oneui.Base
	// Code is the text shown.
	Code string `oneui:"param"`
	// Title is written above the code.
	Title string `oneui:"param"`
	// Language is a name or file extension (see highlight.Parse).
	Language string `oneui:"param"`
	// NoHighlight turns the colours off.
	NoHighlight bool `oneui:"param"`
	// LineNumbers numbers the lines.
	LineNumbers bool `oneui:"param"`
	// Wrap breaks long lines instead of scrolling.
	Wrap bool `oneui:"param"`
	// Small uses smaller text.
	Small bool `oneui:"param"`
	// NoCopy removes the copy button.
	NoCopy bool `oneui:"param"`
	// OnCopy receives the code when the button is pressed.
	OnCopy func(string) `oneui:"param"`
}

type codeRun struct {
	I           int
	Text, Class string
}

type codeLine struct {
	I    int
	Runs []codeRun
	End  string
}

// Number is the line's number.
func (l codeLine) Number() string { return strconv.Itoa(l.I + 1) }

var codeClasses = map[highlight.Kind]string{
	highlight.Keyword: "keyword", highlight.StringLiteral: "string", highlight.Number: "num", highlight.Comment: "comment",
	highlight.Constant: "constant", highlight.Type: "type", highlight.Function: "function", highlight.Property: "property",
	highlight.Tag: "tag", highlight.Attribute: "attribute", highlight.Variable: "variable", highlight.Meta: "meta",
	highlight.Heading: "heading", highlight.Added: "added", highlight.Removed: "removed",
}

const maxCodeLines = 20000

// lines are the code's lines in runs of one colour.
func (b *CodeBlock) lines() []codeLine {
	lang := highlight.Parse(b.Language)
	if b.NoHighlight {
		lang = highlight.PlainText
	}
	text := strings.Split(b.Code, "\n")
	text = text[:min(len(text), maxCodeLines)]
	out := make([]codeLine, len(text))
	var state highlight.State
	var tokens []highlight.Token
	for i, line := range text {
		tokens, state = highlight.Line(lang, line, state, tokens[:0])
		out[i].I = i
		if i < len(text)-1 {
			out[i].End = "\n"
		}
		for j, t := range tokens {
			out[i].Runs = append(out[i].Runs, codeRun{I: j, Text: line[t.Start : t.Start+t.Length], Class: codeClasses[t.Kind]})
		}
	}
	return out
}

// headed reports whether the block has a header row.
func (b *CodeBlock) headed() bool { return b.Title != "" || b.canCopy() }

// canCopy reports whether the block has a copy button.
func (b *CodeBlock) canCopy() bool { return !b.NoCopy }

// classes is the element's class list.
func (b *CodeBlock) classes() string {
	c := "code"
	if b.Wrap {
		c += " wrap"
	}
	if b.Small {
		c += " small"
	}
	return c
}

func (b *CodeBlock) copyCode() {
	if b.OnCopy != nil {
		b.OnCopy(b.Code)
	}
}
