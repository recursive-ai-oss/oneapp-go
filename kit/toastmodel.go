package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"runtime"
	"sync"
	"time"
	"weak"

	"recursiveai.org/go/oneui"
)

// Toast variants.
const (
	ToastDefault ToastVariant = "default"
	ToastSuccess ToastVariant = "success"
	ToastInfo    ToastVariant = "info"
	ToastWarning ToastVariant = "warning"
	ToastError   ToastVariant = "error"
)

// DefaultToastDuration is how long a toast stays when its Duration is zero.
const DefaultToastDuration = 4 * time.Second

// MaxVisibleToasts is how many toasts show at once; the newest win.
const MaxVisibleToasts = 3

// Toast is one message.
type Toast struct {
	// Title is the message; Description is an optional second line.
	Title, Description string
	// Variant is one of the Toast constants; empty means ToastDefault.
	Variant ToastVariant
	// Duration is how long the toast stays, on the host's clock. Zero means
	// [DefaultToastDuration]; a negative duration keeps it until dismissed.
	Duration time.Duration
	// ActionLabel, when set, adds a button with that label that calls
	// OnAction and dismisses the toast.
	ActionLabel string
	OnAction    func()
}

type toastRec struct {
	id int
	Toast
}

// ToastModel is a stack of toasts shown by a [Toaster]. Every oneui context,
// one per window (in a page, one per custom element), has a stack of its own:
// [ToastsOf] returns it, [ShowToast] and the other package functions write to
// it, and a Toaster without a Model shows it. A Toaster given a model of its
// own shows that stack instead, wherever it is. The zero value is an empty
// stack, safe for concurrent use.
type ToastModel struct {
	mu   sync.Mutex
	next int
	recs []toastRec
	subs listen.List[func()]
}

// stacks holds the default stack of each context until it is collected.
var stacks sync.Map // weak.Pointer[oneui.Context] -> *ToastModel

// ToastsOf returns the default stack of ctx, the context of a component
// (Base.Context). With a nil ctx, a component that is not mounted, it returns a
// stack nothing shows.
func ToastsOf(ctx *oneui.Context) *ToastModel {
	if ctx == nil {
		return &ToastModel{}
	}
	key := weak.Make(ctx)
	if m, ok := stacks.Load(key); ok {
		return m.(*ToastModel)
	}
	m, loaded := stacks.LoadOrStore(key, &ToastModel{})
	if !loaded {
		runtime.AddCleanup(ctx, func(k weak.Pointer[oneui.Context]) { stacks.Delete(k) }, key)
	}
	return m.(*ToastModel)
}

// Show adds a toast and returns its id.
func (m *ToastModel) Show(t Toast) int {
	m.mu.Lock()
	m.next++
	id := m.next
	m.recs = append(m.recs, toastRec{id, t})
	m.mu.Unlock()
	m.notify()
	return id
}

// Dismiss removes a toast. An unknown id does nothing.
func (m *ToastModel) Dismiss(id int) {
	m.mu.Lock()
	found := false
	for i, r := range m.recs {
		if r.id == id {
			m.recs = append(m.recs[:i:i], m.recs[i+1:]...)
			found = true
			break
		}
	}
	m.mu.Unlock()
	if found {
		m.notify()
	}
}

// Clear removes every toast.
func (m *ToastModel) Clear() {
	m.mu.Lock()
	had := len(m.recs) > 0
	m.recs = nil
	m.mu.Unlock()
	if had {
		m.notify()
	}
}

// OnChange calls fn after every change to the stack. The returned function
// removes the listener.
func (m *ToastModel) OnChange(fn func()) (remove func()) { return m.subs.Add(fn) }

func (m *ToastModel) notify() {
	for f := range m.subs.All() {
		f()
	}
}

// snapshot returns the toasts in order, oldest first.
func (m *ToastModel) snapshot() []toastRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]toastRec(nil), m.recs...)
}

func (m *ToastModel) find(id int) (toastRec, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.recs {
		if r.id == id {
			return r, true
		}
	}
	return toastRec{}, false
}

// ShowToast adds t to the stack of ctx (see [ToastsOf]) and returns its id.
func ShowToast(ctx *oneui.Context, t Toast) int { return ToastsOf(ctx).Show(t) }

// SuccessToast adds a success toast with the default duration.
func SuccessToast(ctx *oneui.Context, title string) int {
	return ShowToast(ctx, Toast{Title: title, Variant: ToastSuccess})
}

// ErrorToast adds an error toast with the default duration.
func ErrorToast(ctx *oneui.Context, title string) int {
	return ShowToast(ctx, Toast{Title: title, Variant: ToastError})
}

// DismissToast removes a toast from the stack of ctx.
func DismissToast(ctx *oneui.Context, id int) { ToastsOf(ctx).Dismiss(id) }
