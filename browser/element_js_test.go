//go:build js && wasm

package browser_test

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/browser"
	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

var (
	doc    = js.Global().Get("document")
	nextID int
)

// newTag returns a tag no earlier test used: custom elements cannot be undefined.
func newTag() string {
	nextID++
	return "x-test-" + string(rune('a'+nextID/26)) + string(rune('a'+nextID%26))
}

type stats struct{ created int }

func defineButton(t testing.TB, tag string, st *stats, opts ...browser.Option) {
	t.Helper()
	opts = append(opts, browser.StringParam("variant", func(b *kit.Button, v string) { b.SetVariant(kit.ButtonVariant(v)) }))
	err := browser.Define(tag, func(h *browser.ElementHost) oneui.Component {
		st.created++
		return &kit.Button{}
	}, opts...)
	if err != nil {
		t.Fatal(err)
	}
}

// retire removes el and lets the page run the unmount that follows a disconnect, so no callback
// reaches the program after the test has ended.
func retire(el js.Value) {
	el.Call("remove")
	time.Sleep(20 * time.Millisecond)
}

func class(el js.Value, shadow bool) string {
	root := el
	if shadow {
		root = el.Get("shadowRoot")
	}
	b := root.Call("querySelector", "button")
	if b.IsNull() {
		return ""
	}
	return b.Get("className").String()
}

func TestElementLifecycle(t *testing.T) {
	var st stats
	tag := newTag()
	defineButton(t, tag, &st)
	el := doc.Call("createElement", tag)
	el.Call("setAttribute", "variant", "outline")
	doc.Get("body").Call("appendChild", el)
	// The first commit is applied before the connection returns.
	if got := class(el, true); got != "btn variant-outline size-default" {
		t.Fatalf("class after connect = %q", got)
	}
	el.Set("variant", "ghost")
	if got := class(el, true); got != "btn variant-ghost size-default" {
		t.Fatalf("class after property = %q", got)
	}
	el.Call("removeAttribute", "variant")
	if got := class(el, true); got != "btn variant-default size-default" {
		t.Fatalf("class after removal = %q", got)
	}

	// A move within the document keeps the component.
	doc.Get("body").Call("appendChild", el)
	time.Sleep(20 * time.Millisecond)
	if st.created != 1 || class(el, true) == "" {
		t.Fatalf("a move rebuilt the component: created %d", st.created)
	}
	// Leaving the document disposes it; attaching again builds a new one.
	el.Call("remove")
	time.Sleep(20 * time.Millisecond)
	if n := el.Get("shadowRoot").Get("childNodes").Get("length").Int(); n != 0 {
		t.Fatalf("shadow root still has %d nodes", n)
	}
	doc.Get("body").Call("appendChild", el)
	if st.created != 2 || class(el, true) == "" {
		t.Fatalf("created %d after reattach", st.created)
	}
	el.Call("remove")
}

func TestElementLightDOMAndSharedSheets(t *testing.T) {
	var st stats
	light, shadow := newTag(), newTag()
	defineButton(t, light, &st, browser.WithShadowDOM(false))
	defineButton(t, shadow, &st)
	l := doc.Call("createElement", light)
	doc.Get("body").Call("appendChild", l)
	if !l.Get("shadowRoot").IsNull() || class(l, false) == "" {
		t.Fatal("a light-DOM element must render into itself")
	}
	a, b := doc.Call("createElement", shadow), doc.Call("createElement", shadow)
	doc.Get("body").Call("appendChild", a)
	doc.Get("body").Call("appendChild", b)
	sa, sb := a.Get("shadowRoot").Get("adoptedStyleSheets"), b.Get("shadowRoot").Get("adoptedStyleSheets")
	if sa.Length() < 2 || sa.Length() != sb.Length() {
		t.Fatalf("sheets: %d and %d", sa.Length(), sb.Length())
	}
	for i := 0; i < sa.Length(); i++ {
		if !sa.Index(i).Equal(sb.Index(i)) {
			t.Fatalf("sheet %d is not shared between instances", i)
		}
	}
	if a.Get("shadowRoot").Call("querySelectorAll", "style").Length() != 0 {
		t.Fatal("a shadow root must not hold style elements")
	}
	for _, e := range []js.Value{l, a, b} {
		retire(e)
	}
}

func TestDefineErrors(t *testing.T) {
	create := func(*browser.ElementHost) oneui.Component { return &kit.Button{} }
	for _, c := range []struct {
		tag  string
		fn   func(*browser.ElementHost) oneui.Component
		want error
	}{
		{"nohyphen", create, browser.ErrInvalidTag},
		{"Kit-Upper", create, browser.ErrInvalidTag},
		{newTag(), nil, browser.ErrNilFunc},
	} {
		if err := browser.Define(c.tag, c.fn); !errors.Is(err, c.want) {
			t.Errorf("Define(%q) = %v, want %v", c.tag, err, c.want)
		}
	}
	tag := newTag()
	if err := browser.Define(tag, create); err != nil {
		t.Fatal(err)
	}
	if err := browser.Define(tag, create); !errors.Is(err, browser.ErrDefined) {
		t.Errorf("second Define = %v", err)
	}
	if err := browser.Define(newTag(), create, browser.StringParam("Bad Name", func(*kit.Button, string) {})); !errors.Is(err, browser.ErrInvalidParam) {
		t.Errorf("bad parameter = %v", err)
	}
}

func TestEmitAndCommits(t *testing.T) {
	tag := newTag()
	var host *browser.ElementHost
	var commits []browser.Commit
	err := browser.Define(tag, func(h *browser.ElementHost) oneui.Component {
		host = h
		return &kit.Button{}
	}, browser.WithOnCommit(func(c browser.Commit) { commits = append(commits, c) }))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	listener := js.FuncOf(func(_ js.Value, a []js.Value) any {
		ev := a[0]
		got = append(got, ev.Get("type").String()+"|"+js.Global().Call("String", ev.Get("detail")).String()+"|"+fmt.Sprint(ev.Get("bubbles").Bool())+"|"+fmt.Sprint(ev.Get("composed").Bool()))
		return nil
	})
	defer listener.Release()
	doc.Call("addEventListener", "ping", listener)
	doc.Call("addEventListener", "titled", listener)
	el := doc.Call("createElement", tag)
	doc.Get("body").Call("appendChild", el)
	host.Emit("ping", "plain")
	if err := host.EmitJSON("ping", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if err := host.EmitJSON("titled", map[string]string{"title": "T"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"ping|plain|true|true", "ping|[object Object]|true|true", "titled|[object Object]|true|true"}
	if len(got) != len(want) {
		t.Fatalf("events %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %q, want %q", i, got[i], want[i])
		}
	}
	if len(commits) == 0 || commits[0].Sequence != 1 || commits[0].Ops == 0 || commits[0].Bytes == 0 || commits[0].Host != host.ID() {
		t.Errorf("commits %+v", commits)
	}
	el.Call("remove")
	time.Sleep(20 * time.Millisecond)
	host.Emit("ping", "after")
	if err := host.EmitJSON("ping", 1); !errors.Is(err, browser.ErrDisposed) || len(got) != len(want) {
		t.Errorf("an unmounted host raised an event: %v, %v", err, got)
	}
}

func TestPageFetcher(t *testing.T) {
	res, err := browser.Send(context.Background(), &browser.Request{URL: `data:application/json,{"a":1}`})
	if err != nil || res.Status != 200 || res.Body != `{"a":1}` {
		t.Fatalf("%+v, %v", res, err)
	}
	m, err := browser.GetJSON[map[string]int](context.Background(), `data:application/json,{"a":1}`)
	if err != nil || m["a"] != 1 {
		t.Fatalf("%v, %v", m, err)
	}
	_, err = browser.Send(context.Background(), &browser.Request{URL: "http://127.0.0.1:1/unreachable"})
	var fe *browser.FetchError
	if !errors.As(err, &fe) || fe.Response != nil {
		t.Fatalf("a refused connection: %v", err)
	}
}

// BenchmarkMountCalendar connects an element (without the cost of unmounting it) whose component is a month grid:
// about 40 buttons, built and applied as one change set.
func BenchmarkMountCalendar(b *testing.B) {
	tag := newTag()
	if err := browser.Define(tag, func(*browser.ElementHost) oneui.Component { return &kit.Calendar{Bordered: true} }); err != nil {
		b.Fatal(err)
	}
	body := doc.Get("body")
	check := doc.Call("createElement", tag)
	body.Call("appendChild", check)
	if n := check.Get("shadowRoot").Call("querySelectorAll", "button").Length(); n < 28 {
		b.Fatalf("only %d buttons", n)
	}
	check.Call("remove")
	time.Sleep(10 * time.Millisecond)
	// Elements stay connected while the loop runs: unmounting waits for a microtask, which a loop that
	// never yields to the page would starve. They go together once it has finished.
	holder := doc.Call("createElement", "div")
	body.Call("appendChild", holder)
	b.ReportAllocs()
	for b.Loop() {
		holder.Call("appendChild", doc.Call("createElement", tag))
	}
	holder.Call("remove")
	time.Sleep(100 * time.Millisecond)
}

// BenchmarkUpdateCalendar pages a mounted calendar to the next month: every day
// button changes its text and attributes in one change set.
func BenchmarkUpdateCalendar(b *testing.B) {
	tag := newTag()
	model := kit.NewCalendarModel()
	if err := browser.Define(tag, func(*browser.ElementHost) oneui.Component {
		return &kit.Calendar{Bordered: true, Model: model}
	}); err != nil {
		b.Fatal(err)
	}
	el := doc.Call("createElement", tag)
	doc.Get("body").Call("appendChild", el)
	defer retire(el)
	before := el.Get("shadowRoot").Get("textContent").String()
	next := func() { model.SetMonth(model.Month().AddDate(0, 1, 0)) }
	next()
	if el.Get("shadowRoot").Get("textContent").String() == before {
		b.Fatal("paging did not change the grid")
	}
	b.ReportAllocs()
	for b.Loop() {
		next()
	}
}

// BenchmarkSetAttribute changes a parameter through the element's attribute:
// the path from the page into the component, one small change set back.
func BenchmarkSetAttribute(b *testing.B) {
	var st stats
	tag := newTag()
	defineButton(b, tag, &st)
	el := doc.Call("createElement", tag)
	doc.Get("body").Call("appendChild", el)
	defer retire(el)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		el.Call("setAttribute", "variant", []string{"outline", "ghost"}[i&1])
		i++
	}
	if class(el, true) == "" {
		b.Fatal("button gone")
	}
}

// playerProxy is the typed view of <x-player> that a template would name.
type playerProxy struct {
	TimeChanged oneui.Signal[string]
}

// playerHost is a hand-written component of the shape `oneui generate` writes
// for a template with <x-player ref="{Player}" on:time-changed="OnTime"> and
// typed properties.
type playerHost struct {
	oneui.Base
	el     oneui.NodeID
	proxy  *playerProxy
	times  []string
	unsub  func()
	reason error
}

func (c *playerHost) Build(parent, before oneui.NodeID) {
	ctx := c.Context()
	c.el = ctx.CreateElement("x-player")
	ctx.SetPropertyText(c.el, "src", "null")
	ctx.SetPropertyBool(c.el, "muted", false)
	ctx.SetPropertyNumber(c.el, "volume", 0.25)
	ctx.SetPropertyNull(c.el, "poster")
	ctx.Insert(parent, c.el, before)
	c.Adopt(c.el)
}

func (c *playerHost) Update(uint64) {}

func (c *playerHost) OnMounted() {
	// Generated code asks the context's host the same way.
	v, err := c.Context().ElementProxies().ElementProxy(c.el, "x-player")
	if p, ok := v.(*playerProxy); ok && err == nil {
		c.proxy = p
	} else {
		c.reason = fmt.Errorf("proxy %T: %v", v, err)
	}
	if c.reason == nil {
		c.unsub = c.proxy.TimeChanged.Subscribe(func(s string) { c.times = append(c.times, s) })
	}
}

// Typed properties reach the page's element as JavaScript values of their type
// (change-set protocol 4), and the proxy raises the element's events.
func TestTypedElementProxy(t *testing.T) {
	js.Global().Call("eval", `customElements.define('x-player', class extends HTMLElement {})`)
	if err := browser.DefineProxy("x-player", func(el js.Value, p *playerProxy) func() {
		return browser.Listen(el, "time-changed", func(e js.Value) { p.TimeChanged.Raise(e.Get("detail").String()) })
	}); err != nil {
		t.Fatal(err)
	}
	if err := browser.DefineProxy("x-player", func(js.Value, *playerProxy) func() { return nil }); !errors.Is(err, browser.ErrDefined) {
		t.Fatalf("second binding: %v", err)
	}
	var comp *playerHost
	tag := newTag()
	if err := browser.Define(tag, func(*browser.ElementHost) oneui.Component { comp = &playerHost{}; return comp }); err != nil {
		t.Fatal(err)
	}
	host := doc.Call("createElement", tag)
	doc.Get("body").Call("appendChild", host)
	if comp.reason != nil || comp.proxy == nil {
		t.Fatalf("no proxy: %v", comp.reason)
	}
	player := host.Get("shadowRoot").Call("querySelector", "x-player")
	typ := func(p string) string {
		return js.Global().Call("eval", "(function(e){return e."+p+" === null ? 'null' : typeof e."+p+"})").Invoke(player).String()
	}
	for p, want := range map[string]string{"src": "string", "muted": "boolean", "volume": "number", "poster": "null"} {
		if got := typ(p); got != want {
			t.Errorf("%s is %s, want %s", p, got, want)
		}
	}
	if player.Get("src").String() != "null" || player.Get("volume").Float() != 0.25 || player.Get("muted").Bool() {
		t.Errorf("values: %v %v %v", player.Get("src"), player.Get("volume"), player.Get("muted"))
	}
	ev := js.Global().Get("CustomEvent").New("time-changed", map[string]any{"detail": "00:07"})
	player.Call("dispatchEvent", ev)
	if len(comp.times) != 1 || comp.times[0] != "00:07" {
		t.Fatalf("signal got %v", comp.times)
	}
	host.Call("remove")
	time.Sleep(20 * time.Millisecond)
	player.Call("dispatchEvent", ev)
	if len(comp.times) != 1 {
		t.Fatalf("the listener outlived the element: %v", comp.times)
	}
}
