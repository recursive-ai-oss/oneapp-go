// Command oneapp builds, runs, drives and packages OneApp programs.
//
//	oneapp new <dir> [--name N] [--app-id ID] [--oneapp-version V] [--browser]
//	oneapp serve [dir] [--port N]
//	oneapp doctor [--text] [--target desktop|package|browser]
//	oneapp update-key [--force]
//	oneapp run <dir> [--headless] [--detach] [--tcp] [--timeout SECONDS] [-- app args]
//	oneapp apps | tools
//	oneapp call <verb> [json]
//	oneapp query <selector> [--limit N]
//	oneapp click|double-click|hover|tap <selector> [--index N] [--button b]   (or --at X,Y)
//	oneapp type <text> [--into <selector>] [--clear]
//	oneapp press <keys>
//	oneapp swipe <selector> [--dx N] [--dy N] [--duration MS]
//	oneapp capture [--selector S] [--source auto|window|gpu|raster] [--out FILE]
//	oneapp wait <selector> [--until U] [--text T] [--contains T] [--timeout MS]
//	oneapp wait --ms N
//	oneapp mcp
//	oneapp generate [-dir D] [-use IMPORT]...
//	oneapp build --target android|ios-simulator <dir> [--arch arm64,amd64] [--output DIR] [--keystore FILE.pem]
//	oneapp package <dir> --format deb|appimage|web|msix|app|dmg|zip [--rid linux-x64|linux-arm64|win-x64|win-arm64|osx-arm64] [--output DIR] [--configuration Release|Debug]
//	oneapp install <dir|file.AppImage> [--prefix DIR] [--configuration Release|Debug]
//	oneapp uninstall <app id>
//
// oneapp.json may also declare the files the app opens
// ("documentTypes": [{"extension": ".note", "mimeType": "application/x-note"}])
// and where it updates itself from ("updateUrl", "updateKey"); see package
// update. `package --update-manifest` writes the signed update.json beside an
// AppImage or MSIX package.
//
// Extra files travel in a package (and in `oneapp install`) when oneapp.json
// lists them, such as a helper program the app starts:
//
//	"files": [{"src": "helper/recorder"}, {"src": "models/*.bin", "dst": "models/"}]
//
// Each entry's src is a file, a folder or a glob, relative to the project; dst
// is where it goes, relative to the folder holding the program (a deb's
// /usr/lib/<package>, an AppImage's usr/bin, the web package's site folder).
// Executable bits are kept. The program finds the folder with
// oneapp.ResourceDir.
//
// Commands that talk to an app take --app (a discovery file, unix:PATH or
// tcp:127.0.0.1:PORT); without it they use ONEAPP_HARNESS_INFO, then the only
// running app. Output is JSON on standard output. Exit status: 0 done, 1 the
// app (or the build) reported an error, 2 bad usage, 3 no app or no
// connection. In a terminal, usage mistakes and the failures of the commands
// that make and ship a project are plain text on standard error instead. Run
// `oneapp help` for the list and `oneapp help <command>` for one command.
//
// A project's "urlSchemes" lists the URL schemes of its own that packages and
// installs declare it the handler of.
//
// Environment: ONEAPP_PREBUILT_EXE names an already built Windows program that
// `package --format msix` and `install` use instead of running the Go tool, so a
// machine without Go can package what a pipeline cross-built. ONEAPP_VERSION,
// ONEAPP_UPDATE_URL and ONEAPP_UPDATE_PUBLIC_KEY replace the project's
// "version", "updateUrl" and "updateKey"; ONEAPP_UPDATE_KEY (a file) or
// ONEAPP_UPDATE_KEY_DATA (its text) is the private key that signs a manifest.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"recursiveai.org/go/oneapp/internal/pack"
)

// Exit statuses.
const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
	exitNoApp = 3
)

// usageError is a mistake in the command line.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{fmt.Sprintf(format, a...)} }

// noAppError means there is no app to talk to.
type noAppError struct{ msg string }

func (e *noAppError) Error() string { return e.msg }

// failError is a failure to report with a code.
type failError struct{ code, msg string }

func (e *failError) Error() string { return e.msg }

type command struct {
	name, summary string
	run           func(env *env, args []string) error
}

// env is what a command runs with: its streams and a hook for tests.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	// terminal is set when standard output is a person's screen.
	terminal bool
}

var commands []command

func init() {
	commands = []command{
		{"new", "make a project", cmdNew},
		{"generate", "compile templates and stylesheets to Go", cmdGenerate},
		{"run", "build and start a project with the development listener", cmdRun},
		{"apps", "list running apps", cmdApps},
		{"tools", "list the verbs of a running app", cmdTools},
		{"call", "call a verb with JSON arguments", cmdCall},
		{"query", "elements matching a selector", cmdVerb},
		{"click", "click an element or point", cmdVerb},
		{"double-click", "double-click an element or point", cmdVerb},
		{"hover", "move the pointer to an element or point", cmdVerb},
		{"tap", "tap an element or point", cmdVerb},
		{"swipe", "drag a finger over an element", cmdVerb},
		{"type", "type text", cmdVerb},
		{"press", "press a key or chord", cmdVerb},
		{"capture", "save a PNG of the window or an element", cmdVerb},
		{"wait", "wait for a condition", cmdVerb},
		{"mcp", "bridge MCP on standard input and output to an app", cmdMCP},
		{"build", "make an Android APK or an iOS Simulator app (phones)", cmdBuild},
		{"package", "package for Linux, Windows, macOS or the web", cmdPackage},
		{"install", "put a project or an AppImage in the user's launcher", cmdInstall},
		{"uninstall", "remove what install added", cmdUninstall},
		{"update-key", "make the key that signs update manifests", cmdUpdateKey},
		{"serve", "build the browser form and serve it on this machine", cmdServe},
		{"doctor", "say what this machine has and lacks for building and packaging", cmdDoctor},
	}
}

func main() {
	fi, err := os.Stdout.Stat()
	terminal := err == nil && fi.Mode()&os.ModeCharDevice != 0
	os.Exit(execute(&env{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, terminal: terminal}, os.Args[1:]))
}

// execute runs one command line and returns the exit status.
func execute(e *env, args []string) int {
	if len(args) == 0 {
		// Help that was asked for is output; a bare command line is a mistake.
		e.list(e.stderr)
		return exitUsage
	}
	switch args[0] {
	case "help", "--help", "-h":
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		e.help(name)
		return exitOK
	}
	run := cmdAnyVerb
	known := isAppVerb(args[0])
	for _, c := range commands {
		if c.name == args[0] {
			// The verb commands share one handler that needs the name.
			run, known = c.run, true
		}
	}
	if !known {
		return report(e, args[0], usagef("unknown command %q; run `oneapp help`", args[0]))
	}
	if wantsHelp(args) {
		e.help(args[0])
		return exitOK
	}
	return report(e, args[0], run(e, args))
}

func (e *env) list(w io.Writer) {
	fmt.Fprintln(w, "usage: oneapp <command> [arguments]\n\ncommands:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-13s %s\n", c.name, c.summary)
	}
	fmt.Fprintln(w, "\n`oneapp help <command>` shows a command's arguments.")
}

// forPeople are the commands a person runs rather than a program driving an
// app: in a terminal their failures are plain text.
var forPeople = []string{"new", "generate", "build", "package", "install", "uninstall", "update-key", "serve", "doctor"}

// report prints an error and maps it to an exit status. The error is one JSON
// object on standard output, so a script can read it; in a terminal, a usage
// mistake or the failure of a command a person runs is plain text on standard
// error instead.
func report(e *env, name string, err error) int {
	if err == nil {
		return exitOK
	}
	if err == errSilent {
		return exitFail // the verb's own error JSON is already on standard output
	}
	var code string
	status := exitFail
	var ue *usageError
	var ne *noAppError
	var fe *failError
	var pe *pack.Error
	switch {
	case errors.As(err, &ue):
		code, status = "usage", exitUsage
	case errors.As(err, &ne):
		code, status = "no_app", exitNoApp
	case errors.As(err, &fe):
		code = fe.code
	case errors.As(err, &pe):
		code = pe.Code
		if pe.Usage {
			status = exitUsage
		}
		err = errors.New(pe.Message)
	default:
		code = "error"
	}
	// What a signing tool said is for the person as well as for the caller
	// reading the JSON.
	if code == "sign_failed" {
		fmt.Fprintln(e.stderr, err)
	}
	if e.terminal && (status == exitUsage || slices.Contains(forPeople, name)) {
		fmt.Fprintf(e.stderr, "oneapp %s: %v\n", name, err)
		return status
	}
	b, _ := json.Marshal(map[string]any{"error": map[string]any{"code": code, "message": err.Error()}})
	fmt.Fprintln(e.stdout, string(b))
	return status
}

// printJSON writes v indented; a string holding JSON is re-indented.
func printJSON(w io.Writer, v any) error {
	var b []byte
	var err error
	if s, ok := v.(string); ok && json.Valid([]byte(s)) {
		var x any
		if err = json.Unmarshal([]byte(s), &x); err == nil {
			b, err = json.MarshalIndent(x, "", "  ")
		}
	} else {
		b, err = json.MarshalIndent(v, "", "  ")
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}
