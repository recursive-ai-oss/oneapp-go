package kit

import "recursiveai.org/go/oneui"

// AlertDialog is a [Dialog] for a question that needs an answer: role
// "alertdialog", no close button and no dismissal by the backdrop. Escape
// still closes it. Put the least destructive button first in the content so
// focus starts on it.
type AlertDialog struct {
	oneui.Base
	// Model is the *Overlay that holds the open state.
	Model *Overlay `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// LabelledBy and DescribedBy are element ids naming and describing it.
	LabelledBy  string `oneui:"param"`
	DescribedBy string `oneui:"param"`
	// MaxWidth is the panel's CSS max-width; the default is 512px.
	MaxWidth string `oneui:"param"`
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

func (a *AlertDialog) openChange(open bool) {
	if a.OnOpenChange != nil {
		a.OnOpenChange(open)
	}
}
