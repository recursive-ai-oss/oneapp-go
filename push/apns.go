package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// APNsKey is the key Apple issues for token authentication (a .p8 file).
type APNsKey struct {
	// ID is the key's identifier and TeamID the developer team's.
	ID, TeamID string
	key        *ecdsa.PrivateKey
}

// ParseAPNsKey reads the PEM of a .p8 file with its key id and team id.
func ParseAPNsKey(p8 []byte, keyID, teamID string) (*APNsKey, error) {
	if keyID == "" || teamID == "" {
		return nil, fmt.Errorf("%w: an APNs key needs its key id and team id", ErrInvalid)
	}
	block, _ := pem.Decode(p8)
	if block == nil {
		return nil, fmt.Errorf("%w: not a PEM key", ErrInvalid)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		// The parser's message describes the bytes of a secret; leave it out.
		return nil, fmt.Errorf("%w: not a PKCS #8 private key", ErrInvalid)
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: an APNs key is a P-256 key", ErrInvalid)
	}
	return &APNsKey{ID: keyID, TeamID: teamID, key: ec}, nil
}

// String names the key without its secret.
func (k *APNsKey) String() string { return "APNs key " + k.ID + " of team " + k.TeamID }

// The addresses of Apple's provider API.
const (
	APNsProduction = "https://api.push.apple.com"
	APNsSandbox    = "https://api.sandbox.push.apple.com" // tokens of development builds
)

// Apple rejects a token older than an hour and renewals more often than every
// 20 minutes.
const (
	tokenLife    = 50 * time.Minute
	tokenRenewal = 20 * time.Minute
)

// APNs sends to Apple devices. It is safe for concurrent use; keep one per
// app and environment, for it reuses its connection and token.
type APNs struct {
	key   *APNsKey
	topic string
	o     Options

	mu     sync.Mutex
	token  string
	issued time.Time
}

// NewAPNs makes a client for the app with the bundle id topic. Options.BaseURL
// is [APNsProduction] unless set.
func NewAPNs(key *APNsKey, topic string, o Options) (*APNs, error) {
	if err := o.check(); err != nil {
		return nil, err
	}
	return &APNs{key: key, topic: topic, o: o.filled(APNsProduction)}, nil
}

var b64 = base64.RawURLEncoding

// jwt joins the signed parts of a JSON Web Token (RFC 7515).
func jwt(header, claims any, sign func(digest []byte) ([]byte, error)) (string, error) {
	h, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	c, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	s := b64.EncodeToString(h) + "." + b64.EncodeToString(c)
	digest := sha256.Sum256([]byte(s))
	sig, err := sign(digest[:])
	if err != nil {
		return "", fmt.Errorf("push: signing: %w", err)
	}
	return s + "." + b64.EncodeToString(sig), nil
}

// providerToken returns the cached token, or a new one. stale names a token
// the service refused as expired; it is replaced when old enough.
func (c *APNs) providerToken(stale string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.o.Now()
	age := now.Sub(c.issued)
	if c.token != "" && age < tokenLife && !(stale == c.token && age >= tokenRenewal) {
		return c.token, nil
	}
	t, err := jwt(map[string]string{"alg": "ES256", "kid": c.key.ID}, map[string]any{"iss": c.key.TeamID, "iat": now.Unix()},
		func(d []byte) ([]byte, error) {
			r, s, err := ecdsa.Sign(rand.Reader, c.key.key, d)
			if err != nil {
				return nil, err
			}
			// RFC 7518 section 3.4: r and s, 32 bytes each.
			sig := make([]byte, 64)
			r.FillBytes(sig[:32])
			s.FillBytes(sig[32:])
			return sig, nil
		})
	if err != nil {
		return "", err
	}
	c.token, c.issued = t, now
	return t, nil
}

var pushTypes = map[string]string{"alert": "alert", "background": "background", "voip": "voip", "complication": "complication",
	"file-provider": "fileprovider", "location": "location", "push-to-talk": "pushtotalk"}

func (c *APNs) payload(m *Message) ([]byte, error) {
	aps := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			aps[k] = v
		}
	}
	if m.silent() {
		aps["content-available"] = 1
	} else {
		alert := map[string]string{}
		for k, v := range map[string]string{"title": m.Title, "subtitle": m.APNs.Subtitle, "body": m.Body} {
			if v != "" {
				alert[k] = v
			}
		}
		aps["alert"] = alert
	}
	if m.Badge != nil {
		aps["badge"] = *m.Badge
	}
	set("sound", m.Sound)
	set("category", m.APNs.Category)
	set("thread-id", m.APNs.ThreadID)
	set("interruption-level", m.APNs.InterruptionLevel)
	if m.APNs.MutableContent {
		aps["mutable-content"] = 1
	}
	if m.APNs.RelevanceScore != nil {
		aps["relevance-score"] = *m.APNs.RelevanceScore
	}
	body := map[string]any{"aps": aps}
	for k, v := range m.Data {
		if k == "aps" {
			return nil, fmt.Errorf("%w: the data key %q is Apple's", ErrInvalid, k)
		}
		body[k] = v
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return b, nil
}

func isHex(s string) bool {
	if s == "" || len(s) > 512 {
		return false
	}
	return strings.Trim(s, "0123456789abcdefABCDEF") == ""
}

// Send implements [Sender]. A token that is not hexadecimal, a missing topic
// and a payload over Apple's limit are refused without a request.
func (c *APNs) Send(ctx context.Context, token string, m *Message) (Result, error) {
	if m == nil {
		return Result{}, fmt.Errorf("%w: no message", ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	kind := m.APNs.PushType
	if kind == "" {
		kind = "alert"
		if m.silent() {
			kind = "background"
		}
	}
	wire, ok := pushTypes[kind]
	if !ok {
		return Result{}, fmt.Errorf("%w: push type %q", ErrInvalid, kind)
	}
	priority := m.Priority
	if priority == PriorityDefault {
		priority = PriorityHigh
		if m.silent() {
			priority = PriorityNormal
		}
	}
	if kind == "background" && priority == PriorityHigh {
		return Result{}, fmt.Errorf("%w: a background push cannot have high priority", ErrInvalid)
	}
	body, err := c.payload(m)
	if err != nil {
		return Result{}, err
	}
	topic := c.topic
	if m.APNs.Topic != "" {
		topic = m.APNs.Topic
	}
	limit := 4096
	if kind == "voip" {
		limit = 5120
	}
	switch {
	case !isHex(token):
		return Result{Code: CodeBadDeviceToken}, nil
	case topic == "":
		return Result{Code: CodeMissingTopic}, nil
	case len(body) > limit:
		return Result{Code: CodePayloadTooLarge}, nil
	}
	header := map[string]string{"apns-push-type": wire, "apns-topic": topic, "apns-priority": "10"}
	if priority == PriorityNormal {
		header["apns-priority"] = "5"
	}
	if m.APNs.ID != "" {
		header["apns-id"] = m.APNs.ID
	}
	if m.CollapseKey != "" {
		header["apns-collapse-id"] = m.CollapseKey
	}
	switch {
	case !m.APNs.ExpiresAt.IsZero():
		header["apns-expiration"] = strconv.FormatInt(m.APNs.ExpiresAt.Unix(), 10)
	case m.TTL != nil && *m.TTL <= 0:
		header["apns-expiration"] = "0"
	case m.TTL != nil:
		header["apns-expiration"] = strconv.FormatInt(c.o.Now().Add(*m.TTL).Unix(), 10)
	}
	stale := ""
	for {
		jwtToken, err := c.providerToken(stale)
		if err != nil {
			return Result{}, err
		}
		header["authorization"] = "bearer " + jwtToken
		a, err := c.o.do(ctx, "POST", c.o.BaseURL+"/3/device/"+token, header, body)
		if err != nil {
			return Result{}, err
		}
		if a == nil {
			return Result{Code: CodeNetwork}, nil
		}
		r := apnsResult(a, c.o.Now())
		if r.Code == CodeExpiredProviderToken && stale == "" {
			if next, err := c.providerToken(jwtToken); err == nil && next != jwtToken {
				stale = jwtToken
				continue
			}
		}
		return r, nil
	}
}

// Apple, "Handling notification responses from APNs".
var apnsReasons = map[string]Code{
	"BadCollapseId": CodeBadCollapseID, "BadDeviceToken": CodeBadDeviceToken, "BadExpirationDate": CodeBadExpirationDate,
	"BadMessageId": CodeBadMessageID, "BadPriority": CodeBadPriority, "BadTopic": CodeBadTopic,
	"DeviceTokenNotForTopic": CodeDeviceTokenNotForTopic, "DuplicateHeaders": CodeBadRequest, "IdleTimeout": CodeIdleTimeout,
	"InvalidPushType": CodeInvalidPushType, "MissingDeviceToken": CodeBadRequest, "MissingTopic": CodeMissingTopic,
	"PayloadEmpty": CodePayloadEmpty, "TopicDisallowed": CodeTopicDisallowed, "BadCertificate": CodeForbidden,
	"BadCertificateEnvironment": CodeForbidden, "ExpiredProviderToken": CodeExpiredProviderToken, "Forbidden": CodeForbidden,
	"InvalidProviderToken": CodeInvalidProviderToken, "MissingProviderToken": CodeMissingProviderToken, "BadPath": CodeBadRequest,
	"MethodNotAllowed": CodeBadRequest, "ExpiredToken": CodeExpiredToken, "Unregistered": CodeUnregistered,
	"PayloadTooLarge": CodePayloadTooLarge, "TooManyProviderTokenUpdates": CodeTooManyProviderTokenUpdates,
	"TooManyRequests": CodeTooManyRequests, "InternalServerError": CodeInternalServerError,
	"ServiceUnavailable": CodeServiceUnavailable, "Shutdown": CodeServiceUnavailable,
	"UnrelatedKeyIdInToken": CodeInvalidProviderToken, "BadEnvironmentKeyIdInToken": CodeInvalidProviderToken,
}

func apnsResult(a *answer, now time.Time) Result {
	r := Result{Status: a.status, MessageID: a.header.Get("apns-id"), RetryAfter: retryAfter(a.header, now)}
	if a.status == 200 {
		return r
	}
	var body struct {
		Reason    string `json:"reason"`
		Timestamp int64  `json:"timestamp"`
	}
	_ = json.Unmarshal(a.body, &body) // an unreadable body is an unknown reason
	r.Reason = body.Reason
	var ok bool
	if r.Code, ok = apnsReasons[body.Reason]; !ok {
		r.Code = CodeUnknown
	}
	if body.Timestamp > 0 {
		r.TokenInvalidatedAt = time.UnixMilli(body.Timestamp)
	}
	return r
}
