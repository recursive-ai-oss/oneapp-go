package kit

import "recursiveai.org/go/oneui"

// Theme is the root of a themed subtree. It declares the design tokens as CSS
// custom properties (light, or dark when Dark is set), paints the background
// and sets the base text style. An app re-themes by overriding tokens on an
// element inside the Theme: custom properties inherit.
type Theme struct {
	oneui.Base
	// Dark selects the dark token set. It alone decides how the subtree looks:
	// the tokens do not follow the app's colour scheme, so an app that should
	// follow it sets Dark from it.
	Dark bool `oneui:"param"`
}
