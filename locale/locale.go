// Package locale gives an app its translated strings and the direction its
// layout runs in.
//
// Each language is one JSON object of strings in a file named by its tag:
// Strings.json is the neutral language the app is written in, Strings.ar.json
// its Arabic translation. A string may hold placeholders such as {name}; {{ and
// }} write literal braces. [Load] checks the files against each other, so a
// test that loads them catches a missing or misspelled placeholder.
package locale

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
)

// ErrStrings is wrapped by every error about a set of string files.
var ErrStrings = errors.New("locale: invalid strings")

const (
	maxFile = 4 << 20
	maxKeys = 100000
)

type part struct {
	text string
	arg  int // index of the placeholder, -1 for literal text
}

type entry struct {
	parts []part
	names []string
}

// Catalog holds the strings of every language of an app. It is safe for
// concurrent use.
type Catalog struct {
	neutral string
	keys    map[string]entry
	sets    map[string]map[string]entry // by lower case tag
	tags    []string
	missing []string
}

// Load reads the *.json files of a folder. neutral is the tag of the language
// of the file with no tag, "en" when empty.
func Load(fsys fs.FS, neutral string) (*Catalog, error) {
	if neutral == "" {
		neutral = "en"
	}
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStrings, err)
	}
	c := &Catalog{neutral: neutral, sets: map[string]map[string]entry{}, tags: []string{neutral}}
	sort.Strings(names)
	files := map[string]string{} // tag to file
	base := ""
	for _, name := range names {
		stem := strings.TrimSuffix(path.Base(name), ".json")
		b, tag, _ := strings.Cut(stem, ".")
		if base != "" && b != base {
			return nil, fmt.Errorf("%w: %s and %s are two sets of strings", ErrStrings, base, b)
		}
		base = b
		files[tag] = name
	}
	if files[""] == "" {
		return nil, fmt.Errorf("%w: there is no file of the neutral language (%s.json)", ErrStrings, base)
	}
	read := func(name string) (map[string]entry, error) {
		f, err := fsys.Open(name)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrStrings, err)
		}
		defer f.Close()
		m, err := parse(f)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrStrings, name, err)
		}
		return m, nil
	}
	if c.keys, err = read(files[""]); err != nil {
		return nil, err
	}
	c.sets[strings.ToLower(neutral)] = c.keys
	for _, name := range names {
		_, tag, _ := strings.Cut(strings.TrimSuffix(path.Base(name), ".json"), ".")
		if tag == "" {
			continue
		}
		set, err := read(name)
		if err != nil {
			return nil, err
		}
		for _, key := range sortedKeys(set) {
			n, ok := c.keys[key]
			if !ok {
				return nil, fmt.Errorf("%w: %s: key %q is not in the neutral file", ErrStrings, name, key)
			}
			e, err := reorder(set[key], n.names)
			if err != nil {
				return nil, fmt.Errorf("%w: %s: key %q: %w", ErrStrings, name, key, err)
			}
			set[key] = e
		}
		for _, key := range sortedKeys(c.keys) {
			if _, ok := set[key]; !ok {
				c.missing = append(c.missing, tag+": "+key)
			}
		}
		c.sets[strings.ToLower(tag)] = set
		c.tags = append(c.tags, tag)
	}
	return c, nil
}

func sortedKeys(m map[string]entry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func parse(r io.Reader) (map[string]entry, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxFile {
		return nil, fmt.Errorf("the file is over %d bytes", maxFile)
	}
	var raw map[string]string
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("not one JSON object of strings: %w", err)
	}
	if len(raw) > maxKeys {
		return nil, fmt.Errorf("more than %d keys", maxKeys)
	}
	out := make(map[string]entry, len(raw))
	for k, v := range raw {
		e, err := compile(v)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", k, err)
		}
		out[k] = e
	}
	return out, nil
}

// compile cuts a string into literal text and placeholders.
func compile(s string) (entry, error) {
	var e entry
	var lit strings.Builder
	index := map[string]int{}
	flush := func() {
		if lit.Len() > 0 {
			e.parts = append(e.parts, part{lit.String(), -1})
			lit.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case (c == '{' || c == '}') && i+1 < len(s) && s[i+1] == c:
			lit.WriteByte(c)
			i++
		case c == '{':
			end := strings.IndexByte(s[i+1:], '}')
			name := ""
			if end >= 0 {
				name = s[i+1 : i+1+end]
			}
			if name == "" || strings.ContainsRune(name, '{') {
				return e, errors.New("malformed braces")
			}
			n, ok := index[name]
			if !ok {
				n = len(e.names)
				if n >= 64 {
					return e, errors.New("more than 64 placeholders")
				}
				index[name] = n
				e.names = append(e.names, name)
			}
			flush()
			e.parts = append(e.parts, part{"", n})
			i += end + 1
		case c == '}':
			return e, errors.New("malformed braces")
		default:
			lit.WriteByte(c)
		}
	}
	flush()
	return e, nil
}

// reorder renumbers a translation's placeholders to the neutral string's order.
func reorder(e entry, names []string) (entry, error) {
	a, b := slices.Sorted(slices.Values(e.names)), slices.Sorted(slices.Values(names))
	if !slices.Equal(a, b) {
		return e, fmt.Errorf("placeholders %v differ from the neutral string's %v", a, b)
	}
	for i, p := range e.parts {
		if p.arg >= 0 {
			e.parts[i].arg = slices.Index(names, e.names[p.arg])
		}
	}
	e.names = names
	return e, nil
}

// Languages lists the tags, the neutral one first.
func (c *Catalog) Languages() []string { return slices.Clone(c.tags) }

// Missing lists the translations that fall back to the neutral text, as
// "tag: key".
func (c *Catalog) Missing() []string { return slices.Clone(c.missing) }

// Best is the supported language closest to a tag: the tag itself, else its
// primary language, else another region's form of that language, else the
// neutral one ("ar-EG" takes "ar", and "de-AT" takes "de-DE").
func (c *Catalog) Best(tag string) string {
	want := strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
	for want != "" {
		for _, t := range c.tags {
			if strings.ToLower(t) == want {
				return t
			}
		}
		i := strings.LastIndexByte(want, '-')
		if i < 0 {
			break
		}
		want = want[:i]
	}
	primary, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
	for _, t := range c.tags {
		if p, _, _ := strings.Cut(strings.ToLower(t), "-"); p == primary {
			return t
		}
	}
	return c.neutral
}

// For returns the strings of the language closest to tag.
func (c *Catalog) For(tag string) Strings {
	lang := c.Best(tag)
	return Strings{c, lang, c.sets[strings.ToLower(lang)]}
}

// Strings is one language's strings.
type Strings struct {
	c    *Catalog
	lang string
	set  map[string]entry
}

// Lang is the language's tag.
func (s Strings) Lang() string { return s.lang }

// Dir is "rtl" for a language written right to left and "ltr" otherwise, for
// the dir attribute.
func (s Strings) Dir() string {
	primary, _, _ := strings.Cut(strings.ToLower(s.lang), "-")
	switch primary {
	case "ar", "arc", "ckb", "dv", "fa", "he", "iw", "ks", "ps", "sd", "ug", "ur", "yi":
		return "rtl"
	}
	return "ltr"
}

// Text is the string of a key with its placeholders filled from args, in the
// order they first appear in the neutral text. A key the neutral file does not
// have comes back as itself, so it shows on screen.
func (s Strings) Text(key string, args ...string) string {
	e, ok := s.set[key]
	if !ok && s.c != nil {
		e, ok = s.c.keys[key]
	}
	if !ok {
		return key
	}
	var b strings.Builder
	for _, p := range e.parts {
		switch {
		case p.arg < 0:
			b.WriteString(p.text)
		case p.arg < len(args):
			b.WriteString(args[p.arg])
		default:
			b.WriteString("{" + e.names[p.arg] + "}")
		}
	}
	return b.String()
}
