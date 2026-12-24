package kit

import "testing"

func TestUpdateBannerFailure(t *testing.T) {
	b := &UpdateBanner{State: UpdateFailed, Message: "update: the download does not match the manifest"}
	if got := b.title(); got != "Update failed: the download does not match the manifest" {
		t.Fatal(got)
	}
	if b.actionLabel() != "Try again" {
		t.Fatal(b.actionLabel())
	}
}
