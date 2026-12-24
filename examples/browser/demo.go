package main

import (
	"recursiveai.org/go/oneui"
)

//go:generate go run recursiveai.org/go/oneapp/cmd/oneapp generate -use recursiveai.org/go/oneapp/kit

// Demo is a small page of kit components: buttons, a switch that themes it, a
// badge, an input and a calendar.
type Demo struct {
	oneui.Base
	// Heading is set from the heading attribute of <x-kit-demo>.
	Heading string `oneui:"state"`
	Dark    bool   `oneui:"state"`
	Clicks  int    `oneui:"state"`
}

// Count counts one click.
func (d *Demo) Count() { d.SetClicks(d.Clicks + 1) }
