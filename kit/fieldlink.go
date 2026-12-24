package kit

import (
	"runtime"
	"sync"
	"weak"

	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneui"
)

// A Field tells the control its For names that the value is wrong. The two are
// not parent and child as far as the component model goes, so they meet by
// context and element id.
type fieldLink struct {
	invalid bool
	subs    listen.List[func()]
}

type fieldKey struct {
	ctx weak.Pointer[oneui.Context]
	id  string
}

var fieldLinks sync.Map // fieldKey -> *fieldLink

// linkOf is the link of the element id in ctx, or nil when there can be none.
func linkOf(ctx *oneui.Context, id string) *fieldLink {
	if ctx == nil || id == "" {
		return nil
	}
	key := fieldKey{weak.Make(ctx), id}
	if l, ok := fieldLinks.Load(key); ok {
		return l.(*fieldLink)
	}
	l, loaded := fieldLinks.LoadOrStore(key, &fieldLink{})
	if !loaded {
		runtime.AddCleanup(ctx, func(k fieldKey) { fieldLinks.Delete(k) }, key)
	}
	return l.(*fieldLink)
}

func (l *fieldLink) set(invalid bool) {
	if l == nil || l.invalid == invalid {
		return
	}
	l.invalid = invalid
	for f := range l.subs.All() {
		f()
	}
}

// followField renders the control b again when the Field of its id changes.
func followField(b *oneui.Base, id string) {
	if l := linkOf(b.Context(), id); l != nil {
		b.AtDispose(l.subs.Add(b.InvalidateAll))
	}
}

// fieldInvalid reports whether the Field of the control's id says its value is wrong.
func fieldInvalid(b *oneui.Base, id string) bool {
	l := linkOf(b.Context(), id)
	return l != nil && l.invalid
}
