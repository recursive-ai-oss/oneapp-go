package push

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ServiceAccount is a Google service-account key.
type ServiceAccount struct {
	// ProjectID, ClientEmail and TokenURI are read from the account file.
	ProjectID, ClientEmail, TokenURI string
	key                              *rsa.PrivateKey
}

// ParseServiceAccount reads the JSON key file of a service account. Its token
// address must be https.
func ParseServiceAccount(data []byte) (*ServiceAccount, error) {
	var f struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	bad := func(why string) (*ServiceAccount, error) {
		return nil, fmt.Errorf("%w: service account: %s", ErrInvalid, why)
	}
	if json.Unmarshal(data, &f) != nil {
		return bad("not JSON")
	}
	if f.Type != "service_account" || f.ProjectID == "" || f.ClientEmail == "" {
		return bad("not a service-account key file")
	}
	if u, err := url.Parse(f.TokenURI); err != nil || u.Scheme != "https" || u.Host == "" {
		return bad("the token address is not https")
	}
	block, _ := pem.Decode([]byte(f.PrivateKey))
	if block == nil {
		return bad("no private key")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	rk, ok := k.(*rsa.PrivateKey)
	if err != nil || !ok {
		return bad("not an RSA private key")
	}
	return &ServiceAccount{ProjectID: f.ProjectID, ClientEmail: f.ClientEmail, TokenURI: f.TokenURI, key: rk}, nil
}

// String names the account without its secret.
func (a *ServiceAccount) String() string { return "service account " + a.ClientEmail }

// FCMEndpoint is the address of Firebase Cloud Messaging.
const FCMEndpoint = "https://fcm.googleapis.com"

// FCM sends through Firebase Cloud Messaging. It is safe for concurrent use;
// keep one per project, for it reuses its connection and access token.
type FCM struct {
	// Project replaces the account's project.
	Project string
	// ValidateOnly asks the service to check messages without delivering.
	ValidateOnly bool

	account *ServiceAccount
	o       Options

	mu      sync.Mutex
	access  string
	expires time.Time
}

// NewFCM makes a client. Options.BaseURL is [FCMEndpoint] unless set.
func NewFCM(account *ServiceAccount, o Options) (*FCM, error) {
	if err := o.check(); err != nil {
		return nil, err
	}
	return &FCM{account: account, o: o.filled(FCMEndpoint)}, nil
}

// accessToken returns the cached token or exchanges a signed assertion for a
// new one (RFC 7523). refused names a token the service did not take. A nil
// result and nil error mean a token.
func (c *FCM) accessToken(ctx context.Context, refused string) (string, *Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.o.Now()
	if c.access != "" && c.access != refused && now.Before(c.expires) {
		return c.access, nil, nil
	}
	assertion, err := jwt(map[string]string{"alg": "RS256", "typ": "JWT"}, map[string]any{
		"iss": c.account.ClientEmail, "scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud": c.account.TokenURI, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()},
		func(d []byte) ([]byte, error) { return rsa.SignPKCS1v15(rand.Reader, c.account.key, crypto.SHA256, d) })
	if err != nil {
		return "", nil, err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	a, err := c.o.do(ctx, "POST", c.account.TokenURI, map[string]string{"content-type": "application/x-www-form-urlencoded"}, []byte(form.Encode()))
	if err != nil {
		return "", nil, err
	}
	if a == nil {
		return "", &Result{Code: CodeNetwork}, nil
	}
	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(a.body, &body)
	switch {
	case a.status >= 500:
		return "", &Result{Status: a.status, Code: CodeServiceUnavailable}, nil
	case a.status != 200 || body.AccessToken == "":
		return "", &Result{Status: a.status, Code: CodeUnauthenticated, Reason: body.Error,
			Detail: strings.TrimSpace(body.Error + " " + body.Description)}, nil
	}
	life := time.Duration(max(0, min(body.ExpiresIn, 24*3600))) * time.Second
	c.access, c.expires = body.AccessToken, now.Add(life-time.Minute)
	return c.access, nil, nil
}

func (c *FCM) body(token string, m *Message) ([]byte, error) {
	for k := range m.Data {
		if k == "from" || k == "message_type" || strings.HasPrefix(k, "google") || strings.HasPrefix(k, "gcm") {
			return nil, fmt.Errorf("%w: the data key %q is reserved", ErrInvalid, k)
		}
	}
	msg := map[string]any{"token": token}
	strs := func(pairs ...string) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(pairs); i += 2 {
			if pairs[i+1] != "" {
				out[pairs[i]] = pairs[i+1]
			}
		}
		return out
	}
	android := strs("collapse_key", m.CollapseKey)
	if len(m.Data) > 0 {
		msg["data"] = m.Data
	}
	if !m.silent() {
		msg["notification"] = strs("title", m.Title, "body", m.Body, "image", m.FCM.ImageURL)
		if n := strs("channel_id", m.FCM.ChannelID, "icon", m.FCM.Icon, "color", m.FCM.Color, "tag", m.FCM.Tag, "sound", m.Sound); len(n) > 0 {
			android["notification"] = n
		}
	}
	switch m.Priority {
	case PriorityHigh:
		android["priority"] = "HIGH"
	case PriorityNormal:
		android["priority"] = "NORMAL"
	}
	if m.TTL != nil {
		android["ttl"] = fmt.Sprintf("%ds", int64(max(0, *m.TTL)/time.Second))
	}
	if len(android) > 0 {
		msg["android"] = android
	}
	root := map[string]any{"message": msg}
	if c.ValidateOnly {
		root["validate_only"] = true
	}
	b, err := json.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return b, nil
}

// Send implements [Sender].
func (c *FCM) Send(ctx context.Context, token string, m *Message) (Result, error) {
	if m == nil || token == "" {
		return Result{}, fmt.Errorf("%w: a message and a token are needed", ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	body, err := c.body(token, m)
	if err != nil {
		return Result{}, err
	}
	project := c.Project
	if project == "" {
		project = c.account.ProjectID
	}
	refused := ""
	for {
		access, failed, err := c.accessToken(ctx, refused)
		if err != nil {
			return Result{}, err
		}
		if failed != nil {
			return *failed, nil
		}
		a, err := c.o.do(ctx, "POST", c.o.BaseURL+"/v1/projects/"+url.PathEscape(project)+"/messages:send",
			map[string]string{"authorization": "Bearer " + access, "content-type": "application/json"}, body)
		if err != nil {
			return Result{}, err
		}
		if a == nil {
			return Result{Code: CodeNetwork}, nil
		}
		r := fcmResult(a, c.o.Now())
		if r.Code == CodeUnauthenticated && refused == "" {
			refused = access
			continue
		}
		return r, nil
	}
}

// FCM HTTP v1: ErrorCode, then the canonical google.rpc.Code.
var fcmCodes = map[string]Code{
	"INVALID_ARGUMENT": CodeInvalidArgument, "UNREGISTERED": CodeUnregistered, "SENDER_ID_MISMATCH": CodeSenderIDMismatch,
	"QUOTA_EXCEEDED": CodeQuotaExceeded, "UNAVAILABLE": CodeServiceUnavailable, "INTERNAL": CodeInternalServerError,
	"THIRD_PARTY_AUTH_ERROR": CodeThirdPartyAuthError, "PERMISSION_DENIED": CodePermissionDenied, "NOT_FOUND": CodeNotFound,
	"UNAUTHENTICATED": CodeUnauthenticated, "RESOURCE_EXHAUSTED": CodeQuotaExceeded,
}

func fcmResult(a *answer, now time.Time) Result {
	r := Result{Status: a.status, RetryAfter: retryAfter(a.header, now)}
	var body struct {
		Name  string `json:"name"`
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(a.body, &body)
	if a.status == 200 {
		r.MessageID = body.Name
		return r
	}
	r.Reason, r.Detail = body.Error.Status, body.Error.Message
	for _, d := range body.Error.Details {
		if _, ok := fcmCodes[d.ErrorCode]; ok {
			r.Reason = d.ErrorCode
			break
		}
	}
	var ok bool
	if r.Code, ok = fcmCodes[r.Reason]; !ok {
		r.Code = CodeUnknown
	}
	return r
}
