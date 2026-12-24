# oneapp documentation

Native desktop applications, and the same components in the browser, from HTML
and CSS components written in Go. No cgo, no web view.

Start with [Getting started](getting-started.md).

## Writing the interface

| Page | What is in it |
|---|---|
| [Components](components.md) | State, services, what a component can ask of the window or page |
| [The component kit](kit.md) and [its reference](kit-reference.md) | Ready-made components |
| [Events, forms and drag and drop](events.md) | Handlers, form submission, drops, autofill, spelling |
| [Appearance](appearance.md) | Themes, dark mode, the desktop's preferences |
| [Navigation and links](navigation.md) | Screens, a back stack, followed links |
| [Localization](localization.md) | Translated strings, right to left |
| [Fonts and images](fonts-and-images.md) | Bundled and remote resources |
| [Canvas](canvas.md) | 2D drawing |
| [Audio, video and speech](media.md) | Media elements, text to speech |

## The app around it

| Page | What is in it |
|---|---|
| [Windows](windows.md) | Windows, dialogs, overlays, zoom, find, displays |
| [Menus, tray, notifications and dialogs](desktop.md) | The desktop's furniture |
| [System integration](integration.md) | Documents, links, single instance, login start, share, taskbar |
| [Device and power](device.md) | Location, proof of presence, sleep and battery |
| [Settings, data and networking](data.md) | Settings, secrets, undo, files, fetching |
| [PDF and printing](pdf.md) | Printing, PDF export, showing PDFs |
| [Embedding](embedding.md) | The document from Go, custom elements, captures |
| [Accessibility](accessibility.md) | Screen readers |
| [In the browser](browser.md) | Components as custom elements |

## Working and shipping

| Page | What is in it |
|---|---|
| [The oneapp command](tool.md) | New project, live reload, doctor |
| [Testing](testing.md) | Headless tests |
| [Driving a running app](harness.md) | The development listener and its verbs |
| [Crashes](crashes.md) | Panics and crash reports |
| [Packaging](packaging.md) | deb, AppImage, MSIX, DMG, web; signing |
| [Updates](updates.md) | Signed in-app updates |
| [Push messages](push.md) | Sending to phones from a server |

Below this library: the component language is
[oneui](https://pkg.go.dev/recursiveai.org/go/oneui), and windows, input,
the desktop shell and media at a lower level are
[oneplatform](https://pkg.go.dev/recursiveai.org/go/oneplatform).

## Platforms

| | Linux (Wayland, X11) | Windows | macOS | Browser |
|---|---|---|---|---|
| Windows and pages | yes | yes | yes | the page |
| Window position | X11 only | yes | yes | no |
| Menu bar | global menu only, else draw your own | yes | yes | no |
| Tray, hotkeys, file dialogs | where the desktop has the service | yes | yes | no |
| Notifications | yes | yes | from an app bundle | yes |
| Screen readers | AT-SPI | UI Automation | NSAccessibility | the browser's |
| Share sheet | no | yes | yes | where the browser has one |
| Location | GeoClue or portal | no | yes | yes |
| Proof of presence | no | no | Touch ID or password | WebAuthn |
| Video pictures | not yet | yes | yes | yes |
| Packages | deb, AppImage | MSIX | app, DMG, zip | static site |

Phones (Android, iOS): not in this release.
