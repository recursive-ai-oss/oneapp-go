package oneapp_test

import (
	"fmt"

	"recursiveai.org/go/oneapp"
)

// A menu command of an app's own that searches the page for a word.
func ExampleWindow_SetFindQuery() {
	var w *oneapp.Window // the window the command came from
	search := func() {
		w.SetFindQuery("invoice")
		w.FindNext()
		fmt.Println(w.Find().Count, "matches")
		w.CloseFind()
	}
	_ = search
}

func ExampleWindow_SelectedText() {
	var w *oneapp.Window
	quote := func() string { return "> " + w.SelectedText() }
	_ = quote
}

// Pages that show their own translated text listen for languagechange at the
// window.
func ExampleApp_NotifyLanguageChanged() {
	var app *oneapp.App
	switched := func() { app.NotifyLanguageChanged() }
	_ = switched
}
