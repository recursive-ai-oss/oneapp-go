package push_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/push"
)

func ExampleCode_Advice() {
	for _, e := range []push.Code{push.CodeUnregistered, push.CodeTooManyRequests, push.CodeBadTopic} {
		fmt.Println(e, e.Advice())
	}
	// Output:
	// unregistered remove-token
	// too-many-requests retry-later
	// bad-topic fix-request
}

func key(t *testing.T) *push.APNsKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	p, err := push.ParseAPNsKey(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), "KID", "TEAM")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A token Apple calls expired is renewed and the message sent again, once, and
// only when the token is old enough to be renewed.
func TestAPNsRenewsAnExpiredTokenOnce(t *testing.T) {
	var tokens []string
	expired := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens = append(tokens, r.Header.Get("authorization"))
		if expired {
			w.WriteHeader(403)
			fmt.Fprint(w, `{"reason":"ExpiredProviderToken"}`)
		}
	}))
	defer srv.Close()
	now := time.Unix(1000000, 0)
	c, err := push.NewAPNs(key(t), "org.example", push.Options{BaseURL: srv.URL, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	send := func() push.Result {
		r, err := c.Send(context.Background(), "ab12", &push.Message{Title: "t"})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	send()
	expired = true
	if r := send(); r.Code != push.CodeExpiredProviderToken || len(tokens) != 2 {
		t.Fatalf("a new token was renewed: %v after %d requests", r.Code, len(tokens))
	}
	now = now.Add(25 * time.Minute)
	if r := send(); r.Code != push.CodeExpiredProviderToken || len(tokens) != 4 || tokens[2] == tokens[3] {
		t.Fatalf("an old token: %v after %d requests", r.Code, len(tokens))
	}
}

func TestMisuseIsAnErrorAndSendsNothing(t *testing.T) {
	c, err := push.NewAPNs(key(t), "org.example", push.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []*push.Message{nil, {Data: map[string]string{"aps": "x"}}, {Priority: push.PriorityHigh}} {
		if _, err := c.Send(context.Background(), "ab12", m); !errors.Is(err, push.ErrInvalid) {
			t.Errorf("%+v: %v", m, err)
		}
	}
	if r, err := c.Send(context.Background(), "ab12", &push.Message{Title: "t"}); err != nil || r.Code != push.CodeNetwork {
		t.Errorf("nobody listening: %v %v", r.Code, err)
	}
}
