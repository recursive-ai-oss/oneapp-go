# Driving a running app

A development build listens for tools, so that they can read the page,
click, type and take pictures. It speaks MCP.

```sh
go tool oneapp run . --headless --detach
go tool oneapp click '#add'
go tool oneapp query '.note'
go tool oneapp capture --out page.png
go tool oneapp call quit
```

`oneapp mcp` bridges standard input and output for an MCP client. `apps` lists
running apps and `tools` the verbs with their arguments.

## Where it is, and is not

The listener exists only in builds with the tag `oneapp_debug`, which
`oneapp run` sets. Release builds hold no network code for it. It listens on a
Unix socket in a folder only you can open, or with `--tcp` on 127.0.0.1 with a
token. `oneapp.WithHarness` or `ONEAPP_HARNESS` set the address of your own
development build.

## Verbs

Run one with `go tool oneapp call <verb> '<json>'`.

| Verb | Arguments | Does |
|---|---|---|
| `query` | selector, limit, hovered | Elements matching a CSS selector |
| `page_text` | selector | The text of the page or of one element |
| `windows` |  | The app's windows |
| `status` |  | Backend, presenter, frames, accessibility, viewport |
| `click` | selector, index, x, y, button | Click an element or a point |
| `double_click` | selector, index, x, y, button | Double-click |
| `hover` | selector, index, x, y, button | Move the pointer there |
| `tap` | selector, index, x, y, button | A finger tap |
| `press` | keys, repeat | A key or chord |
| `type` | text, selector, index, clear | Type into the focused or selected field |
| `focus` | selector, index | Focus an element |
| `wheel` | selector, index, x, y, dx, dy, modifiers | Turn the wheel |
| `swipe` | selector, index, x, y, dx, dy, durationMs | Drag a finger |
| `wait` | selector, index, until, text, textContains, ms, timeoutMs | Run until a condition holds |
| `resize` | width, height, id | Resize a window |
| `close_window` | id | Close as the close button does |
| `keep_above` | value | Read or set keep-above |
| `gpu_simulate_loss` |  | Lose the graphics device |
| `update` | action | Read and drive the updater |
| `quit` |  | Quit the app |
| `capture` | source, selector, index, path, inline | A PNG of the window or an element |
| `menu_bar` | path, global_menu | Read and choose menu items |
| `native_dialog` | action, paths, index | Answer file dialogs (headless, macOS) |
| `notifications` | action, id, button | List and click notifications (headless) |
| `press_hotkey` | id | Fire a bound hotkey (headless, Windows, macOS) |
| `reload` | wait, since, timeoutMs | Live reload state |
| `layout` | selector, limit | Boxes and scroll sizes of elements |
| `computed_style` | selector, index, properties | Computed style of an element |
| `layout_check` | selector, includeScrolling, limit | Find overflow, overlap and off-window elements |
| `a11y` | selector, includeIgnored, maxDepth | The accessibility tree |
| `component` | path | The component tree and its state |
| `clipboard` | set, setHtml, setFiles, setImage | Read or set the clipboard |
| `touchpad` | selector, index, x, y, gesture, scale, cancel, durationMs | Pinch and other touchpad gestures |
| `pinch` | selector, index, x, y, startDistance, endDistance, durationMs | Two-finger pinch |
| `print` | action, cancel, paper, landscape, path | Print (headless keeps the PDF) |
| `appearance` | colorScheme, reducedMotion, reducedTransparency, forcedColors, contrast, textScale, pointer, hover, anyPointer, anyHover, accentColor, reset, appColorScheme, windowColorScheme | Read or override scheme, contrast, motion, text scale |
| `zoom` | zoom, step | Read or set zoom |
| `cursor` |  | The pointer shape |
| `compose` | preedit, commit, text | Input method composition |
| `pen` | selector, index, x, y, pressure, dx, dy | A pen stroke |
| `drag` | selector, index, x, y, toSelector, toIndex, toX, toY, steps | Drag with the left button |
| `window_state` | state, x, y, width, height, visible, center | Read or set window state and place |
| `displays` |  | The screens |
| `lifecycle` | state | Read or raise lifecycle changes |
| `autostart` | action | Login start (stand-ins) |
| `permission` | permission, status | Read or script a permission (stand-ins) |
| `export_pdf` | path, selector, page, margin, tagged, printStyles, title | Write the page or an element as PDF |
| `taskbar_status` | state, fraction, badge | Taskbar progress and badge |
| `element` | selector, index, action | Open or close a dialog or popover |
| `media` | selector, index, play, seek, volume, muted, rate, loop, pip | List and drive audio and video |
| `os_drop` | selector, index, x, y, files, text, html, urls, allowed, end | A drop from another program |
| `os_drag_out` | finish | The drag handed to the system |
| `memory` | collect | What the process holds |
| `document_open` | path | Deliver a file as the system would |
| `route` | action, url, id | Read or move the router |
| `url_open` | url | Deliver a link as the system would |
| `opened_urls` | clear | Addresses a headless app was asked to open |
| `opened_files` | clear | Files a headless app was asked to open |
| `secret_get` | service, account | Whether a secret is stored, never its value |
| `power` | simulate, source, idleThresholdSeconds, hold | Power and presence events |
| `speech` | speak, lang, voice, rate, pitch, volume, silent, cancel, pause, resume, voiceLimit, voiceLang, sinceUtterance, waitMs | Speak and list voices and events |
| `selection` | action, selector, index, text, occurrence | Read or set the text selection |
| `find` | query, step, close | Drive the find bar |
| `spelling` | selector, word, replace | Misspelled words and replacement |
| `edit_menu` | action, item | The edit menu and selection handles |
| `long_press` | selector, index, x, y, holdMs | Hold a finger |
| `autofill` |  | Fields described to autofill |
| `autofill_fill` | id, selector, index, text | Fill a described field |
| `fonts` | selector, index, text, family, lang | Which font draws each run |
