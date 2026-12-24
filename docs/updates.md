# Updates

The app reads a signed manifest from any web server, downloads the new version,
checks it and replaces itself.

```go
u, err := update.New() // address and key come from the build
if err != nil && !errors.Is(err, update.ErrNotConfigured) {
    log.Print(err)
}
err = oneapp.Run(oneapp.WithUpdater(u), oneapp.WithRoot(newMainPage))
```

Then call `u.Check`, `u.Download` and `u.Apply` from a goroutine, or
`u.Schedule` to check now and then; `Status` and `OnChange` drive your screen.
The kit's `UpdateBanner` shows it.

## Publish

1. `go tool oneapp update-key` once. Keep the private key out of the project;
   put the public key in `oneapp.json` as `updateKey`, with `updateUrl`.
2. `go tool oneapp package . --format appimage --update-manifest` writes the
   package and a signed `update.json`. Signing reads `ONEAPP_UPDATE_KEY` (a
   file) or `ONEAPP_UPDATE_KEY_DATA`.
3. Upload both.

## What can replace itself

Linux AppImage, macOS app bundle (published as `zip`), Windows per-user install
(`oneapp install --unpackaged`) and MSIX. A deb is updated by the package
manager: the app reports the new version and `Apply` returns
`update.ErrManagedElsewhere`.

A manifest not signed by your key, or offering an older version, is refused.
