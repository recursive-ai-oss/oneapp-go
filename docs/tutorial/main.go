// Command tutorial is the program the getting started page builds.
package main

import (
	_ "embed"
	"log"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/settings"
	"recursiveai.org/go/oneui"
)

//go:embed oneapp.json
var project []byte

//go:generate go run recursiveai.org/go/oneapp/cmd/oneapp generate -use recursiveai.org/go/oneapp/kit

func main() {
	store, err := settings.OpenApp("org.example.notes", Saved{})
	if err != nil {
		log.Print(err) // the store holds the defaults and still works
	}
	err = oneapp.Run(
		oneapp.WithProject(project),
		oneapp.WithTitle("Notes"),
		oneapp.WithSize(480, 560),
		oneapp.WithRoot(func() oneui.Component { return NewMainPage(store) }),
	)
	if err != nil {
		log.Fatal(err)
	}
}
