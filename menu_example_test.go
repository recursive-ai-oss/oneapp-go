package oneapp_test

import (
	"context"
	"fmt"
	"log"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/oneui/changeset"
)

func started() *oneapp.App {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.notes"))
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	return app
}

func ExampleWindow_SetMenuBar() {
	app := started()
	defer app.Close()
	w := app.Main()
	err := w.SetMenuBar([]menu.Menu{
		{Title: "&File", Items: []menu.Item{
			{ID: "new", Label: "&New", Shortcut: "Ctrl+N"},
			{Kind: menu.Separator},
			{ID: "quit", Label: "&Quit", Shortcut: "Ctrl+Q"},
		}},
		{Title: "&Edit", Items: w.UndoMenuItems()},
	}, func(id string) {
		if id == "quit" {
			app.Quit()
		}
	})
	fmt.Println(err, len(w.MenuBar()))
	// Output: <nil> 2
}

// A context menu, under the point the person pressed.
func ExampleWindow_ShowMenu() {
	app := started()
	defer app.Close()
	m, err := app.Main().ShowMenu([]menu.Item{
		{ID: "wrap", Label: "Wrap lines", Kind: menu.Check, Checked: true},
		{Label: "Share", Children: []menu.Item{{ID: "mail", Label: "Mail"}}},
	}, changeset.Rect{X: 40, Y: 60}, func(id string) { fmt.Println("chose", id) })
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.Open())
	m.Close()
	fmt.Println(m.Open())
	// Output:
	// true
	// false
}

// A tray icon keeps the app running without a window.
func ExampleApp_ShowTray() {
	app := started()
	defer app.Close()
	app.ShowTray(shell.TrayOptions{IconName: "mail-unread", Menu: []menu.Item{
		{ID: "check", Label: "Check now"},
		{Kind: menu.Separator},
		{ID: oneapp.TrayItemShow, Label: "Show"},
		{ID: oneapp.TrayItemQuit, Label: "Quit"},
	}}, func(id string) {
		// Only the app's own items arrive here.
		fmt.Println("chose", id)
	}, func(_ *shell.Tray, err error) {
		fmt.Println("tray:", err)
	})
	// Output: tray: <nil>
}
