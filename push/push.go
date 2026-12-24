// Package push sends notifications to phones from an app's server: Apple's
// provider API (APNs) and Firebase Cloud Messaging (the HTTP v1 API).
//
// A refusal by the service, a lost connection and a timeout are all a
// [Result] with an [Code]; the returned error is for misuse (a bad message),
// for a key that cannot sign and for a cancelled context. Nothing here needs a
// window, and the package never reads the environment or writes a file.
package push

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrInvalid is matched by the error for a message or a key that breaks a
// rule.
var ErrInvalid = errors.New("push: invalid")

// Priority is how urgently a message is delivered.
type Priority uint8

// The priorities. PriorityDefault is high for a message that shows something
// and normal for a silent one.
const (
	PriorityDefault Priority = iota
	PriorityNormal
	PriorityHigh
)

// Message is one notification. A message with no Title and no Body is silent:
// it only wakes the app with its Data.
type Message struct {
	// Title and Body are what the notification shows.
	Title, Body string
	// Data are the app's own keys.
	Data map[string]string
	// Badge is the number on the app's icon (APNs); nil leaves it.
	Badge *int
	Sound string
	// CollapseKey makes a later message replace an earlier one.
	CollapseKey string
	// TTL is how long the service keeps trying; nil is the service's default
	// and zero means deliver now or drop.
	TTL      *time.Duration
	Priority Priority
	APNs     APNsOptions
	FCM      FCMOptions
}

func (m *Message) silent() bool { return m.Title == "" && m.Body == "" }

// APNsOptions is what only Apple's service has.
type APNsOptions struct {
	// ID identifies the notification (a UUID).
	ID string
	// Topic replaces the client's topic.
	Topic string
	// PushType is "alert", "background", "voip", "complication",
	// "file-provider", "location" or "push-to-talk"; empty chooses alert or
	// background from the message.
	PushType string
	// ExpiresAt wins over Message.TTL.
	ExpiresAt          time.Time
	Subtitle, Category string
	ThreadID           string
	// InterruptionLevel is "passive", "active", "time-sensitive" or
	// "critical".
	InterruptionLevel string
	MutableContent    bool
	RelevanceScore    *float64
}

// FCMOptions is what only Firebase has: the Android notification.
type FCMOptions struct {
	// ChannelID, Icon, Color, Tag and ImageURL are the fields of the same names
	// in Android's notification; empty ones are left to the service.
	ChannelID, Icon, Color, Tag, ImageURL string
}

// Code says why a message was not accepted.
type Code uint8

// The codes. Their names (see String) follow the services' reasons.
const (
	CodeNone Code = iota
	CodeUnknown
	CodeNetwork
	CodeBadDeviceToken
	CodeUnregistered
	CodeExpiredToken
	CodeTooManyRequests
	CodeQuotaExceeded
	CodeInternalServerError
	CodeServiceUnavailable
	CodeIdleTimeout
	CodeTooManyProviderTokenUpdates
	CodeExpiredProviderToken
	CodeThirdPartyAuthError
	CodeInvalidProviderToken
	CodeMissingProviderToken
	CodeTopicDisallowed
	CodeForbidden
	CodeUnauthenticated
	CodePermissionDenied
	CodeSenderIDMismatch
	CodePayloadTooLarge
	CodeDeviceTokenNotForTopic
	CodeBadTopic
	CodeMissingTopic
	CodeInvalidPushType
	CodeBadPriority
	CodeBadExpirationDate
	CodeBadCollapseID
	CodeBadMessageID
	CodePayloadEmpty
	CodeBadRequest
	CodeInvalidArgument
	CodeNotFound

	numCodes
)

var codeNames = [numCodes]string{"none", "unknown", "network", "bad-device-token", "unregistered", "expired-token", "too-many-requests",
	"quota-exceeded", "internal-server-error", "service-unavailable", "idle-timeout", "too-many-provider-token-updates",
	"expired-provider-token", "third-party-auth-error", "invalid-provider-token", "missing-provider-token", "topic-disallowed", "forbidden",
	"unauthenticated", "permission-denied", "sender-id-mismatch", "payload-too-large", "device-token-not-for-topic", "bad-topic",
	"missing-topic", "invalid-push-type", "bad-priority", "bad-expiration-date", "bad-collapse-id", "bad-message-id", "payload-empty",
	"bad-request", "invalid-argument", "not-found"}

// String returns the name, in lower case with hyphens.
func (e Code) String() string {
	if e < numCodes {
		return codeNames[e]
	}
	return "unknown"
}

// Codes lists every Code, CodeNone first.
func Codes() []Code {
	out := make([]Code, numCodes)
	for i := range out {
		out[i] = Code(i)
	}
	return out
}

// Advice says what a server should do after a result.
type Advice uint8

// The advice.
const (
	NoAdvice       Advice = iota
	RemoveToken           // delete the device token
	RetryLater            // send again with growing delays
	FixCredentials        // the key, account or project is wrong
	FixRequest            // this message or token is wrong
)

// String returns "none", "remove-token", "retry-later", "fix-credentials" or
// "fix-request".
func (a Advice) String() string {
	return [...]string{"none", "remove-token", "retry-later", "fix-credentials", "fix-request"}[a%5]
}

// Advice returns what to do about e.
func (e Code) Advice() Advice {
	switch e {
	case CodeNone:
		return NoAdvice
	case CodeBadDeviceToken, CodeUnregistered, CodeExpiredToken:
		return RemoveToken
	case CodeNetwork, CodeTooManyRequests, CodeQuotaExceeded, CodeInternalServerError, CodeServiceUnavailable, CodeIdleTimeout,
		CodeTooManyProviderTokenUpdates, CodeExpiredProviderToken, CodeThirdPartyAuthError:
		return RetryLater
	case CodeInvalidProviderToken, CodeMissingProviderToken, CodeTopicDisallowed, CodeForbidden, CodeUnauthenticated, CodePermissionDenied, CodeSenderIDMismatch:
		return FixCredentials
	}
	return FixRequest
}

// Result is the service's answer to one message.
type Result struct {
	// Status is the HTTP status, zero when no answer came.
	Status int
	Code   Code
	// Reason is the service's own word for the error, and Detail more text.
	Reason, Detail string
	// MessageID is apns-id, or FCM's projects/…/messages/….
	MessageID string
	// RetryAfter is what the service asked for, zero when it did not.
	RetryAfter time.Duration
	// TokenInvalidatedAt is when APNs says an unregistered token stopped
	// being valid.
	TokenInvalidatedAt time.Time
}

// Succeeded reports whether the service accepted the message.
func (r Result) Succeeded() bool { return r.Code == CodeNone }

// Advice returns what to do next.
func (r Result) Advice() Advice { return r.Code.Advice() }

// Sender is what both clients are.
type Sender interface {
	// Send sends one message to one device token.
	Send(ctx context.Context, token string, m *Message) (Result, error)
}

// Options adjust a client. The zero value is ready to use.
type Options struct {
	// HTTPClient sends the requests; nil is a client of the package's own
	// that speaks HTTP/2.
	HTTPClient *http.Client
	// BaseURL replaces the service's address, for a proxy or a test server.
	BaseURL string
	// Timeout bounds one request; zero is 30 seconds.
	Timeout time.Duration
	// Now is the clock that ages credentials; nil is time.Now.
	Now func() time.Time
}

// check refuses what no default stands in for.
func (o Options) check() error {
	if o.Timeout < 0 {
		return fmt.Errorf("%w: a timeout of %v", ErrInvalid, o.Timeout)
	}
	return nil
}

func (o Options) filled(base string) Options {
	if o.HTTPClient == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		o.HTTPClient = &http.Client{Transport: t}
	}
	if o.BaseURL == "" {
		o.BaseURL = base
	}
	o.BaseURL = strings.TrimRight(o.BaseURL, "/")
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

const maxAnswer = 64 << 10

type answer struct {
	status int
	header http.Header
	body   []byte
}

// do sends one request and reads a bounded answer. A failure of the
// connection is (nil, nil); a cancelled ctx is its error.
func (o *Options) do(ctx context.Context, method, url string, header map[string]string, body []byte) (*answer, error) {
	rctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, method, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := o.HTTPClient.Do(req)
	if err != nil {
		return nil, ctx.Err()
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, ctx.Err()
	}
	return &answer{res.StatusCode, res.Header, b}, nil
}

func retryAfter(h http.Header, now time.Time) time.Duration {
	v := h.Get("Retry-After")
	if n, err := strconv.ParseUint(v, 10, 31); err == nil {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}
