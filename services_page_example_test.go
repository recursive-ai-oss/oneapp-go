package oneapp_test

import (
	"embed"
	"log"
	"strings"

	"recursiveai.org/go/oneapp"
)

//go:embed testdata/assets
var pictures embed.FS

func ExampleWithAssets() {
	_ = oneapp.WithAssets(pictures)
}

func ExampleWithDocumentRule() {
	_ = oneapp.WithDocumentRule(func(r oneapp.DocumentRequest) oneapp.DocumentAnswer {
		if strings.HasSuffix(r.File, ".pdf") {
			return oneapp.AllowDocument()
		}
		return oneapp.DocumentAnswer{}
	})
}

func ExampleApp_Notify() {
	var app *oneapp.App
	send := func() {
		n := oneapp.Notification{ID: "build", Title: "Build finished",
			OnClick: func() { log.Print("show the log") },
			Buttons: []oneapp.NotificationAction{{ID: "open", Label: "Open", OnClick: func() { log.Print("open it") }}}}
		app.Notify(n, func(err error) {
			if err != nil {
				log.Print(err)
			}
		})
	}
	_ = send
}

// An app's own handling of a link, ahead of the system's.
func ExampleWindow_OnLinkActivated() {
	var w *oneapp.Window
	take := func() {
		w.OnLinkActivated(func(l *oneapp.LinkActivation) { l.Handled = l.Target == "_blank" })
	}
	_ = take
}

func ExampleApp_AddVisitedLink() {
	var app *oneapp.App
	restore := func(saved []string) {
		for _, address := range saved {
			app.AddVisitedLink(address)
		}
	}
	_ = restore
}
