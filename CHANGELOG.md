# Changelog

## 1.0.0 (unreleased)

Native desktop applications for Linux (Wayland and X11), Windows and macOS, and
the same components in the browser, from HTML and CSS components written in Go.
Pure Go: no cgo, no web view.

- Components with generated, checked templates and scoped CSS, a component kit
  in the style of shadcn/ui, a router, localization, typed settings and undo.
- Windows, dialogs and overlays, drawn on the GPU or the CPU; menus, tray,
  notifications, file dialogs, global hotkeys, single instance, documents and
  URL schemes, secrets, location, speech, audio and video.
- Screen readers on all three desktops, input methods, spell checking.
- Printing and PDF export, a PDF viewer, a 2D canvas.
- The `oneapp` command: new project, live reload, headless tests, a
  development listener for tools, and packages (deb, AppImage, MSIX, app and
  DMG, web) with signed in-app updates.

The [documentation](docs/README.md) says what works on which system.
