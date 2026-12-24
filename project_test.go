package oneapp_test

import (
	"context"
	"testing"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/router"
)

func TestProjectIDAndWindowRouters(t *testing.T) {
	if _, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithProject([]byte(`{"name":"x"}`))); err == nil {
		t.Fatal("a project without an id was accepted")
	}
	r, err := router.New()
	if err != nil {
		t.Fatal(err)
	}
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithProject([]byte(`{"id":"org.example.notes"}`)), oneapp.WithRouter(r))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	second, err := app.NewWindow()
	if err != nil {
		t.Fatal(err)
	}
	if app.Windows()[0].Router() != r || second.Router() != nil {
		t.Fatal("a second window shares the main window's router")
	}
}
