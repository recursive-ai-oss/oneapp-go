package update

import (
	"context"
	"fmt"

	"recursiveai.org/go/oneapp/internal/updhook"
)

// report is the updater's state as plain values, the form the development
// harness shows: {available, state, currentVersion, kind, managedBy,
// manifestUrl, hasPublicKey, progress, offer, error}.
func (u *Updater) report() map[string]any {
	s := u.Status()
	r := map[string]any{"available": true, "state": string(s.State), "currentVersion": s.CurrentVersion, "kind": s.Kind,
		"managedBy": s.ManagedBy, "manifestUrl": s.URL, "hasPublicKey": s.HasPublicKey, "progress": s.Progress, "offer": nil, "error": nil}
	if s.Offer != nil {
		r["offer"] = map[string]any{"version": s.Offer.Version, "notes": s.Offer.Notes, "size": s.Offer.Size}
	}
	if s.Err != nil {
		r["error"] = map[string]any{"code": code(s.Err), "message": s.Err.Error()}
	}
	return r
}

// beginStep starts the step named "check", "download" or "apply" in the
// background; follow it with OnChange or Status.
func (u *Updater) beginStep(step string) error {
	switch step {
	case "check":
		go u.Check(context.Background())
	case "download":
		go u.Download(context.Background())
	case "apply":
		go u.Apply(context.Background())
	default:
		return fmt.Errorf("update: unknown step %q; use check, download or apply", step)
	}
	return nil
}

func init() {
	updhook.Of = func(v any) (updhook.Hook, bool) {
		u, ok := v.(*Updater)
		if !ok {
			return updhook.Hook{}, false
		}
		return updhook.Hook{Report: u.report, Begin: u.beginStep}, true
	}
}
