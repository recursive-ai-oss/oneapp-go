package kit

import "recursiveai.org/go/oneui"

// ScrollerModel drives a MessageScroller from code. The app creates it, passes
// it as the scroller's Model and uses it on the UI thread.
type ScrollerModel struct {
	end, changed func()
}

// NewScrollerModel returns a model for one MessageScroller.
func NewScrollerModel() *ScrollerModel { return &ScrollerModel{} }

// ScrollToEnd shows the newest content.
func (m *ScrollerModel) ScrollToEnd() {
	if m.end != nil {
		m.end()
	}
}

// ContentChanged says the content inside the scroller grew: a scroller that
// was at the end follows it.
func (m *ScrollerModel) ContentChanged() {
	if m.changed != nil {
		m.changed()
	}
}

type messageRow struct {
	I    int
	Text string
}

// MessageScroller is a log that stays at its end while output streams in,
// leaves the reader where they scrolled, and shows a button to the newest
// content.
type MessageScroller struct {
	oneui.Base
	// Label is the log's accessible name.
	Label string `oneui:"param"`
	// Messages are lines of text; content inside the tag follows them.
	Messages []string `oneui:"param"`
	// Height is the log's CSS height; empty means 200px.
	Height string `oneui:"param"`
	// Model tells the scroller about content it cannot see change.
	Model *ScrollerModel `oneui:"param"`
	// NoFollow keeps the view where it is when content arrives.
	NoFollow bool `oneui:"param"`
	// ButtonLabel names the button to the end; empty means "Latest".
	ButtonLabel string `oneui:"param"`

	// away is set while the reader is above the end.
	away bool

	// Set by the template, which binds the element; do not set it.
	View oneui.ElementRef
	seen int
}

// rows are the Messages as shown.
func (m *MessageScroller) rows() []messageRow {
	out := make([]messageRow, len(m.Messages))
	for i, s := range m.Messages {
		out[i] = messageRow{i, s}
	}
	if len(out) != m.seen {
		m.seen = len(out)
		_, _ = m.SetTimeout(0, m.changed)
	}
	return out
}

// viewHeight is the log's height.
func (m *MessageScroller) viewHeight() string {
	if m.Height == "" {
		return "200px"
	}
	return m.Height
}

// latest is the button's accessible name.
func (m *MessageScroller) latest() string {
	if m.ButtonLabel == "" {
		return "Latest"
	}
	return m.ButtonLabel
}

// OnMounted connects the Model and shows the end.
func (m *MessageScroller) OnMounted() {
	if m.Model != nil {
		m.Model.end, m.Model.changed = m.ScrollToEnd, m.changed
		m.AtDispose(func() { m.Model.end, m.Model.changed = nil, nil })
	}
	_, _ = m.SetTimeout(0, m.changed)
}

// ScrollToEnd shows the newest content.
func (m *MessageScroller) ScrollToEnd() {
	_ = m.View.SetScrollTop(1 << 30)
	setState(&m.Base, &m.away, false)
}

func (m *MessageScroller) changed() {
	if !m.NoFollow && !m.away {
		// The content is laid out after this turn's changes are applied.
		_, _ = m.SetTimeout(0, func() { _ = m.View.SetScrollTop(1 << 30) })
		return
	}
	_, _ = m.SetTimeout(0, m.scrolled)
}

func (m *MessageScroller) scrolled() {
	s, ok, err := m.View.ScrollMetrics()
	if err == nil && ok {
		setState(&m.Base, &m.away, s.ScrollHeight-s.ClientHeight-s.ScrollTop > 1)
	}
}

func (m *MessageScroller) isAway() bool { return m.away }
