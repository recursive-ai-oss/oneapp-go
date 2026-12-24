package native_test

import (
	"errors"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// recorder is an element hook that remembers the values it was given and
// supplies one proxy per node.
type recorder struct {
	got     map[string]any
	proxies map[changeset.NodeID]*recProxy
}

type recProxy struct{ Ended oneui.Signal[struct{}] }

func (r *recorder) SetProperty(_ changeset.NodeID, _, name string, v any) error {
	r.got[name] = v
	return nil
}
func (r *recorder) AddListener(changeset.NodeID, string)    {}
func (r *recorder) RemoveListener(changeset.NodeID, string) {}
func (r *recorder) Created(changeset.NodeID, string)        {}
func (r *recorder) Removed(changeset.NodeID)                {}
func (r *recorder) ElementProxy(n changeset.NodeID, _ string) (any, error) {
	if r.proxies[n] == nil {
		r.proxies[n] = &recProxy{}
	}
	return r.proxies[n], nil
}

// typedComp sets one property of each value kind on a custom element.
type typedComp struct {
	oneui.Base
	el changeset.NodeID
}

func (c *typedComp) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	c.el = ctx.CreateElement("x-player")
	ctx.SetPropertyText(c.el, "src", "null") // text that looks like null stays text
	ctx.SetPropertyBool(c.el, "muted", false)
	ctx.SetPropertyNumber(c.el, "volume", 0.5)
	ctx.SetPropertyNull(c.el, "poster")
	ctx.Insert(parent, c.el, before)
	c.Adopt(c.el)
}
func (c *typedComp) Update(uint64) {}

func newDoc(t *testing.T, h native.ElementHook) *native.Document {
	t.Helper()
	d, err := native.New(native.Options{Hook: h, Page: onerender.Options{Width: 200, Height: 100, DevicePixelRatio: 1}})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A protocol 4 set delivers each value with the type it names.
func TestTypedSetProperty(t *testing.T) {
	rec := &recorder{got: map[string]any{}, proxies: map[changeset.NodeID]*recProxy{}}
	d := newDoc(t, rec)
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { t.Error(e) }))
	if err := ctx.Mount(&typedComp{}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"src": "null", "muted": false, "volume": 0.5, "poster": nil}
	for k, w := range want {
		if g, ok := rec.got[k]; !ok || g != w {
			t.Errorf("%s = %#v (%T), want %#v (%T)", k, g, g, w, w)
		}
	}
}

// A set newer than the top layer protocol is refused; sets of versions 5 and 6
// are applied, and the sets after them still are.
func TestVersionLimit(t *testing.T) {
	d := newDoc(t, nil)
	err := d.Apply(changeset.ChangeSet{Version: changeset.VersionTopLayer + 1})
	if !errors.Is(err, changeset.ErrChangeSet) {
		t.Fatalf("version %d: err %v", changeset.VersionTopLayer+1, err)
	}
	for i, set := range []changeset.ChangeSet{
		{Version: changeset.VersionGlobal, Changes: []changeset.Change{{Kind: changeset.AddListener, Node: changeset.WindowNode, Name: "resize"}}},
		{Version: changeset.VersionTopLayer, Changes: []changeset.Change{changeset.NewExitFullscreen()}},
		{Version: changeset.Version, Changes: []changeset.Change{{Kind: changeset.CreateText, Node: 9000, Value: "x"}}},
	} {
		set.Sequence = uint64(i + 1) // the refused set used no number
		if err := d.Apply(set); err != nil {
			t.Fatalf("set %d (version %d): %v", i, set.Version, err)
		}
	}
}

// A typed null on a form property is accepted; a typed boolean sets checked.
func TestTypedFormProperties(t *testing.T) {
	d := newDoc(t, nil)
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { t.Error(e) }))
	c := &formComp{}
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	// Read what the reference document recorded for the control.
	if v, _ := d.Ref().Node(c.in).Property("checked"); v != "true" {
		t.Fatalf("checked = %q", v)
	}
	// A typed null is carried as the text "null" on the wire; the reference
	// document records it as sent, and the page control is emptied (no error).
	if v, _ := d.Ref().Node(c.in).Property("value"); v != "null" {
		t.Fatalf("value %q after typed null", v)
	}
}

type formComp struct {
	oneui.Base
	in changeset.NodeID
}

func (c *formComp) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	c.in = ctx.CreateElement("input")
	ctx.SetAttribute(c.in, "type", "checkbox")
	ctx.SetPropertyText(c.in, "value", "abc")
	ctx.SetPropertyNull(c.in, "value")
	ctx.SetPropertyBool(c.in, "checked", true)
	ctx.Insert(parent, c.in, before)
	c.Adopt(c.in)
}
func (c *formComp) Update(uint64) {}

// The document supplies proxies through its hook, and refuses without one.
func TestElementProxy(t *testing.T) {
	rec := &recorder{got: map[string]any{}, proxies: map[changeset.NodeID]*recProxy{}}
	d := newDoc(t, rec)
	p, err := d.ElementProxy(7, "x-player")
	if err != nil || p == nil {
		t.Fatal(p, err)
	}
	if q, _ := d.ElementProxy(7, "x-player"); q != p {
		t.Fatal("a node must keep its proxy")
	}
	if _, err := newDoc(t, nil).ElementProxy(7, "x-player"); !errors.Is(err, native.ErrNoProxy) {
		t.Fatalf("err %v", err)
	}
}
