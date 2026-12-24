// Package mobilebuild turns a Go program into an Android APK or an iOS
// Simulator app with the Go toolchain alone: CGO_ENABLED=0, no NDK, no Android
// SDK and no Xcode. The program links a loader for its platform; this package
// does the part of the build the Go linker does not.
//
//   - Android: the program is linked as a position-independent executable and
//     rewritten as libmain.so (so.go); the package writes the compiled
//     manifest (axml.go), the archive and its signature (apk.go).
//   - iOS Simulator: the program is linked for macOS with the iOS standard
//     library and the image is marked for the simulator and signed again
//     (macho.go); the package writes the bundle around it.
//
// The only program it runs is the go command. The builds depend on details of
// the Go runtime (see blockBionicSignals and signalStackOverlay); each checks
// what it changes and fails on a release that differs.
package mobilebuild

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Targets.
const (
	Android      = "android"
	IOSSimulator = "ios-simulator"
)

// Options says what to build.
type Options struct {
	Target string
	// Dir is the folder of the program's main package.
	Dir string
	// Output is the folder the result is written to.
	Output string
	// ID is the application id, Name the name under the icon and Version a
	// dotted version such as 1.2.0.
	ID, Name, Version string
	// Arches lists GOARCH values. The default is arm64 and amd64 for Android
	// (one APK holds both) and arm64 for the iOS Simulator, which takes one.
	Arches []string
	// Keystore is the PEM file holding the APK signing key and certificate; a
	// debug key is made there if the file does not exist.
	Keystore string
}

var (
	androidID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	iosID     = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
)

// Build builds the app and returns the path of the APK or .app folder.
func Build(ctx context.Context, o Options) (string, error) {
	if o.Name == "" {
		o.Name = o.ID
	}
	if o.Version == "" {
		o.Version = "1.0.0"
	}
	if strings.ContainsAny(o.Name, "/\\\x00") || o.Name == "." || o.Name == ".." {
		return "", fmt.Errorf("the name %q cannot be a file name", o.Name)
	}
	version, err := goEnv(ctx, o.Dir, "GOVERSION")
	if err != nil {
		return "", err
	}
	if err := checkGoVersion(version); err != nil && !checkingNewGo {
		return "", err
	}
	if err := os.MkdirAll(o.Output, 0o755); err != nil {
		return "", err
	}
	output, err := filepath.Abs(o.Output)
	if err != nil {
		return "", err
	}
	o.Output = output
	tmp, err := os.MkdirTemp("", "oneapp-mobile-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	switch o.Target {
	case Android:
		return buildAndroid(ctx, o, tmp)
	case IOSSimulator:
		return buildSimulator(ctx, o, tmp)
	}
	return "", fmt.Errorf("unknown target %q: it is %s or %s", o.Target, Android, IOSSimulator)
}

// goBuild links the program and returns the executable's bytes.
func goBuild(ctx context.Context, dir, out, goos, goarch, tag string, args ...string) ([]byte, error) {
	args = append([]string{"build", "-tags", tag, "-trimpath", "-o", out}, args...)
	cmd := exec.CommandContext(ctx, "go", append(args, ".")...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build for %s/%s: %v\n%s", tag, goarch, err, msg)
	}
	return os.ReadFile(out)
}

var androidABIs = map[string]string{"arm64": "arm64-v8a", "amd64": "x86_64"}

func buildAndroid(ctx context.Context, o Options, tmp string) (string, error) {
	if !androidID.MatchString(o.ID) {
		return "", fmt.Errorf("%q is not an Android application id: dot-separated names that start with a letter, of letters, digits and _", o.ID)
	}
	if len(o.Arches) == 0 {
		o.Arches = []string{"arm64", "amd64"}
	}
	if o.Keystore == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		o.Keystore = filepath.Join(cache, "oneapp", "android-debug.pem")
	}
	files := []apkFile{{name: "AndroidManifest.xml", data: binaryXML(manifest(o))}}
	for _, arch := range o.Arches {
		abi := androidABIs[arch]
		if abi == "" {
			return "", fmt.Errorf("no Android ABI for GOARCH %q: it is arm64 or amd64", arch)
		}
		// GOOS=linux with the android tag: the standard library's Android
		// code, and internal linking on both architectures. Segments align to
		// 16 KB, the largest page size Android devices use.
		exe, err := goBuild(ctx, o.Dir, filepath.Join(tmp, arch), "linux", arch, "android",
			"-buildmode=pie", "-ldflags=-w -R=0x4000")
		if err != nil {
			return "", err
		}
		so, err := sharedObject(exe, "libmain.so")
		if err != nil {
			return "", fmt.Errorf("%s: %w", arch, err)
		}
		files = append(files, apkFile{name: "lib/" + abi + "/libmain.so", data: so, align: 0x4000})
	}
	unsigned, err := zipAPK(files)
	if err != nil {
		return "", err
	}
	key, err := loadSigningKey(o.Keystore)
	if err != nil {
		return "", err
	}
	apk, err := sign(unsigned, key)
	if err != nil {
		return "", err
	}
	path := filepath.Join(o.Output, o.Name+".apk")
	return path, os.WriteFile(path, apk, 0o644)
}

// manifest describes a debuggable app that is one NativeActivity loading
// libmain.so, with no Java code of its own. The numbers beside attribute names
// are their android.R.attr values.
func manifest(o Options) xmlElement {
	const (
		theme             = 0x01010000
		label             = 0x01010001
		name              = 0x01010003
		hasCode           = 0x0101000c
		debuggable        = 0x0101000f
		exported          = 0x01010010
		configChanges     = 0x0101001f
		value             = 0x01010024
		minSDK            = 0x0101020c
		versionCode       = 0x0101021b
		versionName       = 0x0101021c
		targetSDK         = 0x01010270
		extractNativeLibs = 0x010104ea
	)
	// Changes the activity handles itself, so that rotating or resizing does
	// not restart it: every android:configChanges flag but mcc and mnc.
	const handled = 0x40001ffc
	// android.R.style.Theme_NoTitleBar.
	const noTitleBar = 0x01030006
	intent := xmlElement{name: "intent-filter", children: []xmlElement{
		{name: "action", attrs: []xmlAttr{stringAttr("name", name, "android.intent.action.MAIN")}},
		{name: "category", attrs: []xmlAttr{stringAttr("name", name, "android.intent.category.LAUNCHER")}},
	}}
	activity := xmlElement{name: "activity",
		attrs: []xmlAttr{
			stringAttr("name", name, "android.app.NativeActivity"),
			boolAttr("exported", exported, true),
			{name: "configChanges", id: configChanges, typ: typeHex, value: handled},
		},
		children: []xmlElement{
			{name: "meta-data", attrs: []xmlAttr{
				stringAttr("name", name, "android.app.lib_name"), stringAttr("value", value, "main")}},
			intent,
		}}
	code := 0
	parts := strings.SplitN(o.Version, ".", 4)
	for i := range 3 {
		n := 0
		if i < len(parts) {
			n, _ = strconv.Atoi(parts[i])
		}
		code = code*1000 + min(max(n, 0), 999)
	}
	return xmlElement{name: "manifest",
		attrs: []xmlAttr{
			{name: "versionCode", id: versionCode, typ: typeInt, value: uint32(max(code, 1))},
			stringAttr("versionName", versionName, o.Version),
			stringAttr("package", 0, o.ID),
		},
		children: []xmlElement{
			{name: "uses-sdk", attrs: []xmlAttr{
				{name: "minSdkVersion", id: minSDK, typ: typeInt, value: 29},
				{name: "targetSdkVersion", id: targetSDK, typ: typeInt, value: 35},
			}},
			{name: "application",
				attrs: []xmlAttr{
					{name: "theme", id: theme, typ: typeReference, value: noTitleBar},
					stringAttr("label", label, o.Name),
					boolAttr("hasCode", hasCode, false),
					boolAttr("debuggable", debuggable, true),
					boolAttr("extractNativeLibs", extractNativeLibs, false),
				},
				children: []xmlElement{activity}},
		}}
}

// The oldest iOS the simulator image declares, as major<<16 | minor<<8.
const minIOS = 17 << 16

func buildSimulator(ctx context.Context, o Options, tmp string) (string, error) {
	if !iosID.MatchString(o.ID) {
		return "", fmt.Errorf("%q is not a bundle identifier: dot-separated names of letters, digits and -", o.ID)
	}
	if len(o.Arches) == 0 {
		o.Arches = []string{"arm64"}
	}
	if len(o.Arches) != 1 {
		return "", fmt.Errorf("a simulator app holds one architecture, not %d", len(o.Arches))
	}
	overlay, err := signalStackOverlay(ctx, o.Dir, tmp)
	if err != nil {
		return "", err
	}
	exe, err := goBuild(ctx, o.Dir, filepath.Join(tmp, "app"), "darwin", o.Arches[0], "ios", "-ldflags=-w", "-overlay="+overlay)
	if err != nil {
		return "", err
	}
	image, err := simulatorImage(exe, o.ID, minIOS)
	if err != nil {
		return "", err
	}
	app := filepath.Join(o.Output, o.Name+".app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(app, "app"), image, 0o755); err != nil {
		return "", err
	}
	return app, os.WriteFile(filepath.Join(app, "Info.plist"), infoPlist(o), 0o644)
}

// signalStackOverlay returns a go build -overlay file that lets the runtime
// use alternate signal stacks. With the ios tag, GOOS=darwin compiles the
// runtime's Go code for iOS and its assembly for macOS. The Go code then
// installs no signal stack on arm64, as suits a phone, but the macOS assembly
// cannot do without one: the first fault or preemption signal would hang the
// program. The simulator supports signal stacks, so the two conditions that
// skip them are made true. A runtime written otherwise fails the build.
func signalStackOverlay(ctx context.Context, dir, tmp string) (string, error) {
	root, err := goEnv(ctx, dir, "GOROOT")
	if err != nil {
		return "", err
	}
	original := filepath.Join(root, "src", "runtime", "os_darwin.go")
	source, err := os.ReadFile(original)
	if err != nil {
		return "", err
	}
	const skip = `!(GOOS == "ios" && GOARCH == "arm64")`
	if strings.Count(string(source), skip) != 2 {
		return "", errors.New("this Go release sets up signal stacks differently: the simulator build does not support it")
	}
	patched := filepath.Join(tmp, "os_darwin.go")
	if err := os.WriteFile(patched, []byte(strings.ReplaceAll(string(source), skip, "true")), 0o644); err != nil {
		return "", err
	}
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{original: patched}})
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(tmp, "overlay.json")
	return overlay, os.WriteFile(overlay, data, 0o644)
}

// infoPlist adopts the UIScene life cycle with the loader's scene delegate.
func infoPlist(o Options) []byte {
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>app</string>
<key>CFBundleIdentifier</key><string>%s</string>
<key>CFBundleName</key><string>%s</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>%s</string>
<key>CFBundleVersion</key><string>%s</string>
<key>CFBundleSupportedPlatforms</key><array><string>iPhoneSimulator</string></array>
<key>DTPlatformName</key><string>iphonesimulator</string>
<key>LSRequiresIPhoneOS</key><true/>
<key>MinimumOSVersion</key><string>%d.0</string>
<key>UIDeviceFamily</key><array><integer>1</integer><integer>2</integer></array>
<key>UILaunchScreen</key><dict/>
<key>UIApplicationSceneManifest</key><dict>
 <key>UIApplicationSupportsMultipleScenes</key><false/>
 <key>UISceneConfigurations</key><dict>
  <key>UIWindowSceneSessionRoleApplication</key><array><dict>
   <key>UISceneConfigurationName</key><string>default</string>
   <key>UISceneDelegateClassName</key><string>OneSceneDelegate</string>
  </dict></array>
 </dict>
</dict>
</dict></plist>
`, esc(o.ID), esc(o.Name), esc(o.Version), esc(o.Version), minIOS>>16)
}
