//go:build js && wasm

package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall/js"
	"time"

	"recursiveai.org/go/oneui"
	oneuibrowser "recursiveai.org/go/oneui/browser"
	"recursiveai.org/go/oneui/changeset"
)

// ErrDisposed is returned by [ElementHost] methods once the element's
// component has been unmounted.
var ErrDisposed = errors.New("browser: the element is no longer mounted")

// install makes sure the page has the scripts this package drives:
// oneui-browser.js and oneapp-glue.js. It does nothing for one the page
// already loaded with a script tag; otherwise it evaluates the embedded copy
// with the Function constructor, which a content security policy without
// 'unsafe-eval' refuses. [Define] calls it.
func install() (err error) {
	if err := oneuibrowser.Install(); err != nil {
		return err
	}
	g := js.Global()
	if g.Get("oneappBrowser").Truthy() {
		return nil
	}
	defer func() {
		// A JavaScript exception surfaces as a panic of type js.Error; here it means "refused".
		if r := recover(); r != nil {
			err = fmt.Errorf("browser: installing oneapp-glue.js failed (load it with a script tag when the page forbids eval): %v", r)
		}
	}()
	g.Get("Function").New(glue).Invoke()
	if !g.Get("oneappBrowser").Truthy() {
		return errors.New("browser: the script did not define oneappBrowser")
	}
	return nil
}

// Run tells the page's loader (boot in oneapp-browser.js) that the program has
// registered everything it wants to and then blocks forever: a WebAssembly
// program that returned from main could not answer the page any more. Call it
// last in main.
func Run() {
	if f := js.Global().Get("oneappReady"); f.Type() == js.TypeFunction {
		f.Invoke()
	}
	select {}
}

// ElementHost is what a component factory gets for one element: the way to
// reach the element and to raise events from it. Methods may be called from
// page callbacks and, once the component is mounted, from timers and event
// handlers; after the element is unmounted they do nothing and return
// [ErrDisposed].
type ElementHost struct {
	id   int
	el   js.Value
	root js.Value
	dom  *oneuibrowser.Host
	dead bool
}

// ID returns the element host's number: 1, 2, 3, ... in order of connection,
// never reused. It is the Host of [Commit].
func (h *ElementHost) ID() int { return h.id }

// Element returns the custom element, or the undefined value once unmounted.
func (h *ElementHost) Element() js.Value {
	if h.dead {
		return js.Undefined()
	}
	return h.el
}

// RenderRoot returns the node the component's nodes go into: the shadow root
// (the default) or the element itself with [WithShadowDOM] false. It is valid
// from the moment the host exists, inside the factory, and until the element is
// unmounted, when it returns the undefined value.
func (h *ElementHost) RenderRoot() js.Value {
	if h.dead {
		return js.Undefined()
	}
	return h.root
}

// Emit dispatches a bubbling, composed CustomEvent of the given type on the
// element, with detail as its string detail. After unmount it does nothing.
func (h *ElementHost) Emit(typ, detail string) {
	if h.dead {
		return
	}
	js.Global().Get("oneappBrowser").Call("emit", h.el, typ, detail)
}

// EmitJSON is [ElementHost.Emit] with the detail encoded as JSON and delivered
// parsed, so a listener reads event.detail as an object. It returns the
// encoding error, or [ErrDisposed].
func (h *ElementHost) EmitJSON(typ string, detail any) error {
	if h.dead {
		return ErrDisposed
	}
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	js.Global().Get("oneappBrowser").Call("emitJSON", h.el, typ, string(b))
	return nil
}

type live struct {
	host *ElementHost
	app  *oneuibrowser.App
	px   *proxies
}

// commitSink reports each change set to the page's onCommit function and the
// configured OnCommit, after the page applied it.
type commitSink struct {
	*oneuibrowser.Host
	id     int
	report func(Commit)
	px     *proxies
}

func (s commitSink) Apply(cs changeset.ChangeSet) error {
	start := time.Now()
	err := s.Host.Apply(cs)
	s.report(Commit{Host: s.id, Sequence: cs.Sequence, Ops: len(cs.Changes),
		Bytes: len(cs.AppendBinary(nil)), Duration: time.Since(start)})
	return err
}

var (
	definedTags = map[string]bool{}
	hostCount   int
)

// Define registers tag as a custom element whose instances each run the
// component create returns, in their own context. It validates before it
// touches the page: an invalid tag wraps [ErrInvalidTag], a nil create or
// setter [ErrNilFunc], a tag already registered [ErrDefined], a bad parameter
// [ErrInvalidParam]. Call it after any asynchronous initialisation main does,
// since elements already in the page connect while Define runs and mount at
// once.
func Define(tag string, create func(*ElementHost) oneui.Component, opts ...Option) error {
	if !validTag(tag) {
		return fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	if create == nil {
		return fmt.Errorf("%w: factory of %q", ErrNilFunc, tag)
	}
	cfg, err := resolveOptions(opts...)
	if err != nil {
		return err
	}
	if definedTags[tag] {
		return fmt.Errorf("%w: %q", ErrDefined, tag)
	}
	if err := install(); err != nil {
		return err
	}
	console := js.Global().Get("console")
	diag := func(err error) { console.Call("error", err.Error()) }
	byAttr := make(map[string]*paramSpec, len(cfg.Params))
	pairs := js.Global().Get("Array").New()
	for i := range cfg.Params {
		p := &cfg.Params[i]
		byAttr[p.Attribute] = p
		pairs.Call("push", js.Global().Get("Array").New(p.Attribute, p.Property))
	}
	instances := map[int]*live{}
	next := 0
	apply := func(comp oneui.Component, attr string, present bool, text string) {
		if p, ok := byAttr[attr]; ok {
			if err := p.apply(comp, present, text); err != nil {
				diag(err)
			}
		}
	}
	mount := js.FuncOf(func(_ js.Value, args []js.Value) any {
		el, root, initial := args[0], args[1], args[2]
		hostCount++
		eh := &ElementHost{id: hostCount, el: el, root: root}
		comp := create(eh)
		if comp == nil {
			diag(fmt.Errorf("browser: <%s>: the factory returned a nil component", tag))
			return -1
		}
		for i := 0; i < initial.Length(); i++ {
			e := initial.Index(i)
			apply(comp, e.Index(0).String(), e.Index(1).Bool(), e.Index(2).String())
		}
		host, err := oneuibrowser.New(root, oneuibrowser.WithErrorHandler(diag))
		if err != nil {
			diag(fmt.Errorf("browser: <%s>: %w", tag, err))
			return -1
		}
		eh.dom = host
		sink := commitSink{Host: host, id: eh.id, px: &proxies{node: host.Node, byID: map[changeset.NodeID]any{}}, report: func(c Commit) {
			if cfg.OnCommit != nil {
				cfg.OnCommit(c)
			}
			if glue := js.Global().Get("oneappBrowser"); glue.Call("wantsCommits").Bool() {
				glue.Call("commit", map[string]any{"host": c.Host, "sequence": c.Sequence, "ops": c.Ops,
					"bytes": c.Bytes, "ms": float64(c.Duration) / float64(time.Millisecond)})
			}
		}}
		ctx := oneui.New(sink, oneui.WithScheduler(oneuibrowser.Scheduler{}), oneui.WithErrorHandler(diag))
		if err := ctx.Mount(comp); err != nil {
			host.Close()
			eh.dead = true
			diag(fmt.Errorf("browser: <%s>: %w", tag, err))
			return -1
		}
		next++
		instances[next] = &live{host: eh, px: sink.px, app: &oneuibrowser.App{Context: ctx, Host: host, Component: comp}}
		return next
	})
	unmount := js.FuncOf(func(_ js.Value, args []js.Value) any {
		h := args[0].Int()
		if l, ok := instances[h]; ok {
			delete(instances, h)
			l.app.Unmount()
			l.px.stop()
			l.host.dead = true
		}
		return nil
	})
	setParam := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if l, ok := instances[args[0].Int()]; ok {
			apply(l.app.Component, args[1].String(), args[2].Bool(), args[3].String())
		}
		return nil
	})
	msg := js.Global().Get("oneappBrowser").Call("define", tag, cfg.ShadowDOM, pairs, mount, unmount, setParam).String()
	if msg != "" {
		mount.Release()
		unmount.Release()
		setParam.Release()
		if strings.Contains(msg, "already been used") || strings.Contains(msg, "has already been defined") {
			return fmt.Errorf("%w: %q", ErrDefined, tag)
		}
		return fmt.Errorf("browser: Define %q: %s", tag, msg)
	}
	definedTags[tag] = true
	return nil
}
