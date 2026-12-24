package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"recursiveai.org/go/oneapp/internal/pack"
)

func cmdPackage(e *env, args []string) error {
	p, err := flags([]string{"no-aot", "no-notarize", "update-manifest"}, append([]string{"update-base", "notes", "min-version", "update-key", "format", "output", "rid", "configuration", "publisher", "cert", "cert-thumbprint", "timestamp-url", "cloud-endpoint", "cloud-account", "cloud-profile"}, macFlagNames...)).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) != 1 {
		return usagef("usage: oneapp package <dir> --format deb|appimage|web|msix|app|dmg|zip [--rid linux-x64|linux-arm64|win-x64|win-arm64|osx-arm64] [--output DIR] [--configuration Release|Debug] [--publisher CN=Name] [--cert FILE.pfx | --cert-thumbprint HEX | --cloud-endpoint URL --cloud-account A --cloud-profile P] [--timestamp-url URL] [--update-manifest [--update-base URL] [--notes TEXT|@FILE] [--min-version V] [--update-key FILE]] [macOS: --identity NAME --entitlements FILE --notary-key FILE --notary-key-id ID --notary-issuer ID --no-notarize]")
	}
	debug, err := debugConfig(p.flag["configuration"])
	if err != nil {
		return err
	}
	// --no-aot is accepted for scripts written for other OneApp tools: a Go
	// program is always a native build, so there is nothing to switch off.
	res, err := pack.Package(context.Background(), pack.PackageOptions{Dir: p.pos[0], Format: p.flag["format"], Output: p.flag["output"], RID: p.flag["rid"], Debug: debug, Signing: signingFlags(p), Mac: macOptions(p),
		Manifest: pack.ManifestOptions{Write: p.set["update-manifest"], Base: p.flag["update-base"], Notes: p.flag["notes"], MinVersion: p.flag["min-version"], Key: p.flag["update-key"]}})
	if err != nil {
		return err
	}
	for _, n := range res.Notes {
		fmt.Fprintln(e.stderr, "note: "+n)
	}
	return printJSON(e.stdout, res)
}

func cmdUpdateKey(e *env, args []string) error {
	p, err := flags([]string{"force"}, nil).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) != 0 {
		return usagef("usage: oneapp update-key [--force]")
	}
	res, err := pack.UpdateKey(p.set["force"])
	if err != nil {
		return err
	}
	// One line, so a script can take the last line of the output.
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(e.stdout, string(b))
	return err
}

// unquotePublisher puts back the quotes a shell took from a value with a comma:
// Windows PowerShell 5 passes CN="Name, LLC" on as CN=Name, LLC, which would
// read as two attributes. A publisher whose first attribute is followed by a
// piece with no "=" is one value.
func unquotePublisher(s string) string {
	if s == "" || !strings.Contains(s, ",") {
		return s
	}
	parts := strings.Split(s, ",")
	if len(parts) == 2 && !strings.Contains(parts[1], "=") && strings.Count(parts[0], "=") == 1 {
		name, val, _ := strings.Cut(s, "=")
		return name + `="` + strings.TrimSpace(val) + `"`
	}
	return s
}

func debugConfig(c string) (bool, error) {
	switch strings.ToLower(c) {
	case "", "release":
		return false, nil
	case "debug":
		return true, nil
	}
	return false, usagef("--configuration is Release or Debug, not %q", c)
}

func cmdInstall(e *env, args []string) error {
	p, err := flags([]string{"no-aot", "unpackaged", "dmg", "no-notarize"}, append([]string{"prefix", "configuration", "publisher", "cert", "cert-thumbprint", "timestamp-url", "cloud-endpoint", "cloud-account", "cloud-profile"}, macFlagNames...)).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) != 1 {
		return usagef("usage: oneapp install <dir|file.AppImage> [--prefix DIR] [--configuration Release|Debug] [--unpackaged] [--dmg] [--dmg-out FILE] [signing flags as for package]")
	}
	debug, err := debugConfig(p.flag["configuration"])
	if err != nil {
		return err
	}
	res, err := pack.Install(context.Background(), pack.InstallOptions{Dir: p.pos[0], Prefix: p.flag["prefix"], Debug: debug, Unpackaged: p.set["unpackaged"], Signing: signingFlags(p), Mac: macOptions(p)})
	if err != nil {
		return err
	}
	return printJSON(e.stdout, res)
}

func cmdUninstall(e *env, args []string) error {
	p, err := flags(nil, []string{"prefix"}).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) != 1 {
		return usagef("usage: oneapp uninstall <app id> [--prefix DIR]")
	}
	res, err := pack.Uninstall(p.pos[0], p.flag["prefix"])
	if err != nil {
		return err
	}
	return printJSON(e.stdout, res)
}

// macFlagNames are the flags with a value that only macOS packaging reads.
var macFlagNames = []string{"dmg-out", "identity", "entitlements", "notary-key", "notary-key-id", "notary-issuer"}

func macOptions(p *parsed) pack.MacOptions {
	return pack.MacOptions{DMG: p.set["dmg"], DMGOut: p.flag["dmg-out"], Identity: p.flag["identity"], Entitlements: p.flag["entitlements"],
		NotaryKey: p.flag["notary-key"], NotaryKeyID: p.flag["notary-key-id"], NotaryIssuer: p.flag["notary-issuer"], NoNotarize: p.set["no-notarize"]}
}

// signingFlags reads the signing settings of a command line.
func signingFlags(p *parsed) pack.SigningFlags {
	return pack.SigningFlags{Publisher: unquotePublisher(p.flag["publisher"]), Cert: p.flag["cert"], Thumbprint: p.flag["cert-thumbprint"], TimestampURL: p.flag["timestamp-url"],
		CloudEndpoint: p.flag["cloud-endpoint"], CloudAccount: p.flag["cloud-account"], CloudProfile: p.flag["cloud-profile"]}
}
