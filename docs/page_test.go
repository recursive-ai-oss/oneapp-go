package docs_test

import (
	"context"
	"log"
	"os"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/kit/highlight"
	"recursiveai.org/go/oneapp/kit/markdown"
	"recursiveai.org/go/oneapp/push"
	"recursiveai.org/go/oneui/changeset"
)

func Example_page() {
	err := oneapp.Run(
		oneapp.WithHTML(`<button id="go">Go</button><p id="out"></p>`),
		oneapp.WithSetup(func(p oneapp.Page) {
			button, ok := p.Find("#go")
			if !ok {
				return
			}
			out, _ := p.Find("#out")
			p.On(button, "click", func(*changeset.Event) {
				_ = p.SetTextContent(out, "clicked")
			})
		}),
	)
	_ = err
}

func Example_capture() {
	var w *oneapp.Window
	stop := w.OnBeforeFrame(func() {
		// runs before each frame the window draws
	})
	defer stop()
	img, err := w.Capture(oneapp.CaptureAuto) // what the window shows
	_, _ = img, err
}

// players receives what components do with custom elements.
type players struct{}

func (players) SetProperty(n changeset.NodeID, tag, name string, v any) error {
	log.Print(tag, " ", name, " = ", v)
	return nil
}
func (players) AddListener(changeset.NodeID, string)    {}
func (players) RemoveListener(changeset.NodeID, string) {}
func (players) Created(changeset.NodeID, string)        {}
func (players) Removed(changeset.NodeID)                {}

var _ oneapp.ElementHook = players{}

func Example_text() {
	for _, t := range highlight.Tokenize("func main() {}", highlight.Go) {
		log.Print(t.Start, t.Length, t.Kind)
	}
	blocks := markdown.Render("# Title\n\n- one")
	_ = blocks
}

func Example_send() {
	ctx := context.Background()
	var deviceToken string
	p8, err := os.ReadFile("AuthKey.p8") // from your own secret store
	if err != nil {
		log.Fatal(err)
	}
	key, err := push.ParseAPNsKey(p8, "KEYID12345", "TEAMID1234")
	if err != nil {
		log.Fatal(err)
	}
	client, err := push.NewAPNs(key, "org.example.notes", push.Options{})
	if err != nil {
		log.Fatal(err)
	}
	res, err := client.Send(ctx, deviceToken, &push.Message{Title: "Hello", Body: "A new note"})
	if err != nil {
		log.Fatal(err) // misuse, a bad key or a cancelled context
	}
	if !res.Succeeded() {
		log.Print(res.Code, ": ", res.Advice())
	}
}
