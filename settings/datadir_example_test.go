package settings_test

import (
	"log"
	"os"

	"recursiveai.org/go/oneapp/settings"
)

func ExampleDataDir() {
	dir, err := settings.DataDir("org.example.notes")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
}
