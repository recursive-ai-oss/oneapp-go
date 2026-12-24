# In the browser

The same components build for WebAssembly, each top-level one as a custom
element. Layout and drawing are the browser's.

```go
library := &gallery.Library{}
err := browser.Define("x-shelf", func(*browser.ElementHost) oneui.Component {
    return &gallery.Shelf{Library: library}
})
if err != nil {
    log.Fatal(err)
}
browser.Run() // the page drives the program from here on
```

```html
<x-shelf></x-shelf>
<script type="module">
  import { boot } from './oneapp-browser.js';
  await boot({ wasm: './app.wasm' });
</script>
```

`browser.Param`, `StringParam`, `BoolParam` and friends map attributes to
component parameters, and `ElementHost.Emit` raises events to the page.

## Build and serve

```sh
go tool oneapp new notes --browser    # a project with both builds
go tool oneapp serve .                # build and serve on this machine
go tool oneapp package . --format web # a folder for any static host
```

By hand: `GOOS=js GOARCH=wasm go build -o site/app.wasm`, then
`browser.WriteAssets("site")` writes the loader files.

## Differences

- Use package `host` in shared components; a page cannot open another window
  through it.
- Browsers allow some requests (notifications, clipboard) only from a click or
  key press.
- There is no tray, menu bar or window control.
- Network requests go through `browser.HostFetcher`; see [data](data.md).
- The development listener and hot reload are for native builds.
