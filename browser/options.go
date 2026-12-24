package browser

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/oneui"
)

// Errors returned by [Define]. Test for them with
// errors.Is.
var (
	// ErrInvalidTag means the tag is not a valid custom element name: HTML
	// requires a lower-case ASCII letter first, a hyphen somewhere after it
	// and only the characters of the PCENChar production, and forbids the
	// reserved names.
	ErrInvalidTag = errors.New("browser: invalid custom element name")
	// ErrInvalidParam means a parameter name is empty, is not a lower-case
	// attribute name made of letters, digits and hyphens, or is declared twice.
	ErrInvalidParam = errors.New("browser: invalid parameter name")
	// ErrNilFunc means a setter, factory or callback that must be set is nil.
	ErrNilFunc = errors.New("browser: nil function")
	// ErrDefined means the tag is already registered, by this program or by
	// the page.
	ErrDefined = errors.New("browser: tag already defined")
)

// Commit describes one change set applied to an element's DOM, as passed to
// the function of [WithOnCommit].
type Commit struct {
	// Host identifies the element: ids are allocated per connected element,
	// starting at 1, and are not reused.
	Host int
	// Sequence is the change set's sequence number: 1, 2, 3, ... per element.
	Sequence uint64
	// Ops is the number of changes in the set.
	Ops int
	// Bytes is the size of the set in the binary form sent to the page.
	Bytes int
	// Duration is the time the page took to apply the set.
	Duration time.Duration
}

// config is what the options of [Define] resolve to.
type config struct {
	// ShadowDOM is true when each element renders into an open shadow root
	// (the default) and false when it renders into the element itself.
	ShadowDOM bool
	// Params lists the declared parameters in declaration order.
	Params []paramSpec
	// OnCommit, when not nil, is called after each applied change set.
	OnCommit func(Commit)
}

// paramSpec is one declared parameter: an attribute of the element and the
// camel-case property of the same name that feed one setter of the component.
type paramSpec struct {
	// Attribute is the observed attribute, for example "due-date".
	Attribute string
	// Property is the element property, for example "dueDate".
	Property string

	apply func(c oneui.Component, present bool, text string) error
	err   error
}

// Option configures [Define]. Options are applied in order; a bad one makes
// Define fail without registering anything.
type Option func(*config)

// WithShadowDOM chooses where the component renders. true (the default) uses
// an open shadow root, so the component's scoped CSS cannot leak out and page
// CSS cannot leak in, and its style sheets are constructable sheets shared by
// every instance. false renders into the element itself: the sheets become
// style children of the element, which still apply to the whole document.
func WithShadowDOM(on bool) Option { return func(c *config) { c.ShadowDOM = on } }

// WithOnCommit sets a function called after each change set an element applied,
// on the page's thread. It is meant for tools that watch update traffic. A
// nil function removes it.
func WithOnCommit(f func(Commit)) Option { return func(c *config) { c.OnCommit = f } }

// Param maps the attribute (and the property of the same name in camel case)
// to set, which receives the raw text and whether the attribute is present. A
// removed attribute and a property set to null or false call set with
// present false and empty text; a property set to true is present with empty
// text and any other property value is present with its string form. set runs
// on the page's thread, once for each parameter present before the component
// is mounted and again for each later change. C is the component type the
// factory returns; a mismatch is reported as an error to the page's console.
func Param[C oneui.Component](attribute string, set func(c C, value string, present bool)) Option {
	return addParam(attribute, set != nil, func(c oneui.Component, present bool, text string) error {
		cc, ok := c.(C)
		if !ok {
			return fmt.Errorf("browser: parameter %q: component is %T", attribute, c)
		}
		set(cc, text, present)
		return nil
	})
}

// StringParam is [Param] for a string: a missing attribute or a null property
// is "".
func StringParam[C oneui.Component](attribute string, set func(c C, value string)) Option {
	return Param(attribute, wrap(set != nil, func(c C, text string, present bool) { set(c, text) }))
}

// BoolParam is [Param] for a bool. The attribute is true when present with any
// text but "false" (so a bare attribute is true), and false when removed.
func BoolParam[C oneui.Component](attribute string, set func(c C, value bool)) Option {
	return Param(attribute, wrap(set != nil, func(c C, text string, present bool) { set(c, parseBool(text, present)) }))
}

// IntParam is [Param] for an int. Text that is not a base-10 integer within the
// range of an int32, an empty attribute and a removed attribute give 0.
func IntParam[C oneui.Component](attribute string, set func(c C, value int)) Option {
	return Param(attribute, wrap(set != nil, func(c C, text string, present bool) { set(c, int(parseInt32(text, present))) }))
}

// Float64Param is [Param] for a float64. Text that is not a decimal number
// (".5" and "1e3" are), an empty attribute and a removed attribute give 0.
func Float64Param[C oneui.Component](attribute string, set func(c C, value float64)) Option {
	return Param(attribute, wrap(set != nil, func(c C, text string, present bool) { set(c, parseDouble(text, present)) }))
}

// wrap keeps a nil setter nil so addParam can report it.
func wrap[C oneui.Component](ok bool, f func(c C, text string, present bool)) func(c C, text string, present bool) {
	if !ok {
		return nil
	}
	return f
}

func addParam(attribute string, haveSetter bool, apply func(oneui.Component, bool, string) error) Option {
	return func(c *config) {
		p := paramSpec{Attribute: attribute, Property: camelCase(attribute), apply: apply}
		switch {
		case !validParamName(attribute):
			p.err = fmt.Errorf("%w: %q", ErrInvalidParam, attribute)
		case !haveSetter:
			p.err = fmt.Errorf("%w: setter of parameter %q", ErrNilFunc, attribute)
		}
		c.Params = append(c.Params, p)
	}
}

// resolveOptions applies opts to the defaults and checks them: it returns the
// first error among the options (a bad or duplicate parameter name wraps
// [ErrInvalidParam], a nil setter [ErrNilFunc]).
func resolveOptions(opts ...Option) (config, error) {
	cfg := config{ShadowDOM: true}
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	seen := make(map[string]bool, len(cfg.Params))
	for _, p := range cfg.Params {
		if p.err != nil {
			return config{}, p.err
		}
		if seen[p.Attribute] {
			return config{}, fmt.Errorf("%w: %q is declared twice", ErrInvalidParam, p.Attribute)
		}
		seen[p.Attribute] = true
	}
	return cfg, nil
}

// validParamName reports whether s can name an attribute the page's HTML
// parser delivers unchanged: it lower-cases attribute names, so only
// lower-case names can be observed.
func validParamName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' || s[len(s)-1] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return !strings.Contains(s, "--")
}

// camelCase turns due-date into dueDate, the property name that goes with the
// attribute.
func camelCase(attr string) string {
	var b strings.Builder
	up := false
	for i := 0; i < len(attr); i++ {
		c := attr[i]
		if c == '-' {
			up = true
			continue
		}
		if up && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		up = false
		b.WriteByte(c)
	}
	return b.String()
}

func parseBool(text string, present bool) bool {
	return present && !strings.EqualFold(strings.TrimSpace(text), "false")
}

func parseInt32(text string, present bool) int32 {
	if !present {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
	if err != nil {
		return 0
	}
	return int32(n)
}

func parseDouble(text string, present bool) float64 {
	if !present {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(f) {
		return 0
	}
	return f
}

// reservedNames are valid custom element names that HTML reserves for
// existing elements (HTML, "valid custom element name").
var reservedNames = map[string]bool{
	"annotation-xml": true, "color-profile": true, "font-face": true, "font-face-src": true,
	"font-face-uri": true, "font-face-format": true, "font-face-name": true, "missing-glyph": true,
}

// validTag reports whether tag is a valid custom element name (HTML,
// "valid custom element name"): it starts with a lower-case ASCII letter,
// contains a hyphen, uses only the PCENChar characters and is not reserved.
func validTag(tag string) bool {
	if tag == "" || tag[0] < 'a' || tag[0] > 'z' || !strings.Contains(tag, "-") || reservedNames[tag] || !utf8.ValidString(tag) {
		return false
	}
	for _, r := range tag {
		if !pcenChar(r) {
			return false
		}
	}
	return true
}

func pcenChar(r rune) bool {
	switch {
	case r == '-', r == '.', r == '_', r == 0xB7:
		return true
	case r >= '0' && r <= '9', r >= 'a' && r <= 'z':
		return true
	}
	for _, rg := range pcenRanges {
		if r >= rg[0] && r <= rg[1] {
			return true
		}
	}
	return false
}

var pcenRanges = [][2]rune{
	{0xC0, 0xD6}, {0xD8, 0xF6}, {0xF8, 0x37D}, {0x37F, 0x1FFF}, {0x200C, 0x200D}, {0x203F, 0x2040},
	{0x2070, 0x218F}, {0x2C00, 0x2FEF}, {0x3001, 0xD7FF}, {0xF900, 0xFDCF}, {0xFDF0, 0xFFFD}, {0x10000, 0xEFFFF},
}
