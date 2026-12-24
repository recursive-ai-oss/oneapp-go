package oneapp

import (
	"context"
	"errors"
	"strings"
	"time"

	"recursiveai.org/go/oneplatform/power"
	"recursiveai.org/go/oneplatform/speech"

	"recursiveai.org/go/oneapp/router"
)

// The harness verbs for how the app meets the system.

var powerSimulations = map[string]power.Kind{
	"suspending": power.Suspending, "resumed": power.Resumed, "screen_locked": power.ScreenLocked, "screen_unlocked": power.ScreenUnlocked,
	"user_idle": power.UserIdle, "user_active": power.UserActive, "power_source_changed": power.SourceChanged,
}

func entryJSON(e router.Entry) map[string]any {
	q := map[string]string{}
	for k := range e.Query {
		q[k] = e.Query.Get(k)
	}
	m := map[string]any{"id": e.ID, "name": e.Name, "path": e.Path, "url": e.URL, "params": e.Params, "query": q}
	if e.Title != "" {
		m["title"] = e.Title
	}
	return m
}

func entriesJSON(es []router.Entry) []any {
	out := []any{}
	for _, e := range es {
		out = append(out, entryJSON(e))
	}
	return out
}

func integrationVerbs() []*verb {
	return []*verb{
		{name: "route", windowed: true, doc: "Reads or moves the app's router: the current entry, the stack and the forward entries.",
			args: []argSpec{{"action", kString, "push, replace, reset, back, forward, system_back or goto"}, {"url", kString, "for push, replace and reset"}, {"id", kInt, "the entry for goto"}},
			run:  func(c *call) (any, error) { return c.app.routeVerb(c) }},
		{name: "url_open", doc: "Delivers a link as if the system had opened the app with it.", args: []argSpec{{"url", kString, "the link"}},
			async: true, run: func(c *call) (any, error) {
				u, err := c.str("url", "")
				if err != nil || u == "" {
					return nil, vErr(codeInvalid, "url_open needs a url")
				}
				return map[string]any{"posted": c.app.DeliverURL(u), "schemes": append([]string{}, c.app.cfg.integration.schemes...)}, nil
			}},
		{name: "opened_urls", doc: "The addresses a headless app was asked to open.", args: []argSpec{{"clear", kBool, "empty the list afterwards"}}, run: func(c *call) (any, error) {
			urls := c.app.openedURLs()
			for _, o := range c.app.standOpened("url") {
				urls = append(urls, o.Target)
			}
			if clear, _ := c.boolean("clear", false); clear {
				c.app.record(func() { c.app.ext.openedURLs = nil })
				if s := c.app.standShell; s != nil {
					s.ClearOpened()
				}
			}
			return map[string]any{"urls": urls}, nil
		}},
		{name: "opened_files", doc: "The files a headless app was asked to open or reveal.", args: []argSpec{{"clear", kBool, "empty the list afterwards"}}, run: func(c *call) (any, error) {
			files := c.app.openedFiles()
			for _, o := range c.app.standOpened("open", "reveal") {
				files = append(files, openedFile{o.Action, o.Target})
			}
			if clear, _ := c.boolean("clear", false); clear {
				c.app.record(func() { c.app.ext.openedFiles = nil })
				if s := c.app.standShell; s != nil {
					s.ClearOpened()
				}
			}
			return map[string]any{"requests": files}, nil
		}},
		{name: "secret_get", async: true, doc: "Whether a secret is stored and its length, never its value.",
			args: []argSpec{{"service", kString, ""}, {"account", kString, ""}}, run: func(c *call) (any, error) {
				service, _ := c.str("service", "")
				account, _ := c.str("account", "")
				if service == "" || account == "" {
					return nil, vErr(codeInvalid, "secret_get needs a service and an account")
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				v, err := c.app.readSecret(ctx, service, account)
				switch {
				case errors.Is(err, ErrNoSecret):
					return map[string]any{"present": false, "length": 0}, nil
				case err != nil:
					return nil, vErr(codeUnavailable, "%v", err)
				}
				return map[string]any{"present": true, "length": len(v)}, nil
			}},
		{name: "power", doc: "Power and presence: what the system reports and the events the app has seen.",
			args:  []argSpec{{"simulate", kString, "an event to inject (headless)"}, {"source", kString, "mains or battery"}, {"idleThresholdSeconds", kInt, "0 turns idle detection off"}, {"hold", kString, "sleep, idle or release"}},
			async: true, run: func(c *call) (any, error) { return c.app.powerVerb(c) }},
		{name: "speech", async: true, doc: "The speech service, its voices and every utterance event; can speak, cancel, pause and resume.",
			args: []argSpec{{"speak", kString, "text to queue"}, {"lang", kString, ""}, {"voice", kString, "a voiceURI"}, {"rate", kNum, ""}, {"pitch", kNum, ""}, {"volume", kNum, ""},
				{"silent", kBool, ""}, {"cancel", kBool, ""}, {"pause", kBool, ""}, {"resume", kBool, ""}, {"voiceLimit", kInt, "default 20"}, {"voiceLang", kString, "a language prefix"},
				{"sinceUtterance", kInt, "trace from this utterance on"}, {"waitMs", kInt, "run until nothing is speaking or queued"}},
			run: func(c *call) (any, error) { return c.app.speechVerb(c) }},
	}
}

func (a *App) routeVerb(c *call) (any, error) {
	r := c.win.Router()
	if r == nil {
		return nil, vErr(codeUnavailable, "the app has no router")
	}
	action, _ := c.str("action", "")
	u, _ := c.str("url", "")
	moved := false
	var err error
	switch action {
	case "":
	case "push":
		moved, err = r.Push(u)
	case "replace":
		moved, err = r.Replace(u)
	case "reset":
		moved, err = r.Reset(u)
	case "back":
		moved = r.Back()
	case "forward":
		moved = r.Forward()
	case "system_back":
		moved = c.win.SystemBack()
	case "goto":
		id, e := c.intv("id", 0)
		if e != nil {
			return nil, e
		}
		moved = r.GoTo(id)
	default:
		return nil, vErr(codeInvalid, "unknown action %q", action)
	}
	if err != nil {
		return nil, vErr(codeInvalid, "%v", err)
	}
	if action != "" {
		a.settle()
	}
	out := map[string]any{"current": entryJSON(r.Current()), "stack": entriesJSON(r.Stack()), "forward": entriesJSON(r.ForwardEntries()),
		"canGoBack": r.CanGoBack(), "canGoForward": r.CanGoForward()}
	if action != "" {
		out["moved"] = moved
	}
	return out, nil
}

// powerVerb runs off the UI goroutine so that an event it injects is delivered
// before it answers.
func (a *App) powerVerb(c *call) (any, error) {
	ctx := context.Background()
	var verr error
	if err := a.Do(ctx, func() { verr = a.powerChange(c) }); err != nil {
		return nil, vErr(codeUnavailable, "the app has ended")
	}
	if verr != nil {
		return nil, verr
	}
	var out map[string]any
	err := a.Do(ctx, func() {
		s, m := &a.ext.services, a.Power()
		events := []any{}
		for _, e := range s.powerLog {
			j := map[string]any{"kind": e.Kind.String()}
			if e.Kind == power.SourceChanged {
				j["source"] = e.Source.String()
			}
			events = append(events, j)
		}
		caps := []string{}
		for _, c := range m.Capabilities() {
			caps = append(caps, string(c))
		}
		out = map[string]any{"capabilities": caps, "source": m.Source().String(), "batteryPercent": nil,
			"idleThresholdSeconds": int(m.IdleThreshold() / time.Second), "hold": s.hold, "events": events}
	})
	if err != nil {
		return nil, vErr(codeUnavailable, "the app has ended")
	}
	return out, nil
}

func (a *App) powerChange(c *call) error {
	m, s := a.Power(), &a.ext.services
	if c.has("idleThresholdSeconds") {
		n, err := c.intv("idleThresholdSeconds", 0)
		if err != nil || n < 0 || n > 86400 {
			return vErr(codeInvalid, "idleThresholdSeconds must be 0 to 86400")
		}
		m.SetIdleThreshold(time.Duration(n) * time.Second)
	}
	if c.has("simulate") {
		name, _ := c.str("simulate", "")
		kind, ok := powerSimulations[name]
		if !ok {
			return vErr(codeInvalid, "unknown event %q", name)
		}
		if !a.cfg.Headless {
			return vErr(codeUnavailable, "events are injected on headless runs only")
		}
		e := power.Event{Kind: kind}
		if kind == power.SourceChanged {
			switch src, _ := c.str("source", ""); src {
			case "mains":
				e.Source = power.Mains
			case "battery":
				e.Source = power.Battery
			default:
				return vErr(codeInvalid, "source must be mains or battery")
			}
		}
		m.Report(e)
	}
	if c.has("hold") {
		h, _ := c.str("hold", "")
		if h != "sleep" && h != "idle" && h != "release" {
			return vErr(codeInvalid, "hold must be sleep, idle or release")
		}
		if s.release != nil {
			s.release()
			s.release, s.hold = nil, ""
		}
		if h != "release" {
			kind := power.Sleep
			if h == "idle" {
				kind = power.Display
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			release, err := m.Inhibit(ctx, kind, "held by the harness")
			if err != nil {
				return vErr(codeUnavailable, "%v", err)
			}
			s.release, s.hold = release, h
		}
	}
	return nil
}

func (a *App) speechVerb(c *call) (any, error) {
	ctx := context.Background()
	var synth *speech.Synth
	if err := a.Do(ctx, func() { synth = a.Speech() }); err != nil {
		return nil, vErr(codeUnavailable, "the app has ended")
	}
	if c.has("speak") {
		text, err := c.str("speak", "")
		if err != nil {
			return nil, err
		}
		u := speech.Utterance{Text: text}
		u.Lang, _ = c.str("lang", "")
		u.Voice, _ = c.str("voice", "")
		u.Rate, _ = c.num("rate", 0)
		u.Pitch, _ = c.num("pitch", 0)
		u.Volume, _ = c.num("volume", 0)
		u.Mute, _ = c.boolean("silent", false)
		synth.Speak(u)
	}
	for name, fn := range map[string]func(){"cancel": synth.Cancel, "pause": synth.Pause, "resume": synth.Resume} {
		if on, _ := c.boolean(name, false); on {
			fn()
		}
	}
	wait, err := c.intv("waitMs", 0)
	if err != nil || wait < 0 || wait > 600_000 {
		return nil, vErr(codeInvalid, "waitMs must be 0 to 600000")
	}
	if wait > 0 {
		a.poll(ctx, time.Duration(wait)*time.Millisecond, func() (bool, any) { return !synth.Speaking() && !synth.Pending(), nil })
	}
	limit, err := c.intv("voiceLimit", 20)
	if err != nil {
		return nil, err
	}
	prefix, _ := c.str("voiceLang", "")
	since, _ := c.intv("sinceUtterance", 0)
	vctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	voices, verr := synth.Voices(vctx)
	list := []any{}
	for _, v := range voices {
		if len(list) < limit && strings.HasPrefix(strings.ToLower(v.Lang), strings.ToLower(prefix)) {
			list = append(list, map[string]any{"voiceURI": v.URI, "name": v.Name, "lang": v.Lang, "default": v.Default, "localService": v.Local})
		}
	}
	out := map[string]any{"available": verr == nil, "reason": "", "capabilities": []string{}, "voiceCount": len(voices), "voices": list}
	if verr != nil {
		out["reason"] = verr.Error()
	} else if can, err := synth.Capabilities(vctx); err == nil {
		names := []string{}
		for _, c := range []struct {
			name string
			has  bool
		}{{"Boundary", can.Boundary}, {"Pause", can.Pause}, {"Pitch", can.Pitch}, {"Volume", can.Volume}} {
			if c.has {
				names = append(names, c.name)
			}
		}
		out["capabilities"] = names
	}
	// Events reach the trace through the UI goroutine; this runs after them.
	if err := a.Do(ctx, func() {
		trace := []any{}
		for _, e := range a.ext.services.speechTrace {
			if e.Utterance < since {
				continue
			}
			j := map[string]any{"utterance": e.Utterance, "type": e.Type.String(), "elapsed": e.Elapsed.Seconds()}
			if e.Type == speech.Boundary {
				j["charIndex"], j["charLength"] = e.CharIndex, e.CharLength
			}
			if e.Code != "" {
				j["error"] = e.Code
			}
			trace = append(trace, j)
		}
		out["trace"], out["speaking"], out["pending"], out["paused"] = trace, synth.Speaking(), synth.Pending(), synth.Paused()
	}); err != nil {
		return nil, vErr(codeUnavailable, "the app has ended")
	}
	return out, nil
}
