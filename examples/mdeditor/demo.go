package main

import (
	"fmt"
	"strings"

	"recursiveai.org/go/oneui"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate -use recursiveai.org/go/oneapp/kit

// sample is the document the full editor starts with.
const sample = "# Release notes\n\nA **markdown** editor with the syntax styled in place: *emphasis*, `inline code`, [links](https://example.com) and lists.\n\n- Press Enter in a list to continue it\n- Backspace right after the marker takes it off\n  - Tab indents, Shift+Tab outdents\n\n> Quotes are dimmed.\n\n>>An inline comment can run over\nseveral lines<<\n\n## Code\n\n```go\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n```\n\n## Table\n\n| Name  | Qty | Note      |\n|:------|----:|:---------:|\n| Apple |   3 | **fresh** |\n| Pear  |  12 | `stock`   |\n"

// message is the body the read-only editor renders.
const message = "## Build 412\n\n**Passed.** Summary, with a [log link](https://example.org/builds/412):\n\n- 3 suites, `0` failures\n  - coverage up to _81%_\n1. review the numbers\n2. ship it\n\n> Flaky tests were retried once.\n\n```sh\ngo test ./...\n```\n\n| Suite | Time |\n|---|--:|\n| unit | 12s |\n| kit | 48s |"

// sent is a message the composer submitted.
type sent struct {
	Key  int
	Text string
}

// Demo is the page: the three modes of the markdown editor side by side.
type Demo struct {
	oneui.Base
	// Heading is the page title.
	Heading string `oneui:"state"`
	// Dark selects the dark theme.
	Dark bool `oneui:"state"`
	// Status describes the last events the full editor raised.
	Status string `oneui:"state"`
	// Sent lists what the composer submitted, newest last.
	Sent []sent `oneui:"state"`
	// Draft is the composer's text; the composer reports every edit and the
	// page clears it by setting it empty after a submit.
	Draft string `oneui:"state"`

	inputs int
	next   int
}

// Sample is the starting document of the full editor.
func (d *Demo) Sample() string { return sample }

// Message is the body of the read-only editor.
func (d *Demo) Message() string { return message }

// Typed counts the edits of the full editor.
func (d *Demo) Typed(string) { d.inputs++ }

// Settled reports the text once typing has paused.
func (d *Demo) Settled(s string) {
	d.SetStatus(fmt.Sprintf("%d edits, %d lines, %d bytes", d.inputs, strings.Count(s, "\n")+1, len(s)))
}

// Submit appends a composed message to the log.
func (d *Demo) Submit(s string) {
	if strings.TrimSpace(s) == "" {
		return
	}
	d.next++
	d.SetSent(append(append([]sent(nil), d.Sent...), sent{Key: d.next, Text: s}))
	d.SetDraft("")
}

// ChangeDark follows the theme switch.
func (d *Demo) ChangeDark(on bool) { d.SetDark(on) }

// ChangeDraft keeps Draft in step with the composer.
func (d *Demo) ChangeDraft(s string) { d.SetDraft(s) }
