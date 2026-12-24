package update

import (
	"errors"

	"recursiveai.org/go/oneapp/internal/manifest"
	"recursiveai.org/go/oneapp/internal/updatecode"
)

// The reasons an update step is refused. Test with errors.Is.
var (
	// ErrNotConfigured: the build has no update address or no version.
	ErrNotConfigured = errors.New("update: the build has no update address")
	// ErrNoPublicKey: there is no key to check a manifest with.
	ErrNoPublicKey = manifest.ErrNoPublicKey
	// ErrBadSignature: the manifest is not signed by the key, or was changed.
	ErrBadSignature = manifest.ErrBadSignature
	// ErrBadManifest: the manifest is malformed or over its limits.
	ErrBadManifest = manifest.ErrBadManifest
	// ErrWrongApp: the manifest is for another application.
	ErrWrongApp = errors.New("update: the manifest is for another application")
	// ErrDowngrade: the manifest offers an older version.
	ErrDowngrade = errors.New("update: the manifest offers an older version")
	// ErrBelowMinimum: the running version is too old to update in place.
	ErrBelowMinimum = errors.New("update: this version is too old to update itself; install the new one by hand")
	// ErrNoFile: the release has no file for this system and processor.
	ErrNoFile = errors.New("update: the release has no file for this system")
	// ErrDownloadMismatch: the downloaded file's size or SHA-256 differs from the manifest.
	ErrDownloadMismatch = errors.New("update: the download does not match the manifest")
	// ErrDownloadFailed: the file could not be fetched whole. The part received
	// is kept. Such an error also matches ErrNetwork.
	ErrDownloadFailed = errors.New("update: the download failed")
	// ErrNetwork: the server could not be reached or answered with an error.
	ErrNetwork = errors.New("update: network error")
	// ErrInstall: the new version could not be put in place; the old one is unchanged.
	ErrInstall = errors.New("update: the new version could not be installed")
	// ErrManagedElsewhere: a package manager or store owns the installation.
	ErrManagedElsewhere = errors.New("update: this installation is updated by its package manager")
	// ErrUnsupported: the program cannot replace this kind of installation.
	ErrUnsupported = errors.New("update: applying is not supported for this installation")
	// ErrNotReady: the step needs an earlier one (Check before Download, Download before Apply).
	ErrNotReady = errors.New("update: nothing is ready for this step")
	// ErrBusy: another step is still running.
	ErrBusy = errors.New("update: another update step is running")
)

var codes = []struct {
	err  error
	name string
}{
	{ErrNotConfigured, "NotConfigured"}, {ErrNoPublicKey, "NoPublicKey"}, {ErrBadSignature, "BadSignature"},
	{ErrBadManifest, "BadManifest"}, {ErrWrongApp, "WrongApp"}, {ErrDowngrade, "Downgrade"}, {ErrBelowMinimum, "BelowMinimum"},
	{ErrNoFile, "NoFileForThisSystem"}, {ErrDownloadMismatch, "DownloadMismatch"},
	{ErrDownloadFailed, "DownloadFailed"}, {ErrNetwork, "Network"},
	{ErrInstall, "InstallRefused"}, {ErrManagedElsewhere, "ManagedElsewhere"}, {ErrUnsupported, "Unsupported"},
	{ErrNotReady, "NotReady"}, {ErrBusy, "Busy"},
}

func init() { updatecode.Of = code }

// code returns the short name of an update error ("DownloadMismatch"), "Failed"
// for any other error and "" for nil.
func code(err error) string {
	if err == nil {
		return ""
	}
	for _, c := range codes {
		if errors.Is(err, c.err) {
			return c.name
		}
	}
	return "Failed"
}
