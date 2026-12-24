package browser

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
)

type comp struct{ oneui.Base }

func (*comp) Build(parent, before oneui.NodeID) {}
func (*comp) Update(dirty uint64)               {}

func TestValidTag(t *testing.T) {
	good := []string{"kit-counter", "x-a", "my-element.v2", "a-b_c", "emoji-\U0001F600", "x-é"}
	bad := []string{"", "nohyphen", "Kit-Upper", "9-start", "has space-x", "-a", "annotation-xml", "font-face", "a-<b>"}
	for _, s := range good {
		if !validTag(s) {
			t.Errorf("validTag(%q) = false", s)
		}
	}
	for _, s := range bad {
		if validTag(s) {
			t.Errorf("validTag(%q) = true", s)
		}
	}
}

func TestResolveOptionsErrors(t *testing.T) {
	noop := func(*comp, string) {}
	cases := []struct {
		name string
		opts []Option
		want error
	}{
		{"empty name", []Option{StringParam("", noop)}, ErrInvalidParam},
		{"bad characters", []Option{StringParam("a b", noop)}, ErrInvalidParam},
		{"upper case", []Option{StringParam("Due", noop)}, ErrInvalidParam},
		{"trailing hyphen", []Option{StringParam("due-", noop)}, ErrInvalidParam},
		{"duplicate", []Option{StringParam("due", noop), BoolParam("due", func(*comp, bool) {})}, ErrInvalidParam},
		{"nil setter", []Option{StringParam[*comp]("due", nil)}, ErrNilFunc},
		{"nil raw setter", []Option{Param[*comp]("due", nil)}, ErrNilFunc},
	}
	for _, c := range cases {
		if _, err := resolveOptions(c.opts...); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestResolveOptionsDefaultsAndNames(t *testing.T) {
	cfg, err := resolveOptions()
	if err != nil || !cfg.ShadowDOM || len(cfg.Params) != 0 {
		t.Fatalf("defaults: %+v, %v", cfg, err)
	}
	cfg, err = resolveOptions(WithShadowDOM(false), StringParam("due-date", func(*comp, string) {}), Float64Param("a1-b2-c", func(*comp, float64) {}))
	if err != nil || cfg.ShadowDOM {
		t.Fatalf("options: %+v, %v", cfg, err)
	}
	if got := cfg.Params[0].Property + " " + cfg.Params[1].Property; got != "dueDate a1B2C" {
		t.Errorf("properties = %q", got)
	}
}

// The setters see the same values whether the page passes an attribute or a property.
func TestParamConversions(t *testing.T) {
	type got struct {
		s string
		b bool
		i int32
		d float64
	}
	var g got
	cfg, err := resolveOptions(
		StringParam("s", func(_ *comp, v string) { g.s = v }),
		BoolParam("b", func(_ *comp, v bool) { g.b = v }),
		IntParam("i", func(_ *comp, v int) { g.i = int32(v) }),
		Float64Param("d", func(_ *comp, v float64) { g.d = v }),
	)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(attr string, present bool, text string) {
		for _, p := range cfg.Params {
			if p.Attribute == attr {
				if err := p.apply(&comp{}, present, text); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, c := range []struct {
		attr    string
		present bool
		text    string
		check   func() bool
	}{
		{"s", true, "héllo", func() bool { return g.s == "héllo" }},
		{"s", false, "", func() bool { return g.s == "" }},
		{"b", true, "", func() bool { return g.b }},
		{"b", true, "false", func() bool { return !g.b }},
		{"b", true, "anything", func() bool { return g.b }},
		{"b", false, "", func() bool { return !g.b }},
		{"i", true, "-5", func() bool { return g.i == -5 }},
		{"i", true, "2147483647", func() bool { return g.i == 2147483647 }},
		{"i", true, "2147483648", func() bool { return g.i == 0 }},
		{"i", true, "x12", func() bool { return g.i == 0 }},
		{"i", true, "1.5", func() bool { return g.i == 0 }},
		{"i", true, "", func() bool { return g.i == 0 }},
		{"d", true, ".5", func() bool { return g.d == 0.5 }},
		{"d", true, "1e3", func() bool { return g.d == 1000 }},
		{"d", true, "-0.25", func() bool { return g.d == -0.25 }},
		{"d", true, "abc", func() bool { return g.d == 0 }},
		{"d", true, "NaN", func() bool { return g.d == 0 }},
		{"d", false, "", func() bool { return g.d == 0 }},
	} {
		apply(c.attr, c.present, c.text)
		if !c.check() {
			t.Errorf("%s present=%v %q -> %+v", c.attr, c.present, c.text, g)
		}
	}
}

func TestParamWrongComponentType(t *testing.T) {
	cfg, _ := resolveOptions(StringParam("s", func(*comp, string) {}))
	err := cfg.Params[0].apply(nil, true, "x")
	if err == nil || !strings.Contains(err.Error(), `"s"`) {
		t.Fatalf("err = %v", err)
	}
}
