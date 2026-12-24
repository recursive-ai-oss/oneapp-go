# Appearance

A page follows the desktop: CSS `prefers-color-scheme`,
`prefers-reduced-motion` and contrast media queries answer as the desktop does,
and text grows with the desktop's text size (`WithFollowTextScale`).

## The kit's theme

The kit's `Theme` does not follow the scheme by itself. Give it a `Dark`
binding:

```go
package gallery

import "recursiveai.org/go/oneui"

// Themed is a root component that follows a light or dark choice.
type Themed struct {
    oneui.Base
    // Dark selects the dark tokens of the kit.
    Dark bool `oneui:"state"`
}
```

```html
<Theme Dark="{Dark}">
  <Card><CardContent>Hello</CardContent></Card>
</Theme>
```

and set it from the desktop:

```go
follow := func(s oneapp.SystemAppearance) { setDark(s.Scheme == oneapp.SchemeDark) }
follow(app.SystemAppearance())
app.OnSystemAppearance(follow)
```

## Fixing light or dark

```go
app.SetColorScheme(oneapp.SchemeDark)          // every window
app.Main().SetColorScheme(oneapp.SchemeSystem) // one window: follow the desktop
```

`oneapp.WithColorScheme` does the same from the start.

## Window looks

`WithTransparent` lets the desktop show through where the page paints no
background; `WithDecorations(oneapp.DecorationsNone)` removes the frame, and an
element styled `app-region: drag` then moves the window. `WithFormTheme` picks
the look of controls you have not styled, `WithScrollbars` the scrollbars.
