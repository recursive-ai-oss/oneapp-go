# Fonts and images

A page names images, style sheets and fonts by address, as on the web. Carry
your own in the program; supply a fetcher for the network.

```go
//go:embed gallery/*.html
var assets embed.FS
```

```go
fetch := func(ctx context.Context, address string) ([]byte, error) {
    req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
    if err != nil {
        return nil, err
    }
    res, err := http.DefaultClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer res.Body.Close()
    if res.StatusCode != http.StatusOK {
        return nil, errors.New(res.Status)
    }
    return io.ReadAll(io.LimitReader(res.Body, 64<<20))
}
err := oneapp.Run(
    oneapp.WithAssets(assets), // relative addresses
    oneapp.WithFetcher(fetch), // http and https
    oneapp.WithRoot(newMainPage),
)
```

The library opens no network connections itself. A relative address is looked
up in `WithAssets`, then `WithResources`, then the file system (the folder of
the program's files, `oneapp.ResourceDir`).

## Fonts

Installed fonts are used, with fallback by script and language, and colour
emoji. `WithFont` and `WithFontFile` add your own; `@font-face` works too.
`WithSystemFonts(false)` draws with packaged fonts only, so text looks the same
on every machine. `WithSystemFontFolders` reads other folders.

## Images

`img`, CSS backgrounds, `srcset`, `picture`, SVG and animated pictures work,
with `load` and `error` events. List files in `oneapp.json` under `files` if the
app reads them from disk (see [Packaging](packaging.md)).
