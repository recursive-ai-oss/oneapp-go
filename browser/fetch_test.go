package browser

import (
	"context"
	"errors"
	"testing"
)

func fake(status int, body string) Fetcher {
	return FetcherFunc(func(_ context.Context, r *Request) (*Response, error) {
		return &Response{Status: status, Body: body, Header: map[string]string{"content-type": "application/json"}}, nil
	})
}

func TestGetJSON(t *testing.T) {
	defer SetFetcher(nil)
	type thing struct {
		Name  string   `json:"name"`
		Items []string `json:"items"`
	}
	SetFetcher(fake(200, `{"name":"kit","items":["a","b"]}`))
	got, err := GetJSON[thing](context.Background(), "/x")
	if err != nil || got.Name != "kit" || len(got.Items) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestGetJSONErrorsCarryTheResponse(t *testing.T) {
	defer SetFetcher(nil)
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{{"status", 500, `{}`}, {"body", 200, "not json"}} {
		SetFetcher(fake(c.status, c.body))
		_, err := GetJSON[map[string]any](context.Background(), "/x")
		var fe *FetchError
		if !errors.As(err, &fe) || fe.Response == nil || fe.Response.Status != c.status {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

func TestPostJSONSendsTheBody(t *testing.T) {
	defer SetFetcher(nil)
	var seen *Request
	SetFetcher(FetcherFunc(func(_ context.Context, r *Request) (*Response, error) {
		seen = r
		return &Response{Status: 200, Body: `{"ok":true}`}, nil
	}))
	out, err := PostJSON[map[string]bool](context.Background(), "/p", struct {
		N int `json:"n"`
	}{5})
	if err != nil || !out["ok"] {
		t.Fatalf("out %v, err %v", out, err)
	}
	if seen.Method != "POST" || seen.Body != `{"n":5}` || seen.Header["content-type"] != "application/json" {
		t.Errorf("request %+v", seen)
	}
}

func TestSendNilRequest(t *testing.T) {
	if _, err := Send(context.Background(), nil); err == nil {
		t.Fatal("nil request accepted")
	}
}
