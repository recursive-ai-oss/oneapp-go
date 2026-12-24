package highlight_test

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/kit/highlight"
)

func coloured(text string, lang highlight.Language) string {
	var b []string
	for _, t := range highlight.Tokenize(text, lang) {
		if t.Kind != highlight.Plain {
			b = append(b, t.Kind.String()+"="+text[t.Start:t.Start+t.Length])
		}
	}
	return strings.Join(b, " ")
}

func ExampleTokenize() {
	src := "return 42 // done"
	for _, t := range highlight.Tokenize(src, highlight.Parse("go")) {
		if t.Kind != highlight.Plain {
			fmt.Println(t.Kind, src[t.Start:t.Start+t.Length])
		}
	}
	// Output:
	// Keyword return
	// Number 42
	// Comment // done
}

func TestTokenize(t *testing.T) {
	for _, c := range []struct {
		lang      highlight.Language
		src, want string
	}{
		{highlight.CSharp, "var x = 42; // answer\nreturn \"ok\";", `Keyword=var Number=42 Comment=// answer Keyword=return StringLiteral="ok"`},
		{highlight.JSON, `{"a": 1, "b": true}`, `Property="a" Number=1 Property="b" Constant=true`},
		{highlight.Diff, "+new\n-old", "Added=+new Removed=-old"},
		{highlight.Python, "def f(): # c", "Keyword=def Function=f Comment=# c"},
		{highlight.PlainText, "var x = 1", ""},
		{highlight.CSharp, "/* open\nstill */ return", "Comment=/* open Comment=still */ Keyword=return"},
	} {
		if got := coloured(c.src, c.lang); got != c.want {
			t.Errorf("%v %q: got %s, want %s", c.lang, c.src, got, c.want)
		}
	}
}

// The runs cover every byte of a line in order, whatever the input.
func FuzzLine(f *testing.F) {
	for _, s := range []string{"\"", "/* ", "<a b='", "a{b:url(", "```", "$ echo ${", "\\", "- a: \"b\\", "`${"} {
		for l := highlight.PlainText; l <= highlight.Go; l++ {
			f.Add(s, uint8(l), uint32(0))
		}
	}
	f.Fuzz(func(t *testing.T, line string, lang uint8, state uint32) {
		if len(line) > 4096 {
			return
		}
		line = strings.ReplaceAll(line, "\n", " ")
		tokens, _ := highlight.Line(highlight.Language(lang%14), line, highlight.State(state), nil)
		at := 0
		for _, k := range tokens {
			if k.Start != at || k.Length <= 0 {
				t.Fatalf("%q: run %+v at %d", line, k, at)
			}
			at += k.Length
		}
		if at != len(line) {
			t.Fatalf("%q: runs end at %d of %d", line, at, len(line))
		}
	})
}
