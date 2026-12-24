package kit

import (
	"regexp"
	"strings"
	"unicode"

	"recursiveai.org/go/oneui"
)

// InputOTP is a one-time code field: one real input drawn as boxes. Typing
// appends, Backspace removes the last character.
type InputOTP struct {
	oneui.Base
	// ID is the input's element id.
	ID string `oneui:"param"`
	// Length is the number of characters; 0 means 6.
	Length int `oneui:"param"`
	// Letters also keeps letters; the default keeps digits only.
	Letters bool `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnChange hears the code after each edit.
	OnChange func(string) `oneui:"param"`
	// OnComplete hears the code once it reaches Length.
	OnComplete func(string) `oneui:"param"`

	// Pattern is a regular expression (RE2) each character must match. Empty
	// means digits, or digits and letters when Letters is set.
	Pattern string `oneui:"param"`
	// Groups are the sizes of the groups the boxes are drawn in, with a
	// separator between them.
	Groups []int `oneui:"param"`
	// Value is the code shown at first.
	Value string `oneui:"param"`
	// Invalid marks the field as wrong.
	Invalid bool `oneui:"param"`
	// Disabled blocks the field.
	Disabled bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Field oneui.ElementRef
	re    *regexp.Regexp
	code  string
}

func (o *InputOTP) length() int {
	if o.Length <= 0 || o.Length > 64 {
		return 6
	}
	return o.Length
}

type otpBox struct {
	I                      int
	Char                   string
	Separator, First, Last bool
	bad                    bool
}

// Classes is a box's class list.
func (b otpBox) Classes() string {
	c := "box"
	if b.First {
		c += " first"
	}
	if b.Last {
		c += " last"
	}
	if b.bad {
		c += " bad"
	}
	return c
}

// boxes are the drawn characters.
func (o *InputOTP) boxes() []otpBox {
	r := []rune(o.code)
	out := make([]otpBox, o.length())
	for i := range out {
		out[i].I, out[i].bad = i, o.Invalid
		out[i].First, out[i].Last = i == 0, i == len(out)-1
		if i < len(r) {
			out[i].Char = string(r[i])
		}
	}
	at := 0
	for _, n := range o.Groups {
		if n <= 0 || n >= len(out)-at {
			break
		}
		at += n
		out[at-1].Last, out[at].First, out[at].Separator = true, true, true
	}
	return out
}

// accepts reports whether r may be typed.
func (o *InputOTP) accepts(r rune) bool {
	if o.Pattern == "" {
		return unicode.IsDigit(r) || (o.Letters && unicode.IsLetter(r))
	}
	if o.re == nil {
		re, err := regexp.Compile("^(?:" + o.Pattern + ")$")
		if err != nil {
			return false
		}
		o.re = re
	}
	return o.re.MatchString(string(r))
}

// inputMode is the inputmode attribute.
func (o *InputOTP) inputMode() string {
	if o.Pattern == "" && !o.Letters {
		return "numeric"
	}
	return "text"
}

// invalidAttr is the aria-invalid attribute.
func (o *InputOTP) invalidAttr() string {
	return invalidAttr(o.Invalid || fieldInvalid(&o.Base, o.ID))
}

// OnMounted shows the starting value.
func (o *InputOTP) OnMounted() {
	followField(&o.Base, o.ID)
	if o.Value == "" || !o.Field.IsBound() {
		return
	}
	o.code = o.Value
	if r := []rune(o.code); len(r) > o.length() {
		o.code = string(r[:o.length()])
	}
	o.Context().SetProperty(o.Field.Node(), "value", o.code)
	o.InvalidateAll()
}

func (o *InputOTP) input(e *oneui.Event) {
	kept := strings.Map(func(r rune) rune {
		if o.accepts(r) {
			return r
		}
		return -1
	}, e.Value)
	if r := []rune(kept); len(r) > o.length() {
		kept = string(r[:o.length()])
	}
	if kept != e.Value {
		o.Context().SetProperty(o.Field.Node(), "value", kept)
	}
	if kept == o.code {
		return
	}
	o.code = kept
	o.InvalidateAll()
	if o.OnChange != nil {
		o.OnChange(kept)
	}
	if len([]rune(kept)) == o.length() && o.OnComplete != nil {
		o.OnComplete(kept)
	}
}
