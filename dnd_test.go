package oneapp

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/onerender"
)

const dndHTML = `<body style="margin:0">
<div id="zone" style="height:50px">zone</div>
<a id="link" href="https://example.org/a" style="display:block;height:50px">link</a>
<div id="src" draggable="true" style="height:50px">drag</div></body>`

func dndWindow(t *testing.T) (*App, *Window, *[]string) {
	t.Helper()
	app, err := New(WithHeadless(true), WithID("org.example.dnd"), WithSize(300, 200), WithHTML(dndHTML))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	app.settle()
	w := app.Main()
	log := &[]string{}
	p := w.doc.Page()
	for _, typ := range []string{"dragenter", "dragover", "dragleave", "drop", "dragstart", "dragend"} {
		p.AddEventListener(onerender.NodeWindow, typ, func(e *onerender.Event) {
			switch e.Type {
			case "dragstart":
				if p.Tag(e.Target) == "div" {
					e.DataTransfer.SetData("text/plain", "carried")
					e.DataTransfer.SetData("text/uri-list", "# c\r\nfile:///tmp/a%20b\r\nhttps://example.org/x")
					e.DataTransfer.SetData("application/x-note", "n")
					e.DataTransfer.SetEffectAllowed("copyLink")
				}
				*log = append(*log, "dragstart")
			case "dragover":
				e.PreventDefault()
			case "dragend":
				*log = append(*log, "dragend "+e.DataTransfer.DropEffect())
			case "drop":
				e.PreventDefault()
				var files []string
				for _, f := range e.DataTransfer.Files() {
					files = append(files, f.Name+"="+string(f.Data))
				}
				*log = append(*log, "drop "+strings.Join(e.DataTransfer.Types(), ",")+" "+strings.Join(files, ",")+
					" "+e.DataTransfer.Data("text/plain")+" "+strings.Join(w.doc.DroppedPaths(), ","))
			default:
				*log = append(*log, e.Type)
			}
		}, onerender.ListenerOptions{})
	}
	return app, w, log
}

func TestDropFromAnotherProgram(t *testing.T) {
	app, w, log := dndWindow(t)
	file := filepath.Join(t.TempDir(), "n.txt")
	if err := os.WriteFile(file, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := w.injector()
	if !j.DragEnter(w.plat, oneplatform.DragData{Files: []string{file}, Text: "a name"}, event.DragCopy|event.DragMove, 10, 10) {
		t.Fatal("the window takes no drags")
	}
	app.settle()
	j.Drop(w.plat, 10, 10)
	app.settle()
	got := strings.Join(*log, "|")
	// A drag of files carries no text, and its files are read at the drop.
	want := "drop Files n.txt=body  " + file
	if !strings.HasPrefix(got, "dragenter|") || !strings.HasSuffix(got, want) {
		t.Fatalf("%q, want ...%q", got, want)
	}
	if a, ok := j.DropResult(w.plat); !ok || a != event.DragCopy {
		t.Fatal(a, ok)
	}

	if err := w.SetAcceptDrops(false); err != nil {
		t.Fatal(err)
	}
	if j.DragEnter(w.plat, oneplatform.DragData{Text: "x"}, event.DragCopy, 10, 10) || !w.CanAcceptDrops() {
		t.Fatal("drops are off, and can still be turned on")
	}
}

func TestDragOutOfThePage(t *testing.T) {
	for _, c := range []struct {
		name    string
		y       float32
		data    string // the text the system gets
		allowed event.DragAction
	}{
		{"element", 125, "carried", event.DragCopy | event.DragLink},
		{"link", 75, "https://example.org/a", event.DragCopy | event.DragMove | event.DragLink},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, w, log := dndWindow(t)
			j := w.injector()
			j.PointerMove(w.plat, 10, c.y)
			j.PointerButton(w.plat, event.ButtonLeft, true)
			j.PointerMove(w.plat, 30, c.y)
			app.settle()
			if _, _, ok := j.StartedDrag(w.plat); ok {
				t.Fatal("handed over inside the window")
			}
			j.PointerMove(w.plat, -20, c.y)
			app.settle()
			data, allowed, ok := j.StartedDrag(w.plat)
			if !ok || allowed != c.allowed || string(data["text/plain;charset=utf-8"]) != c.data {
				t.Fatal(ok, allowed, data)
			}
			if c.name == "element" {
				file := "file:///tmp/a%20b"
				if runtime.GOOS == "windows" {
					// A file without a drive is on the current one.
					abs, err := filepath.Abs("/tmp/a b")
					if err != nil {
						t.Fatal(err)
					}
					file = fileURL(abs)
				}
				if got := string(data["text/uri-list"]); got != file+"\r\nhttps://example.org/x\r\n" || string(data["application/x-note"]) != "n" {
					t.Fatalf("%q %q", got, data["application/x-note"])
				}
			}
			// The picture is the element, held where it was taken.
			if img, at := w.dragPicture(); img == nil || img.Bounds().Dy() != 50 || at != image.Pt(10, 25) {
				t.Fatal(img, at)
			}
			// Brought back over its own window, the drag shows its own data
			// without asking the system for it.
			j.DragEnter(w.plat, oneplatform.DragData{Text: "from the system"}, allowed, 10, 10)
			j.Drop(w.plat, 10, 10)
			app.settle()
			if got := strings.Join(*log, "|"); !strings.Contains(got, " "+c.data+" ") {
				t.Fatalf("%q", got)
			}
			j.PointerButton(w.plat, event.ButtonLeft, false)
			if !j.CompleteDrag(w.plat, event.DragCopy) {
				t.Fatal("no drag to end")
			}
			app.settle()
			if got := (*log)[len(*log)-1]; got != "dragend copy" {
				t.Fatal(got)
			}
		})
	}
}

// macOS answers the source from inside the drop, giving the app only the turn
// it gets while a menu is open: that turn must finish the drop.
func TestDropIsFinishedInAMenuTurn(t *testing.T) {
	app, w, _ := dndWindow(t)
	j := w.injector()
	if !j.DragEnter(w.plat, oneplatform.DragData{Text: "x"}, event.DragMove, 10, 10) {
		t.Fatal("the window takes no drags")
	}
	app.settle()
	j.Drop(w.plat, 10, 10)
	app.turnInMenu()
	if a, ok := j.DropResult(w.plat); !ok || a != event.DragMove {
		t.Fatal(a, ok)
	}
}
