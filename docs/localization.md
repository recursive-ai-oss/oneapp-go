# Localization

Strings are JSON files, one per language, named by tag: `Strings.json` is the
language you write in, `Strings.de.json` its German translation.

```json
{"greeting": "Hello, {name}"}
```

```json
{"greeting": "Hallo, {name}"}
```

Embed them and load them. `Load` checks the files against each other, so a test
that calls it catches a missing placeholder.

```go
files, err := fs.Sub(stringFiles, "strings")
if err != nil {
    log.Fatal(err)
}
catalog, err := locale.Load(files, "en") // files is the folder of the *.json files
if err != nil {
    log.Fatal(err)
}
text := catalog.For("de-AT")
log.Print(text.Text("greeting", "Ada"), text.Lang(), text.Dir())
app.NotifyLanguageChanged() // after the app switched
```

Bind the strings in templates like any other value, and set `dir` and `lang` on
your root element from `Dir` and `Lang` for right-to-left languages.

The package translates strings only. It does not format dates or numbers.
