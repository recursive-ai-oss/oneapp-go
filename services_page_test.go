package oneapp

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

func TestAssetsAnswerRelativeAddresses(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="24"/>`
	_, w, step := stepped(t, WithAssets(fstest.MapFS{"img/a.svg": {Data: []byte(svg)}}),
		WithHTML(`<img id=i src="img/a.svg" style="display:block">`))
	step()
	if r, ok := w.boundsOf("#i"); !ok || r.Width != 40 || r.Height != 24 {
		t.Fatalf("picture %+v %v", r, ok)
	}
}

func TestFramesFollowTheDocumentRule(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	for _, d := range []string{dir, outside} {
		if err := os.WriteFile(filepath.Join(d, "a.html"), []byte("<p>hi"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inside, out := fileURL(filepath.Join(dir, "a.html")), fileURL(filepath.Join(outside, "a.html"))
	shown := func(address string, rule func(DocumentRequest) DocumentAnswer) bool {
		opts := []Option{WithBaseURL(fileURL(dir) + "/"), WithHTML(`<iframe src="` + address + `"></iframe>`)}
		if rule != nil {
			opts = append(opts, WithDocumentRule(rule))
		}
		_, w, _ := stepped(t, opts...)
		el, _ := w.doc.Ref().Query("iframe")
		f := w.doc.Page().FrameDocument(w.doc.PageID(el.ID()))
		return f != nil
	}
	if !shown(inside, nil) || shown(out, nil) {
		t.Error("the usual rule reads the page's folder and nothing else")
	}
	if !shown(out, func(DocumentRequest) DocumentAnswer { return AllowDocument() }) {
		t.Error("an allowed file is read")
	}
	if shown(inside, func(DocumentRequest) DocumentAnswer { return RefuseDocument() }) {
		t.Error("a refused file is not read")
	}
}

func TestLinksAndVisitedLinks(t *testing.T) {
	app, w, step := stepped(t, WithVisitedLinks(true), WithOpenLinks(false),
		WithHTML(`<a id=a href="https://example.org/x" target="_blank">x</a>`))
	var got []LinkActivation
	changes := 0
	w.OnLinkActivated(func(l *LinkActivation) { got = append(got, *l); l.Handled = true })
	app.OnVisitedLinksChanged(func() { changes++ })
	el, _ := w.doc.Ref().Query("#a")
	w.doc.Page().Activate(w.doc.PageID(el.ID()))
	w.defaults()
	step()
	if len(got) != 1 || got[0].Target != "_blank" {
		t.Fatalf("links %+v", got)
	}
	if !app.LinkVisited("https://example.org/x") || changes != 1 {
		t.Fatal("a link the app took over is still a followed link")
	}
	if app.AddVisitedLink("relative/page") || !app.AddVisitedLink("https://example.org/y") {
		t.Fatal("only absolute addresses are kept")
	}
	app.ClearVisitedLinks()
	if len(app.VisitedLinks()) != 0 || changes != 3 || len(app.openedURLs()) != 0 {
		t.Fatal(app.VisitedLinks(), changes, app.openedURLs())
	}
}

func TestNotificationCallbacks(t *testing.T) {
	app, _, step := stepped(t, WithHTML("<p>"))
	var got []string
	app.OnNotificationActivated(func(id, action string) { got = append(got, id+" "+action) })
	n := Notification{ID: "n", Title: "T", Buttons: []NotificationAction{{Label: "Go", OnClick: func() { got = append(got, "go") }}}}
	var answers []error
	answer := func(err error) { answers = append(answers, err) }
	app.Notify(n, answer)
	if !app.standShell.ClickNotification("n", "button0") {
		t.Fatal("not shown")
	}
	for end := time.Now().Add(5 * time.Second); len(got) < 2 && time.Now().Before(end); step() {
		time.Sleep(time.Millisecond)
	}
	if !slices.Equal(got, []string{"go", "n button0"}) {
		t.Fatal(got)
	}
	app.Notify(n, answer)
	app.CloseNotification("n", answer)
	if len(answers) != 3 || errors.Join(answers...) != nil || len(app.standShell.Notifications()) != 0 {
		t.Fatal(answers, app.standShell.Notifications())
	}
}

func TestNotificationButtonIDs(t *testing.T) {
	b := []NotificationAction{{ID: "open"}, {}}
	if err := nameButtons(b); err != nil || b[0].ID != "open" || b[1].ID != "button1" {
		t.Fatal(b, err)
	}
	for _, bad := range [][]NotificationAction{{{ID: "default"}}, {{ID: "a"}, {ID: "a"}}, {{ID: "button1"}, {}}} {
		if nameButtons(bad) == nil {
			t.Error("accepted", bad)
		}
	}
}
