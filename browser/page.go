package browser

import (
	"errors"
	"fmt"
	"net/url"

	"recursiveai.org/go/oneplatform/share"
)

// ErrAppID is returned for local storage without an app id.
var ErrAppID = errors.New("browser: local storage needs an app id")

// checkShare applies the rules of a share request: those of
// share.Request.Validate, an http or https address and files held in memory.
func checkShare(r share.Request) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.URL != "" {
		if u, err := url.Parse(r.URL); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("%w: %q is not an http or https address", share.ErrInvalid, r.URL)
		}
	}
	for _, f := range r.Files {
		if f.Path != "" {
			return fmt.Errorf("%w: a page has no file paths: give %q as bytes", share.ErrInvalid, f.Name)
		}
	}
	return nil
}
