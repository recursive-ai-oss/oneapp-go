package kit

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
)

// UpdateBanner states, for the State parameter. The zero value hides the banner.
const (
	UpdateHidden      UpdateState = ""
	UpdateAvailable   UpdateState = "available"
	UpdateDownloading UpdateState = "downloading"
	UpdateReady       UpdateState = "ready"
	UpdateFailed      UpdateState = "failed"
)

// UpdateBanner is the strip an app shows while it updates itself: a newer
// version is offered, is downloading, is ready to install, or a step failed.
// The component only shows the state; the app takes the next step in OnAction,
// which for an updater is Download, then Apply.
type UpdateBanner struct {
	oneui.Base
	// State is one of the Update constants; empty shows nothing.
	State UpdateState `oneui:"param"`
	// Version is the offered version.
	Version string `oneui:"param"`
	// Progress is the download's fraction, 0 to 1.
	Progress float64 `oneui:"param"`
	// Message says why a step failed.
	Message string `oneui:"param"`
	// OnAction is called by the banner's button: "Download", "Restart to
	// update" or "Try again".
	OnAction func() `oneui:"param"`
	// OnDismiss is called by "Later".
	OnDismiss func() `oneui:"param"`
}

// title is the banner's line of text.
func (u *UpdateBanner) title() string {
	v := u.Version
	if v != "" {
		v = " " + v
	}
	switch u.State {
	case UpdateAvailable:
		return "Version" + v + " is available."
	case UpdateDownloading:
		return "Downloading version" + v + "… " + u.percent()
	case UpdateReady:
		return "Version" + v + " is ready to install."
	case UpdateFailed:
		if u.Message != "" {
			// The updater's errors name their package, which the line already says.
			return "Update failed: " + strings.TrimPrefix(u.Message, "update: ")
		}
		return "Update failed."
	}
	return ""
}

// percent is the progress as text.
func (u *UpdateBanner) percent() string {
	return strconv.Itoa(int(min(max(u.Progress, 0), 1)*100)) + "%"
}

// actionLabel is the button's text; empty while there is nothing to press.
func (u *UpdateBanner) actionLabel() string {
	switch u.State {
	case UpdateAvailable:
		return "Download"
	case UpdateReady:
		return "Restart to update"
	case UpdateFailed:
		return "Try again"
	}
	return ""
}

func (u *UpdateBanner) act() {
	if u.OnAction != nil {
		u.OnAction()
	}
}

func (u *UpdateBanner) dismiss() {
	if u.OnDismiss != nil {
		u.OnDismiss()
	}
}

// now is the progress bar's aria-valuenow.
func (u *UpdateBanner) now() string { return strings.TrimSuffix(u.percent(), "%") }

// dismissable reports whether the banner shows its dismiss button.
func (u *UpdateBanner) dismissable() bool {
	return u.OnDismiss != nil && u.State != UpdateDownloading
}
