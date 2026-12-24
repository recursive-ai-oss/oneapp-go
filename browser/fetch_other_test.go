//go:build !(js && wasm)

package browser

import (
	"context"
	"errors"
	"testing"
)

func TestNoPageMeansNoResponse(t *testing.T) {
	SetFetcher(nil)
	_, err := Send(context.Background(), &Request{URL: "/x"})
	var fe *FetchError
	if !errors.As(err, &fe) || fe.Response != nil {
		t.Fatalf("err = %v", err)
	}
}
