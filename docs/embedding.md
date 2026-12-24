# Embedding

Most apps only write components. These are for code that works on the document
itself.

## The page from Go

```go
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
```

`Window.Page` gives the same `Page`: find elements, listen, change them, open
dialogs and popovers, and get a [canvas](canvas.md). Use it on the UI
goroutine. `WithHTML` shows a page with no components.

## Frames and captures

```go
stop := w.OnBeforeFrame(func() {
    // runs before each frame the window draws
})
defer stop()
img, err := w.Capture(oneapp.CaptureAuto) // what the window shows
```

`Window.Invalidate` draws again after something outside the page changed.

## Custom elements

A window cannot run custom elements. An `ElementHook` is told what components
do with them, and may supply typed proxies (`oneui.ElementProxyHost`):

```go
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
```

Pass it with `oneapp.WithElementHook`. `Page.RaiseEvent` raises the element's
own events. In a browser the page's own element does all this.
