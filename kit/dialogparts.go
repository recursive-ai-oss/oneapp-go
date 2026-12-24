package kit

import "recursiveai.org/go/oneui"

// DialogHeader stacks a title and a description at the top of a dialog.
type DialogHeader struct{ oneui.Base }

// DialogFooter lines the dialog's buttons up at the end.
type DialogFooter struct{ oneui.Base }

// DialogTitle is a dialog's heading. Give it the dialog's ID and the dialog's
// LabelledBy the same ID plus "-title" to name the dialog by it.
type DialogTitle struct {
	oneui.Base
	// DialogID is the id of the dialog this names; the heading's id is
	// DialogID + "-title". Empty leaves the heading without an id.
	DialogID string `oneui:"param"`
}

// titleID is the heading's element id.
func (t *DialogTitle) titleID() string {
	if t.DialogID == "" {
		return ""
	}
	return t.DialogID + "-title"
}

// DialogDescription is a dialog's explanatory text; its id is DialogID +
// "-description".
type DialogDescription struct {
	oneui.Base
	// DialogID is the id of the dialog this describes.
	DialogID string `oneui:"param"`
}

// descID is the paragraph's element id.
func (t *DialogDescription) descID() string {
	if t.DialogID == "" {
		return ""
	}
	return t.DialogID + "-description"
}
