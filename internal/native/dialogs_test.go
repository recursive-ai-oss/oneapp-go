package native_test

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

type dialogComp struct {
	oneui.Base
	button, dialog, popover, veto, box oneui.ElementRef
	onClick                            func()
	events                             []string
}

func (c *dialogComp) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	element := func(tag string, ref *oneui.ElementRef) changeset.NodeID {
		n := ctx.CreateElement(tag)
		ctx.Insert(parent, n, before)
		c.Adopt(n)
		ref.Bind(ctx, n)
		return n
	}
	b := element("button", &c.button)
	ctx.AddListener(b, "click", func(*oneui.Event) { c.onClick() })
	d := element("dialog", &c.dialog)
	ctx.AddListener(d, "close", func(*oneui.Event) { c.events = append(c.events, "close") })
	p := element("div", &c.popover)
	ctx.SetAttribute(p, "popover", "")
	v := element("div", &c.veto)
	ctx.SetAttribute(v, "popover", "")
	ctx.AddListener(v, "beforetoggle", func(e *oneui.Event) {
		c.events = append(c.events, "beforetoggle")
		e.PreventDefault()
	})
	x := element("div", &c.box)
	ctx.AddListener(x, "fullscreenerror", func(*oneui.Event) { c.events = append(c.events, "fullscreenerror") })
}

func (c *dialogComp) Update(uint64) {}

func mountDialogs(t *testing.T) (*native.Document, *dialogComp) {
	t.Helper()
	fail := func(err error) { t.Error(err) }
	d, err := native.New(native.Options{Page: onerender.Options{Width: 200, Height: 100, DevicePixelRatio: 1}, OnError: fail})
	if err != nil {
		t.Fatal(err)
	}
	c := &dialogComp{}
	if err := oneui.New(d.Sink(), oneui.WithErrorHandler(fail)).Mount(c); err != nil {
		t.Fatal(err)
	}
	return d, c
}

func (c *dialogComp) click(t *testing.T, d *native.Document, fn func()) {
	t.Helper()
	c.onClick = fn
	if err := d.Guard(func() { d.Page().Activate(d.PageID(c.button.Node())) }); err != nil {
		t.Fatal(err)
	}
}

func state(t *testing.T, r *oneui.ElementRef) changeset.ElementState {
	t.Helper()
	s, err := r.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A handler reads back what it has just done, as in a browser.
func TestDialogsFromAHandler(t *testing.T) {
	d, c := mountDialogs(t)
	ran := false
	c.click(t, d, func() {
		ran = true
		if err := c.dialog.ShowModal(); err != nil {
			t.Error(err)
		}
		if s := state(t, &c.dialog); !s.Modal || !s.DialogOpen {
			t.Errorf("after ShowModal: %+v", s)
		}
		if !d.IsInert(c.button.Node()) {
			t.Error("the page behind a modal dialog is not inert")
		}
		if err := c.dialog.Show(); !errors.Is(err, oneui.ErrInvalidState) {
			t.Errorf("Show on a modal dialog: %v", err)
		}
		if err := c.dialog.CloseValue("done"); err != nil {
			t.Error(err)
		}
		if s := state(t, &c.dialog); s.DialogOpen || s.Modal || s.ReturnValue != "done" {
			t.Errorf("after Close: %+v", s)
		}
	})
	if !ran {
		t.Fatal("no click")
	}
	if err := c.box.ShowModal(); !errors.Is(err, oneui.ErrNotSupported) {
		t.Errorf("ShowModal on a div: %v", err)
	}
	if err := c.box.ShowPopover(); !errors.Is(err, oneui.ErrNotSupported) {
		t.Errorf("ShowPopover without the attribute: %v", err)
	}
}

func TestPopoversAndFullscreenFromAHandler(t *testing.T) {
	d, c := mountDialogs(t)
	c.click(t, d, func() {
		if err := c.popover.ShowPopover(); err != nil {
			t.Error(err)
		}
		if !state(t, &c.popover).PopoverOpen {
			t.Error("the popover is not showing")
		}
		if err := c.popover.TogglePopover(); err != nil || state(t, &c.popover).PopoverOpen {
			t.Error("toggle left it showing", err)
		}
		if err := c.veto.ShowPopover(); err != nil || state(t, &c.veto).PopoverOpen {
			t.Error("beforetoggle did not refuse", err)
		}
		if err := c.box.RequestFullscreen(); err != nil {
			t.Error(err)
		}
		if state(t, &c.box).Fullscreen {
			t.Error("fullscreen with no host")
		}
	})
	if got := strings.Join(c.events, " "); got != "beforetoggle fullscreenerror" {
		t.Errorf("events %q", got)
	}
}

// A command acts on the page as the changes before it left it, and the changes
// after it act on what it did.
func TestTopLayerCommandsRunInOrder(t *testing.T) {
	_, c := mountDialogs(t)
	ctx := c.Context()
	ctx.Batch(func() {
		if err := c.dialog.Show(); err != nil {
			t.Error(err)
		}
		ctx.SetAttribute(c.dialog.Node(), "open", "")
		ctx.RemoveAttribute(c.dialog.Node(), "open")
	})
	if state(t, &c.dialog).DialogOpen {
		t.Error("open was removed after show")
	}
}
