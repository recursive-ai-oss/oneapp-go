package main

import (
	"fmt"
	"slices"
	"strings"
)

// usages holds what `oneapp help <command>` prints.
var usages = map[string]string{
	"new": `oneapp new [dir] [--name N] [--app-id ID] [--oneapp-version V] [--browser] [--force] [--no-generate]

Writes a project into dir (the current folder by default).
  --name N           the program's name; the folder's name by default
  --app-id ID        a reverse-DNS id such as org.example.app
  --oneapp-version V the version of the oneapp module to require
  --browser          add the files of the browser build
  --force            write over the files of a folder that is not empty
  --no-generate      do not resolve modules and run go generate`,
	"generate": `oneapp generate [-dir D] [-use IMPORT]...

Compiles the templates and stylesheets of one package to Go.
  -dir D       the package's folder; the current one by default
  -use IMPORT  a package whose components the templates use, such as
               recursiveai.org/go/oneapp/kit`,
	"run": `oneapp run [dir] [--headless] [--detach] [--tcp] [--timeout SECONDS] [-- app arguments]

Builds the project for development and starts it, with the listener that the
other commands talk to and reload of saved templates and stylesheets.
  --headless         no window and no GPU
  --detach           return once the app listens
  --tcp              listen on a loopback TCP port instead of a socket file
  --timeout SECONDS  how long the build and start may take (300)`,
	"apps":         `oneapp apps [--app TARGET]`,
	"tools":        `oneapp tools [--app TARGET]`,
	"call":         `oneapp call <verb> [json] [--window ID] [--timeout SECONDS] [--app TARGET]`,
	"query":        `oneapp query <selector> [--limit N] [--hovered] [--window ID] [--app TARGET]`,
	"click":        `oneapp click <selector> [--index N] [--button left|middle|right] (or --at X,Y)`,
	"double-click": `oneapp double-click <selector> [--index N] (or --at X,Y)`,
	"hover":        `oneapp hover <selector> (or --at X,Y)`,
	"tap":          `oneapp tap <selector> [--index N] (or --at X,Y)`,
	"swipe":        `oneapp swipe <selector> [--dx N] [--dy N] [--duration MS]`,
	"type":         `oneapp type <text> [--into <selector>] [--clear]`,
	"press":        `oneapp press <keys>`,
	"capture":      `oneapp capture [--selector S] [--source auto|window|gpu|raster] [--out FILE]`,
	"wait":         `oneapp wait <selector> [--until U] [--text T] [--contains T] [--timeout MS] (or --ms N)`,
	"mcp":          `oneapp mcp [--app TARGET]`,
	"build": `oneapp build --target android|ios-simulator <dir> [--arch arm64,amd64] [--output DIR] [--keystore FILE.pem]

For phones; a desktop program is built with go build or oneapp package.`,
	"package": `oneapp package <dir> --format deb|appimage|web|msix|app|dmg|zip
  [--rid linux-x64|linux-arm64|win-x64|win-arm64|osx-arm64] [--output DIR]
  [--configuration Release|Debug]
  Windows signing: [--publisher CN=Name] [--cert FILE.pfx | --cert-thumbprint HEX |
    --cloud-endpoint URL --cloud-account A --cloud-profile P] [--timestamp-url URL]
  Updates: [--update-manifest [--update-base URL] [--notes TEXT|@FILE] [--min-version V] [--update-key FILE]]
  macOS: [--identity NAME] [--entitlements FILE] [--notary-key FILE --notary-key-id ID
    --notary-issuer ID] [--no-notarize]`,
	"install":    `oneapp install <dir|file.AppImage> [--prefix DIR] [--configuration Release|Debug] [--unpackaged] [--dmg] [--dmg-out FILE] [signing flags as for package]`,
	"uninstall":  `oneapp uninstall <app id> [--prefix DIR]`,
	"update-key": `oneapp update-key [--force]`,
	"serve":      `oneapp serve [dir] [--port N]`,
	"doctor":     `oneapp doctor [--text] [--target desktop|package|browser]`,
}

// wantsHelp reports whether a command line asks for its command's help: -h or
// --help in the command's own part, or -h right after a verb that takes text.
func wantsHelp(args []string) bool {
	own := args[1:]
	if i := slices.Index(own, "--"); i >= 0 {
		own = own[:i]
	}
	if slices.Contains(own, "--help") || len(own) > 0 && own[0] == "-h" {
		return true
	}
	return !isAppVerb(args[0]) && args[0] != "type" && slices.Contains(own, "-h")
}

// help prints the usage of one command, or the list of them when the name is
// empty or has no usage of its own.
func (e *env) help(name string) {
	if u, ok := usages[name]; ok {
		for _, c := range commands {
			if c.name == name {
				fmt.Fprintf(e.stdout, "%s: %s\n\n", name, c.summary)
			}
		}
		if !strings.HasPrefix(u, "oneapp ") {
			u = "oneapp " + u
		}
		fmt.Fprintln(e.stdout, "usage: "+u)
		return
	}
	e.list(e.stdout)
	printVerbHelp(e)
}
