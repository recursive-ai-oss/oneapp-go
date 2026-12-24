// Package oneapp builds native desktop applications from HTML and CSS
// components written in Go. The components come from oneui; the host lays
// them out and draws them into native windows, with no web view and no C
// compiler.
//
// # Starting a project
//
// The oneapp command writes a project that builds and runs:
//
//	go run recursiveai.org/go/oneapp/cmd/oneapp@latest new notes
//	cd notes
//	go run .
//
// Its component is a struct embedding oneui.Base (MainPage.go) with a template
// (MainPage.html) and a stylesheet (MainPage.css) of the same name. `go
// generate ./...` compiles them to Go and checks every binding; run it after
// changing them or adding a component. Package kit has ready-made components
// (buttons, inputs, dialogs, tables) for templates to use.
//
// While working, `go tool oneapp run .` starts a development build that
// applies saved templates and stylesheets to the open windows and that the
// other commands (click, query, capture) can drive. See `go tool oneapp help`.
//
// # The app
//
// [Run] is the whole program for most apps: it opens the main window, runs
// until the last window closes and returns. [New], [App.Start] and [App.Run]
// do the same in steps, for an app that sets something up in between. An
// [Option] configures the app; a [WindowOption] configures a window, and given
// to [New] it configures the main one.
//
// # One goroutine for the UI
//
// Components, their handlers and the App's and Window's methods run on the UI
// goroutine, one call at a time, so component state needs no locks. A goroutine
// of the app's own hands its result back with [App.Post], which is safe from
// anywhere and runs a function on the UI goroutine. Never wait on the UI
// goroutine for work that takes time: the window neither paints nor answers
// until the handler returns.
//
// # What a component can ask for
//
// A component uses package host, not this one, for what lies outside its
// template, so that it also builds for the browser (package browser):
// notifications, the clipboard, opening addresses, sharing, another window.
//
//	func (p *MainPage) Save() {
//		h := host.Of(p.Context())
//		h.Notify(host.Notification{Title: "Saved"}, func(err error) {
//			if err != nil {
//				p.SetStatus(err.Error())
//			}
//		})
//	}
//
// # Menus, the tray and notifications
//
// The menu bar, a popup menu and the tray icon's menu take the same items
// (package menu of oneplatform), and each choice arrives as the item's ID on
// the UI goroutine. What needs a window is set up between [App.Start] and
// [App.Run]:
//
//	page := &MainPage{}
//	app, err := oneapp.New(oneapp.WithProject(project),
//		oneapp.WithRoot(func() oneui.Component { return page }))
//	// ... check err, then:
//	err = app.Start(context.Background())
//	// ... check err, then:
//	err = app.Main().SetMenuBar([]menu.Menu{{Title: "&File", Items: []menu.Item{
//		{ID: "new", Label: "&New", Shortcut: "Ctrl+N"},
//	}}}, func(id string) { page.SetStatus("chose " + id) })
//	app.ShowTray(shell.TrayOptions{IconName: "document-new", Menu: []menu.Item{
//		{ID: oneapp.TrayItemShow, Label: "Show"},
//		{ID: oneapp.TrayItemQuit, Label: "Quit"},
//	}}, nil, func(_ *shell.Tray, err error) {
//		if err != nil {
//			log.Print(err) // this desktop has no tray
//		}
//	})
//	err = app.Run(context.Background())
//
// An app with a tray icon keeps running when its last window closes. Linux
// shows a menu bar only on desktops with a global menu; ask
// [Window.MenuBarShown] and draw one in the page while it is false.
// [Window.ShowMenu] opens a popup menu, for a context menu say. A window
// answers [MenuItemUndo] and [MenuItemRedo] itself ([Window.UndoMenuItems]),
// and the app answers [TrayItemShow] and [TrayItemQuit].
//
// A notification from a component goes through its host, as above. From the
// app, [App.Notify] adds buttons, each with its own OnClick.
//
// # A second window
//
// A component opens one through its host; a window has its own component and
// state:
//
//	host.Of(p.Context()).OpenWindow(host.Window{
//		Title: "Settings", Width: 480, Height: 360,
//		Root: func() oneui.Component { return &SettingsPage{} },
//	})
//
// The app itself uses [App.NewWindow], which returns the [Window] and takes
// every window option.
//
// # Testing
//
// Package oneapptest drives the app from an ordinary Go test, with no window
// system:
//
//	app := oneapptest.New(t, func() oneui.Component { return &MainPage{} })
//	app.Click("#count")
//	if got := app.Text("#count"); got != "Clicked 1 times" {
//		t.Error(got)
//	}
//
// # Shipping
//
// oneapp.json names the application: its id (which [WithProject] reads), name
// and version. `go tool oneapp install .` adds it to the system's launcher and
// `go tool oneapp package .` makes the installers and packages.
package oneapp
