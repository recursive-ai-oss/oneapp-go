package docs_test

import (
	"context"
	"embed"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/docs/gallery"
	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneapp/locale"
	"recursiveai.org/go/oneapp/pdfembed"
	"recursiveai.org/go/oneapp/router"
	"recursiveai.org/go/oneapp/settings"
	"recursiveai.org/go/oneapp/undo"
	"recursiveai.org/go/oneapp/update"
	"recursiveai.org/go/oneplatform/location"
	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneplatform/power"
	"recursiveai.org/go/oneplatform/share"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/oneplatform/speech"
	"recursiveai.org/go/oneui"
)

type MainPage struct{ oneui.Base }

func newMainPage() oneui.Component { return &gallery.DropBox{} }

func Example_steps() {
	app, err := oneapp.New(
		oneapp.WithID("org.example.notes"),
		oneapp.WithTitle("Notes"),
		oneapp.WithRoot(newMainPage),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	// The main window exists now: set up what needs it here.
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func Example_goroutine() {
	var app *oneapp.App
	var show func(string)
	app.Go(func(ctx context.Context) (then func()) {
		text, err := os.ReadFile("report.txt") // off the UI goroutine
		return func() {                        // back on it
			if err != nil {
				show(err.Error())
				return
			}
			show(string(text))
		}
	})
}

func Example_windows() {
	var app *oneapp.App
	var settingsPage func() oneui.Component
	var unsaved bool
	w, err := app.NewWindow(
		oneapp.WithTitle("Settings"),
		oneapp.WithSize(480, 360),
		oneapp.WithMinSize(320, 240),
		oneapp.WithRoot(settingsPage),
		oneapp.WithRememberPlacement("settings"),
		oneapp.WithCloseRequested(func(*oneapp.Window) bool {
			return !unsaved // false keeps the window open
		}),
	)
	if err != nil {
		return
	}
	dialog, err := app.NewWindow(oneapp.WithDialogParent(w), oneapp.WithRoot(settingsPage))

	overlay, err := app.NewWindow(
		oneapp.WithOverlay(oneapp.OverlayOptions{
			Anchors:            oneapp.AnchorTop | oneapp.AnchorRight,
			Margin:             16,
			FallbackToToplevel: true,
		}),
		oneapp.WithSize(240, 80),
		oneapp.WithRoot(settingsPage),
	)
	_, _ = dialog, overlay
	if w.CanPlace() { // Wayland does not let a program move its windows
		_ = w.Center()
	}
	if w.CanKeepAbove() {
		_ = w.SetKeepAbove(true)
	}
	for _, d := range app.Displays() {
		log.Printf("display %v at %g×", d.Bounds, d.Scale)
	}
}

func Example_menu() {
	var app *oneapp.App
	var status func(string)
	err := app.Main().SetMenuBar([]menu.Menu{{
		Title: "&File",
		Items: []menu.Item{
			{ID: "new", Label: "&New", Shortcut: "Ctrl+N"},
			{Kind: menu.Separator},
			{ID: "quit", Label: "&Quit", Shortcut: "Ctrl+Q"},
		},
	}}, func(id string) {
		if id == "quit" {
			app.Quit()
		}
	})
	_ = err
	app.ShowTray(shell.TrayOptions{
		IconName: "document-new",
		Menu: []menu.Item{
			{ID: oneapp.TrayItemShow, Label: "Show"},
			{ID: oneapp.TrayItemQuit, Label: "Quit"},
		},
	}, nil, func(_ *shell.Tray, err error) {
		if err != nil {
			status("this desktop has no tray")
		}
	})
	app.Notify(oneapp.Notification{
		Title:   "Export finished",
		Body:    "report.pdf",
		Buttons: []oneapp.NotificationAction{{Label: "Open", OnClick: func() { app.OpenPath("report.pdf", nil) }}},
	}, func(err error) {
		if err != nil {
			status(err.Error())
		}
	})
	app.Main().ChooseFiles(oneapp.FileChoice{
		Title:    "Attach",
		Multiple: true,
		Filters:  []shell.FileFilter{{Name: "Pictures", Globs: []string{"*.png", "*.jpg"}}},
	}, func(paths []string) { // empty when dismissed
		for _, p := range paths {
			status(p)
		}
	})
}

func Example_services() {
	var app *oneapp.App
	var status func(string)
	app.SaveSecret("org.example.notes", "ada", []byte("token"), func(err error) {
		if err != nil {
			status(err.Error())
			return
		}
		app.Secret("org.example.notes", "ada", func(value []byte, err error) {
			if errors.Is(err, oneapp.ErrNoSecret) {
				status("sign in first")
			}
		})
	})
	if app.CanAutostart() {
		err := app.EnableAutostart("--hidden")
		if err != nil {
			status(err.Error())
		}
	}
	_ = app.Main().SetBadgeCount(3)
	_ = app.Main().SetTaskbarProgress(oneapp.ProgressNormal, 0.4)
	app.Share(share.Request{Text: "Read this", URL: "https://example.org"}, func(_ share.Status, err error) {
		if errors.Is(err, share.ErrUnavailable) {
			status("nothing here can share")
		}
	})
	app.Locate(location.Options{DesktopID: "org.example.notes"}, time.Minute, func(p location.Position, err error) {
		if err != nil {
			status(err.Error())
			return
		}
		log.Print(p.Latitude, p.Longitude)
	})
	if app.CanConfirmPresence() {
		app.ConfirmPresence("show the recovery key", func(err error) {
			if err == nil {
				status("it is you")
			}
		})
	}
}

func Example_power() {
	var app *oneapp.App
	var save func()
	app.OnPower(func(e power.Event) {
		if e.Kind == power.Suspending {
			save()
		}
	})
	app.Go(func(ctx context.Context) func() {
		release, err := app.Power().Inhibit(ctx, power.Sleep, "Exporting")
		if err != nil {
			return nil
		}
		defer release()
		// ... the long work ...
		return nil
	})
	app.OnLifecycle(func(s oneapp.LifecycleState) {
		if s == oneapp.SessionEnding {
			save()
		}
	})
}

func Example_speech() {
	var app *oneapp.App
	remove := app.OnSpeech(func(e speech.Event) {
		if e.Type == speech.End {
			log.Print("done")
		}
	})
	defer remove()
	app.Speech().Speak(speech.Utterance{Text: "Ready", Lang: "en-GB", Mute: true})
}

func Example_links() {
	var app *oneapp.App
	app.OnURLOpened(func(address string) {
		log.Print("asked to open ", address) // untrusted text: check it
	})
	app.OnLinkActivated(func(l *oneapp.LinkActivation) {
		if l.Kind == oneapp.LinkOther {
			l.Handled = true
			log.Print("route ", l.Href)
		}
	})
}

func Example_documents() {
	err := oneapp.Run(
		oneapp.WithID("org.example.notes"),
		oneapp.WithSingleInstance(true),
		oneapp.WithDocumentTypes(oneapp.DocumentType{
			Extension: ".note", MediaType: "application/x-note", Description: "Note",
		}),
		oneapp.WithDocumentHandler(func(app *oneapp.App, d oneapp.Document) {
			log.Print("open ", d.Path)
		}),
		oneapp.WithURLSchemes("notes"),
		oneapp.WithRoot(newMainPage),
	)
	_ = err
}

func Example_routes() {
	r, err := router.New(
		router.Route{Name: "home", Pattern: "/"},
		router.Route{Name: "note", Pattern: "/note/{id}"},
	)
	if err != nil {
		log.Fatal(err)
	}
	r.OnNavigate(func(c router.Change) {
		log.Print(c.Entry.Name, c.Entry.Params["id"])
	})
	if _, err := r.Push("/note/42"); err != nil {
		log.Print(err)
	}
	r.Back()
	err = oneapp.Run(oneapp.WithRouter(r), oneapp.WithRoot(newMainPage))
}

//
//go:embed gallery/*.html
var assets embed.FS

func Example_resources() {
	fetch := func(ctx context.Context, address string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, err
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, errors.New(res.Status)
		}
		return io.ReadAll(io.LimitReader(res.Body, 64<<20))
	}
	err := oneapp.Run(
		oneapp.WithAssets(assets), // relative addresses
		oneapp.WithFetcher(fetch), // http and https
		oneapp.WithRoot(newMainPage),
	)
	_ = err
}

type Prefs struct {
	Accent string
	Dark   bool
}

func Example_preferences() {
	s, err := settings.OpenApp("org.example.notes", Prefs{Accent: "blue"})
	if err != nil {
		log.Print(err) // the store holds the defaults and works
	}
	s.OnChange(func(p Prefs) { log.Print("accent ", p.Accent) })
	err = s.Update(func(p *Prefs) { p.Accent = "violet" })
}

func Example_history() {
	var w *oneapp.Window
	var title string
	h := w.UndoHistory() // Ctrl+Z and Ctrl+Shift+Z now run it
	err := h.Apply(undo.Value("Rename", title, "Draft 2", func(v string) { title = v }, ""))
	_ = err
}

//go:embed strings
var stringFiles embed.FS

func Example_languages() {
	var app *oneapp.App
	files, err := fs.Sub(stringFiles, "strings")
	if err != nil {
		log.Fatal(err)
	}
	catalog, err := locale.Load(files, "en") // files is the folder of the *.json files
	if err != nil {
		log.Fatal(err)
	}
	text := catalog.For("de-AT")
	log.Print(text.Text("greeting", "Ada"), text.Lang(), text.Dir())
	app.NotifyLanguageChanged() // after the app switched
}

func Example_appearance() {
	var app *oneapp.App
	var setDark func(bool)
	follow := func(s oneapp.SystemAppearance) { setDark(s.Scheme == oneapp.SchemeDark) }
	follow(app.SystemAppearance())
	app.OnSystemAppearance(follow)
	app.SetColorScheme(oneapp.SchemeDark)          // every window
	app.Main().SetColorScheme(oneapp.SchemeSystem) // one window: follow the desktop
}

func Example_printing() {
	ctx := context.Background()
	var w *oneapp.Window
	w.Print(func(r oneapp.PrintResult, err error) {
		switch {
		case errors.Is(err, shell.ErrCanceled):
		case err != nil:
			log.Print(err)
		default:
			log.Print(r.Pages, " pages")
		}
	})
	f, err := os.Create("report.pdf")
	if err != nil {
		return
	}
	defer f.Close()
	pages, err := w.PrintPDF(ctx, f, oneapp.PrintOptions{Paper: oneapp.PaperA4, Title: "Report"})
	_ = pages
}

func Example_viewer() {
	v, err := pdfembed.New(pdfembed.Options{})
	if err != nil {
		log.Fatal(err)
	}
	err = oneapp.Run(
		oneapp.WithHTML(`<embed src="report.pdf" type="application/pdf" style="width:100%;height:480px">`),
		oneapp.WithBaseURL("file:///home/ada/reports/"),
		oneapp.WithDocumentViewer(v),
	)
}

func Example_updates() {
	u, err := update.New() // address and key come from the build
	if err != nil && !errors.Is(err, update.ErrNotConfigured) {
		log.Print(err)
	}
	err = oneapp.Run(oneapp.WithUpdater(u), oneapp.WithRoot(newMainPage))
}

// Save is called by the page. It works in a window and in a browser.
func (p *MainPage) Save() {
	h := host.Of(p.Context())
	h.Notify(host.Notification{Title: "Saved"}, func(err error) {
		if err != nil {
			log.Print(err)
		}
	})
}

func Example_faults() {
	var app *oneapp.App
	app.OnFault(func(f *oneapp.Fault) {
		log.Printf("%v: %v\n%s", f.Source, f.Value, f.Stack)
	})
}
