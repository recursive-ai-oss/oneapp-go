# The oneapp command

A project made by `oneapp new` declares the command as a Go tool, so
`go tool oneapp` runs the version the project requires. `go tool oneapp help`
lists the commands and `help <command>` explains one.

| Command | Does |
|---|---|
| `new <dir>` | Makes a project (`--browser` adds the web build) |
| `generate` | Compiles templates and stylesheets to Go |
| `run <dir>` | Builds and starts with live reload and the listener |
| `doctor` | Says what this machine has and lacks |
| `install`, `uninstall` | The app in your launcher |
| `package`, `serve` | [Packages](packaging.md) and the web build |
| `update-key` | A key for [signed updates](updates.md) |
| `click`, `type`, `query`, `capture`, ... | [Drive a running app](harness.md) |

## Live reload

Under `oneapp run`, a saved template or stylesheet is applied to the open
windows, keeping state, focus and typed text. A change that needs new code (a
Go file, a new component) builds the app again and starts it in place of the
old one. A build that fails leaves the app running and shows the compiler's
message. `go run` and release builds have no reload.
