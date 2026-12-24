# Packaging

## oneapp.json

```json
{
  "id": "org.example.notes",
  "name": "Notes",
  "version": "1.0.0",
  "maintainer": "You <you@example.org>"
}
```

Only `id` is required to install; a deb also needs `maintainer`. Other keys:

| Key | Meaning |
|---|---|
| `name`, `comment`, `description`, `categories`, `homepage`, `license` | What launchers and packages show |
| `icon` | A PNG or SVG; use a square PNG of 512 pixels or more |
| `version` | 1.0.0 by default |
| `main` | The package to build, default `.` |
| `files` | Extra files: `[{"src": "models/*.bin", "dst": "models/"}]`; find them with `oneapp.ResourcePath` |
| `documentTypes`, `urlSchemes` | What the app opens. A document type has `extension`, `mimeType`, `description`, `defines`, and for macOS `role` (`Editor` or `Viewer`) and `uti` |
| `packageName`, `debSection`, `debDepends` | deb |
| `publisher`, `certificate`, `certificateThumbprint`, `timestampUrl` | Windows signing |
| `signIdentity` | macOS signing |
| `locationUsage`, `cameraUsage`, `microphoneUsage` | macOS: why the app asks; it cannot ask without |
| `web` | Static files of the web build, default `web` |
| `updateUrl`, `updateKey`, `updateMinVersion` | [Updates](updates.md) |

## Formats

```sh
go tool oneapp package . --format deb
go tool oneapp package . --format appimage
go tool oneapp package . --format msix --rid win-x64
go tool oneapp package . --format dmg     # app and dmg need a Mac
go tool oneapp package . --format web
```

`--rid` picks the target: `linux-x64`, `linux-arm64`, `win-x64`, `win-arm64` or
`osx-arm64`. Without cgo the program itself cross-builds from any system.
`go tool oneapp doctor --target package` says which tools are missing.

## Signing

- **Windows** installs only signed MSIX packages. `--cert file.pfx` with the
  password in `ONEAPP_WINDOWS_CERT_PASSWORD`, or `--cert-thumbprint`, or a
  cloud signing service (on Windows).
- **macOS** signs ad hoc unless you give `--identity`; for distribution add
  `--notary-key`, `--notary-key-id` and `--notary-issuer`.

## Install for yourself

`go tool oneapp install .` builds a release and adds it to your launcher;
`uninstall <app id>` removes it. The development listener is never in a release
build.
