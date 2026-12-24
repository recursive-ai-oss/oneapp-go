package kit

import "recursiveai.org/go/oneui"

// toastItem is a toast as the Toaster's template sees it.
type toastItem struct {
	ID          int
	Title       string
	Description string
	Variant     ToastVariant
	ActionLabel string
}

// Toaster shows the toasts of a [ToastModel] in the corner of the window. Put
// one in the page. It is a polite live region (role "region", aria-live
// "polite"); each toast is a role "status" card. At most [MaxVisibleToasts]
// show, the newest. A toast leaves after its duration, counted on the host's
// clock, or when its action is pressed.
type Toaster struct {
	oneui.Base
	// Model is the stack to show; the default is the one of the context, see
	// [ToastsOf].
	Model *ToastModel `oneui:"param"`
	// Label is the region's accessible name; the default is "Notifications".
	Label string `oneui:"param"`

	// items are the visible toasts.
	items []toastItem

	timers map[int]*oneui.Timer
}

func (t *Toaster) model() *ToastModel {
	if t.Model != nil {
		return t.Model
	}
	return ToastsOf(t.Context())
}

// labelText is the region's accessible name.
func (t *Toaster) labelText() string {
	if t.Label == "" {
		return "Notifications"
	}
	return t.Label
}

// OnMounted follows the model.
func (t *Toaster) OnMounted() {
	m := t.model()
	t.AtDispose(m.OnChange(t.sync))
	t.sync()
}

func (t *Toaster) sync() {
	m := t.model()
	recs := m.snapshot()
	if len(recs) > MaxVisibleToasts {
		recs = recs[len(recs)-MaxVisibleToasts:]
	}
	items := make([]toastItem, len(recs))
	live := map[int]bool{}
	for i, r := range recs {
		v := r.Variant
		if v == "" {
			v = ToastDefault
		}
		items[i] = toastItem{ID: r.id, Title: r.Title, Description: r.Description, Variant: v, ActionLabel: r.ActionLabel}
		live[r.id] = true
		t.arm(m, r)
	}
	for id, tm := range t.timers {
		if !live[id] {
			tm.Stop()
			delete(t.timers, id)
		}
	}
	t.items = items
	t.InvalidateAll()
}

// arm starts the toast's expiry timer once.
func (t *Toaster) arm(m *ToastModel, r toastRec) {
	if t.timers == nil {
		t.timers = map[int]*oneui.Timer{}
	}
	if _, ok := t.timers[r.id]; ok || r.Duration < 0 {
		return
	}
	d := r.Duration
	if d == 0 {
		d = DefaultToastDuration
	}
	id := r.id
	tm, err := t.SetTimeout(d, func() { delete(t.timers, id); m.Dismiss(id) })
	if err == nil {
		t.timers[id] = tm
	}
}

// act runs a toast's action and dismisses it.
func (t *Toaster) act(id int) {
	m := t.model()
	r, ok := m.find(id)
	m.Dismiss(id)
	if ok && r.OnAction != nil {
		r.OnAction()
	}
}

func (t *Toaster) visibleItems() []toastItem { return t.items }
