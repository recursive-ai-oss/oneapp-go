package main

import (
	"fmt"
	"runtime"
	"strings"

	"recursiveai.org/go/oneapp/internal/pack"
)

// check is one thing the machine has or lacks.
type check struct {
	Target string `json:"target"`
	Needed string `json:"needed"` // build, run or package
	Name   string `json:"name"`
	// Status is present, missing (and needed) or not_found (and optional).
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Install string `json:"install,omitempty"`
}

func cmdDoctor(e *env, args []string) error {
	p, err := flags([]string{"text"}, []string{"target"}).parse(args[1:])
	if err != nil {
		return err
	}
	target := p.flag["target"]
	switch target {
	case "", "desktop", "package", "browser":
	default:
		return usagef("--target is desktop, package or browser, not %q", target)
	}
	if len(p.pos) != 0 {
		return usagef("usage: oneapp doctor [--text] [--target desktop|package|browser]")
	}
	ready := true
	checks := []check{}
	for _, c := range pack.Doctor() {
		if target != "" && c.Target != target && c.Name != "Go" {
			continue
		}
		status := "present"
		install := c.Install
		switch {
		case c.Found:
			install = ""
		case c.Required:
			status, ready = "missing", false
		default:
			status = "not_found"
		}
		checks = append(checks, check{c.Target, c.Needed, c.Name, status, c.Detail, install})
	}
	if p.set["text"] || e.terminal {
		var b strings.Builder
		fmt.Fprintf(&b, "oneapp on %s/%s: %s\n", runtime.GOOS, runtime.GOARCH, map[bool]string{true: "ready", false: "not ready"}[ready])
		for _, c := range checks {
			fmt.Fprintf(&b, "%-9s %-8s %-9s %s", c.Target, c.Needed, c.Status, c.Name)
			if c.Detail != "" {
				fmt.Fprintf(&b, " (%s)", c.Detail)
			}
			if c.Install != "" {
				fmt.Fprintf(&b, ": %s", c.Install)
			}
			b.WriteByte('\n')
		}
		fmt.Fprint(e.stdout, b.String())
	} else if err := printJSON(e.stdout, map[string]any{"os": runtime.GOOS, "ready": ready, "checks": checks}); err != nil {
		return err
	}
	if !ready {
		return errSilent
	}
	return nil
}
