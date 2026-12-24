package kit

import "recursiveai.org/go/oneui"

// Label is a form label. Clicking it activates the control whose id For names.
type Label struct {
	oneui.Base
	// For is the id of the control the label names.
	For string `oneui:"param"`
}
