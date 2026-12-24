package gallery

import "recursiveai.org/go/oneui"

// Themed is a root component that follows a light or dark choice.
type Themed struct {
	oneui.Base
	// Dark selects the dark tokens of the kit.
	Dark bool `oneui:"state"`
}
