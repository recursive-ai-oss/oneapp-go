package main

import (
	"strconv"
	"strings"
)

// flagSet describes the flags of one command: a name is a switch (no value)
// or takes the next argument as its value, even when that starts with "-"
// (--dy -50).
type flagSet struct {
	switches map[string]bool
	values   map[string]bool
}

func flags(switches []string, values []string) flagSet {
	f := flagSet{switches: map[string]bool{}, values: map[string]bool{}}
	for _, s := range switches {
		f.switches[s] = true
	}
	for _, v := range values {
		f.values[v] = true
	}
	return f
}

// parsed holds a command line split into positional arguments and flags.
type parsed struct {
	pos   []string
	flag  map[string]string
	set   map[string]bool
	after []string // what follows a bare "--"
}

func (f flagSet) parse(args []string) (*parsed, error) {
	p := &parsed{flag: map[string]string{}, set: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			p.after = append(p.after, args[i+1:]...)
			return p, nil
		case strings.HasPrefix(a, "--") && len(a) > 2:
			name := a[2:]
			if n, v, ok := strings.Cut(name, "="); ok && f.values[n] {
				p.flag[n], p.set[n] = v, true
				continue
			}
			switch {
			case f.switches[name]:
				p.set[name] = true
			case f.values[name]:
				if i+1 >= len(args) {
					return nil, usagef("--%s needs a value", name)
				}
				i++
				p.flag[name], p.set[name] = args[i], true
			default:
				return nil, usagef("unknown flag --%s", name)
			}
		default:
			p.pos = append(p.pos, a)
		}
	}
	return p, nil
}

func (p *parsed) int(name string) (int, bool, error) {
	v, ok := p.flag[name]
	if !ok {
		return 0, false, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false, usagef("--%s must be a whole number, not %q", name, v)
	}
	return n, true, nil
}

func (p *parsed) float(name string) (float64, bool, error) {
	v, ok := p.flag[name]
	if !ok {
		return 0, false, nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false, usagef("--%s must be a number, not %q", name, v)
	}
	return n, true, nil
}
