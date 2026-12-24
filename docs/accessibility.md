# Accessibility

A window serves its page to screen readers: AT-SPI on Linux, UI Automation on
Windows, NSAccessibility on macOS. In a browser the browser does it.

There is nothing to turn on: write HTML as you would for the web. Use real
buttons, label every control (`label`, `aria-label`, the kit's `Label`
parameter), keep the focus order sensible and use ARIA where HTML has no
element for what you built. The kit's components do this already.

- All the text of a page is read, and can be moved through by character, word
  and line. Text a style sheet hides is left out.
- Screen readers are told what changes: states, names, values, typed text,
  selection and focus. `aria-activedescendant` is followed.
- They can act: press, set a value or a text, move the caret, scroll an element
  into view.
- A modal dialog hides the page behind it. Dialog, popup and overlay windows
  have their own trees.

`WithAccessibility` chooses the mode: `AccessibilityAuto` (the default) serves
when the session has an accessibility service, `AccessibilityOn` fails without
one, `AccessibilityOff` never connects. The tree is built only while assistive
technology asks for it. `App.Accessibility` reports the state
and why.

## Checking

The development build's `a11y` [verb](harness.md) returns the tree a screen
reader sees, and `layout_check` finds text that overflows. Zoom, the desktop's
text size and the high-contrast and reduced-motion preferences are honoured by
the page; see [Appearance](appearance.md). Test with a screen reader too.
