package oneapp

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"recursiveai.org/go/oneplatform/appearance"
	"recursiveai.org/go/onerender"
)

// The harness verbs for how a window's page is shown and resized.

func displayVerbs() []*verb {
	return []*verb{
		{name: "appearance", windowed: true, doc: "Reads the appearance the page answers with; arguments override the desktop's values (nothing on the machine changes), reset follows the desktop again.",
			args: []argSpec{{"colorScheme", kString, "light or dark"}, {"reducedMotion", kBool, ""}, {"reducedTransparency", kBool, ""}, {"forcedColors", kBool, ""},
				{"contrast", kString, "none, more, less or custom"}, {"textScale", kNum, "0.5 to 3"}, {"pointer", kString, "fine, coarse or none"}, {"hover", kBool, ""},
				{"anyPointer", kString, "none, fine, coarse or both"}, {"anyHover", kBool, ""}, {"accentColor", kString, "#rrggbb"}, {"reset", kBool, ""},
				{"appColorScheme", kString, "system, light or dark"}, {"windowColorScheme", kString, "system, light or dark"}},
			run: appearanceVerb},
		{name: "zoom", windowed: true, doc: "Reads and sets the window's page zoom.", args: []argSpec{{"zoom", kNum, "0.25 to 5"}, {"step", kString, "in, out or reset"}},
			run: func(c *call) (any, error) {
				w := c.win
				if c.has("zoom") && c.has("step") {
					return nil, vErr(codeInvalid, "give zoom or step, not both")
				}
				if c.has("zoom") {
					z, err := c.num("zoom", 1)
					if err != nil {
						return nil, err
					}
					if err := w.SetZoom(z); err != nil {
						return nil, vErr(codeInvalid, "%v", err)
					}
				}
				if c.has("step") {
					switch s, _ := c.str("step", ""); s {
					case "in":
						w.ZoomIn()
					case "out":
						w.ZoomOut()
					case "reset":
						w.ResetZoom()
					default:
						return nil, vErr(codeInvalid, "step must be in, out or reset")
					}
				}
				c.app.settle()
				vw, vh := w.doc.Page().Viewport()
				dpr := w.doc.Page().DevicePixelRatio()
				return map[string]any{"zoom": w.Zoom(), "scale": dpr, "devicePixelRatio": dpr,
					"viewport": map[string]float64{"width": cssPx(vw), "height": cssPx(vh)}, "shortcuts": c.win.ZoomShortcuts()}, nil
			}},
		{name: "cursor", windowed: true, doc: "The window's pointer shape, without moving the pointer.", run: func(c *call) (any, error) {
			return map[string]any{"cursor": c.win.cursorKeyword(), "cursorHidden": c.win.plat.CursorHidden()}, nil
		}},
	}
}

func appearanceVerb(c *call) (any, error) {
	a, w := c.app, c.win
	o := a.display.override
	if reset, err := c.boolean("reset", false); err != nil {
		return nil, err
	} else if reset {
		o = appearanceOverride{}
	}
	var err error
	flag := func(name string, dst **bool) {
		if c.has(name) && err == nil {
			var v bool
			if v, err = c.boolean(name, false); err == nil {
				*dst = &v
			}
		}
	}
	word := func(name string, allowed ...string) (string, bool) {
		if !c.has(name) || err != nil {
			return "", false
		}
		s, e := c.str(name, "")
		if e != nil {
			err = e
			return "", false
		}
		for _, x := range allowed {
			if s == x {
				return s, true
			}
		}
		err = vErr(codeInvalid, "%s must be one of %s", name, strings.Join(allowed, ", "))
		return "", false
	}
	flag("reducedMotion", &o.reducedMotion)
	flag("reducedTransparency", &o.reducedTransparency)
	flag("forcedColors", &o.forcedColors)
	flag("hover", &o.hover)
	flag("anyHover", &o.anyHover)
	if s, ok := word("colorScheme", "light", "dark"); ok {
		dark := s == "dark"
		o.dark = &dark
	}
	if s, ok := word("contrast", "none", "more", "less", "custom"); ok {
		v := onerender.Contrast(strings.Replace(s, "none", "", 1))
		o.contrast = &v
	}
	kind := map[string]onerender.PointerKind{"fine": onerender.PointerFine, "both": onerender.PointerFine, "coarse": onerender.PointerCoarse, "none": onerender.PointerNone}
	if s, ok := word("pointer", "fine", "coarse", "none"); ok {
		v := kind[s]
		o.pointer = &v
	}
	if s, ok := word("anyPointer", "none", "fine", "coarse", "both"); ok {
		v := kind[s]
		o.anyPointer = &v
		o.bothPointers = s == "both"
	}
	if c.has("textScale") && err == nil {
		var v float64
		if v, err = c.num("textScale", 1); err == nil {
			if !(v >= 0.5 && v <= 3) {
				return nil, vErr(codeInvalid, "textScale must be 0.5 to 3")
			}
			o.textScale = &v
		}
	}
	if c.has("accentColor") && err == nil {
		s, _ := c.str("accentColor", "")
		n, e := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
		if e != nil || len(s) != 7 || s[0] != '#' {
			return nil, vErr(codeInvalid, "accentColor must be #rrggbb")
		}
		v := color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
		o.accent = &v
	}
	schemes := map[string]ColorScheme{"system": SchemeSystem, "light": SchemeLight, "dark": SchemeDark}
	appScheme, winScheme := a.display.scheme, w.disp.scheme
	if s, ok := word("appColorScheme", "system", "light", "dark"); ok {
		appScheme = schemes[s]
	}
	if s, ok := word("windowColorScheme", "system", "light", "dark"); ok {
		winScheme = schemes[s]
	}
	if err != nil {
		return nil, err
	}
	a.display.override, a.display.scheme, w.disp.scheme = o, appScheme, winScheme
	a.applyAppearance()
	a.settle()
	m := w.media()
	sys := a.display.system
	scheme := func(dark bool) string {
		if dark {
			return "dark"
		}
		return "light"
	}
	contrast := func(c onerender.Contrast) string {
		if c == "" {
			return "none"
		}
		return string(c)
	}
	system := map[string]any{"colorScheme": scheme(sys.Scheme == appearance.SchemeDark), "reducedMotion": sys.ReducedMotion,
		"highContrast": sys.HighContrast, "textScale": a.textScale()}
	if sys.HasAccent {
		system["accentColor"] = fmt.Sprintf("#%02x%02x%02x", sys.Accent.R, sys.Accent.G, sys.Accent.B)
	}
	pointer := func(k onerender.PointerKind) string {
		if k == "" {
			return "fine"
		}
		return string(k)
	}
	return map[string]any{
		"system": system, "window": map[string]any{"colorScheme": scheme(m.DarkScheme)},
		"appColorScheme": a.display.scheme.String(), "windowColorScheme": w.disp.scheme.String(), "textZoom": w.TextScale(),
		"media": map[string]any{"prefers-color-scheme": scheme(m.DarkScheme), "prefers-reduced-motion": m.ReducedMotion,
			"prefers-reduced-transparency": m.ReducedTransparency, "forced-colors": m.ForcedColors, "prefers-contrast": contrast(m.Contrast),
			"pointer": pointer(m.Pointer), "any-pointer": pointer(m.AnyPointer), "hover": !m.NoHover, "any-hover": !m.NoAnyHover},
	}, nil
}
