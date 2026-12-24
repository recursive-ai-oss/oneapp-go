package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"strings"
)

// bundleOf returns the application bundle that holds exe, or "".
func bundleOf(exe string) string {
	if i := strings.LastIndex(exe, ".app/Contents/MacOS/"); i > 0 {
		return exe[:i+len(".app")]
	}
	return ""
}

// bundleProgram is the program to start in the bundle that replaced this one:
// the executable of the same name. It is started directly, so that it can wait
// for this process to end as every restarted program does.
func bundleProgram(bundle string) string {
	exe, err := os.Executable()
	if err != nil {
		return bundle
	}
	return filepath.Join(bundle, "Contents", "MacOS", filepath.Base(exe))
}

// replaceBundle unpacks the checked download beside the bundle and puts the
// application in it in the bundle's place. The new one must have an intact
// signature, and where the running one was signed by a team, the same team's.
func replaceBundle(bundle, from string, f *manifest.File) error {
	fail := func(err error) error { return fmt.Errorf("%w: %w", ErrInstall, err) }
	work, err := os.MkdirTemp(filepath.Dir(bundle), ".update-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(work)
	archive := filepath.Join(work, "update.zip")
	if err := privateCopy(archive, from, f); err != nil {
		return fail(err)
	}
	// ditto keeps the modes and links a signature covers (ditto(1)).
	unpacked := filepath.Join(work, "new")
	if text, err := exec.Command("/usr/bin/ditto", "-x", "-k", archive, unpacked).CombinedOutput(); err != nil {
		return fail(fmt.Errorf("unpacking: %s", manifest.Clip(string(text))))
	}
	apps, err := filepath.Glob(filepath.Join(unpacked, "*.app"))
	if err != nil || len(apps) != 1 {
		return fail(fmt.Errorf("the archive does not hold one application"))
	}
	if text, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", apps[0]).CombinedOutput(); err != nil {
		return fail(fmt.Errorf("the new application's signature: %s", manifest.Clip(string(text))))
	}
	if team := teamOf(bundle); team != "" && teamOf(apps[0]) != team {
		return fail(fmt.Errorf("the new application is not signed by team %s", team))
	}
	old := filepath.Join(work, "old.app")
	if err := os.Rename(bundle, old); err != nil {
		return fail(err)
	}
	if err := os.Rename(apps[0], bundle); err != nil {
		_ = os.Rename(old, bundle)
		return fail(err)
	}
	return nil
}

// teamOf returns the signing team of a bundle, "" for an ad-hoc signature.
func teamOf(bundle string) string {
	text, err := exec.Command("/usr/bin/codesign", "--display", "--verbose=2", bundle).CombinedOutput()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(text), "\n") {
		if v, ok := strings.CutPrefix(line, "TeamIdentifier="); ok && v != "not set" {
			return v
		}
	}
	return ""
}
