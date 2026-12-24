package kit

import (
	"math"
	"strconv"

	"recursiveai.org/go/oneui"
)

// Slider picks a number in a range. Arrows move one Step, Page Up and Page
// Down ten, Home and End go to the ends; a press on the track takes the value
// under the pointer (WAI-ARIA Authoring Practices, slider).
type Slider struct {
	oneui.Base
	// ID is the slider's element id.
	ID string `oneui:"param"`
	// Min and Max are the range; a Max not above Min means Min+100.
	Min float64 `oneui:"param"`
	Max float64 `oneui:"param"`
	// Step is the smallest change; 0 means 1.
	Step float64 `oneui:"param"`
	// Value is the number shown.
	Value float64 `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnChange makes the slider controlled; without it the slider keeps
	// its own value, starting from Value.
	OnChange func(float64) `oneui:"param"`

	// Disabled dims the slider and blocks its events.
	Disabled bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Track oneui.ElementRef
	// Set by the template, which binds the element; do not set it.
	Thumb oneui.ElementRef
	own   *float64
}

func (s *Slider) max() float64 {
	if s.Max <= s.Min {
		return s.Min + 100
	}
	return s.Max
}

func (s *Slider) step() float64 {
	if s.Step <= 0 {
		return 1
	}
	return s.Step
}

func (s *Slider) value() float64 {
	v := s.Value
	if s.own != nil && s.OnChange == nil {
		v = *s.own
	}
	return math.Max(s.Min, math.Min(v, s.max()))
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Low, High and Now are the aria-value attributes.
func (s *Slider) low() string  { return num(s.Min) }
func (s *Slider) high() string { return num(s.max()) }
func (s *Slider) now() string  { return num(s.value()) }

// percent is the value's place along the track, as a CSS length.
func (s *Slider) percent() string { return num((s.value()-s.Min)/(s.max()-s.Min)*100) + "%" }

func (s *Slider) set(v float64) {
	if s.Disabled {
		return
	}
	v = s.Min + math.Round((v-s.Min)/s.step())*s.step()
	v = math.Max(s.Min, math.Min(v, s.max()))
	if v == s.value() {
		return
	}
	if s.OnChange != nil {
		s.OnChange(v)
	} else {
		s.own = &v
	}
	s.InvalidateAll()
}

func (s *Slider) key(e *oneui.Event) {
	switch e.Key {
	case "ArrowRight", "ArrowUp":
		s.set(s.value() + s.step())
	case "ArrowLeft", "ArrowDown":
		s.set(s.value() - s.step())
	case "PageUp":
		s.set(s.value() + 10*s.step())
	case "PageDown":
		s.set(s.value() - 10*s.step())
	case "Home":
		s.set(s.Min)
	case "End":
		s.set(s.max())
	default:
		return
	}
	e.PreventDefault()
}

func (s *Slider) press(e *oneui.Event) {
	if r, ok, err := s.Track.Rect(); err == nil && ok && r.W > 0 {
		s.set(s.Min + (e.ClientX-r.X)/r.W*(s.max()-s.Min))
	}
}

// tabIndex takes a disabled slider out of the Tab order.
func (s *Slider) tabIndex() string {
	if s.Disabled {
		return "-1"
	}
	return "0"
}

// ariaDisabled is the aria-disabled attribute.
func (s *Slider) ariaDisabled() string { return invalidAttr(s.Disabled) }
