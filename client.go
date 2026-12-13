// Package regalid is the official Go client for the Regal ID identity verification API (https://regalid.com).
//
// Module path github.com/iboss21/regalid-go is a placeholder until that repository exists.
package regalid

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Version of this SDK.
const Version = "0.1.0"

// DefaultBaseURL is the hosted Regal ID API.
const DefaultBaseURL = "https://regalid.com"

// Client talks to the Regal ID API. Create one with New and reuse it.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
	timeout    time.Duration
	sleep      func(context.Context, time.Duration) error

	Sessions  *SessionsService
	Workflows *WorkflowsService
	Sanctions *SanctionsService
	Business  *BusinessService
	Checks    *ChecksService
	AML       *AMLService
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at a self-hosted engine.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient uses your own *http.Client (proxies, transports, tracing).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithMaxRetries sets how many times a failed request is retried (default 2).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithTimeout sets the per-attempt timeout (default 60 s).
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// New returns a client for the given secret key (rid_test_... or rid_live_...).
func New(apiKey string, opts ...Option) *Client {
	c := &Client{apiKey: apiKey, baseURL: DefaultBaseURL, httpClient: &http.Client{}, maxRetries: 2, timeout: 60 * time.Second, sleep: sleepCtx}
	for _, o := range opts {
		o(c)
	}
	c.Sessions = &SessionsService{c}
	c.Workflows = &WorkflowsService{c}
	c.Sanctions = &SanctionsService{c}
	c.Business = &BusinessService{c}
	c.Checks = &ChecksService{c}
	c.AML = &AMLService{c}
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// RequestOption tunes one call.
type RequestOption func(*reqConf)

type reqConf struct{ idempotencyKey string }

// WithIdempotencyKey sets the Idempotency-Key header. Without it, POST requests get a random key that is reused on retries.
func WithIdempotencyKey(k string) RequestOption { return func(r *reqConf) { r.idempotencyKey = k } }

// NewIdempotencyKey returns a random key.
func NewIdempotencyKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "rid-go-" + hex.EncodeToString(b)
}

type body struct {
	data        []byte
	contentType string
}

func jsonBody(v any) (*body, error) {
	if v == nil {
		v = map[string]any{}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &body{b, "application/json"}, nil
}

func retryable(status int) bool { return status == 409 || status == 429 || status >= 500 }

func (c *Client) backoff(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if s, err := strconv.ParseFloat(retryAfter, 64); err == nil && s >= 0 {
			return time.Duration(math.Min(s, 60) * float64(time.Second))
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			if d := time.Until(t); d > 0 && d < time.Minute {
				return d
			}
		}
	}
	base := 500 * time.Millisecond * time.Duration(1<<attempt)
	if base > 8*time.Second {
		base = 8 * time.Second
	}
	return base/2 + time.Duration(mrand.Int63n(int64(base/2)+1))
}

// do performs a request with retries and decodes a JSON response into out (if not nil).
func (c *Client) do(ctx context.Context, method, path string, q url.Values, b *body, out any, opts ...RequestOption) error {
	rc := reqConf{}
	for _, o := range opts {
		o(&rc)
	}
	if method == http.MethodPost && rc.idempotencyKey == "" {
		rc.idempotencyKey = NewIdempotencyKey()
	}
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var lastErr error
	for attempt := 0; ; attempt++ {
		status, hdr, raw, err := c.once(ctx, method, u, b, rc.idempotencyKey)
		if err == nil && status < 300 {
			if out == nil || len(raw) == 0 {
				return nil
			}
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("regalid: decode response: %w", err)
			}
			return nil
		}
		retryAfter := ""
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = &APIError{Kind: KindConnection, Message: err.Error(), Err: err}
		} else {
			lastErr = newAPIError(status, hdr, raw)
			retryAfter = hdr.Get("Retry-After")
			if !retryable(status) {
				return lastErr
			}
		}
		if attempt >= c.maxRetries {
			return lastErr
		}
		if err := c.sleep(ctx, c.backoff(attempt, retryAfter)); err != nil {
			return err
		}
	}
}

func (c *Client) once(ctx context.Context, method, u string, b *body, idem string) (int, http.Header, []byte, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	var rd io.Reader
	if b != nil {
		rd = bytes.NewReader(b.data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "regalid-go/"+Version)
	if b != nil {
		req.Header.Set("Content-Type", b.contentType)
	}
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, resp.Header, raw, nil
}

// Kind classifies an APIError.
type Kind string

const (
	KindInvalidRequest     Kind = "invalid_request"     // 400, 422
	KindAuthentication     Kind = "authentication"      // 401
	KindInsufficientCredit Kind = "insufficient_credit" // 402
	KindPermission         Kind = "permission"          // 403
	KindNotFound           Kind = "not_found"           // 404
	KindConflict           Kind = "conflict"            // 409
	KindRateLimit          Kind = "rate_limit"          // 429
	KindAPI                Kind = "api"                 // 5xx and others
	KindConnection         Kind = "connection"          // network failure, no response
)

// APIError is returned for every failed call. Use errors.As to inspect it.
type APIError struct {
	Kind       Kind
	Status     int
	Message    string // the API's "detail"
	RequestID  string
	RetryAfter string
	Body       []byte
	Err        error
}

func (e *APIError) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("regalid: %s: %s", e.Kind, e.Message)
	}
	return fmt.Sprintf("regalid: %d %s: %s", e.Status, e.Kind, e.Message)
}

func (e *APIError) Unwrap() error { return e.Err }

// IsNotFound reports whether err is a 404 from the API.
func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Kind == KindNotFound
}

func kindOf(status int) Kind {
	switch {
	case status == 400 || status == 422:
		return KindInvalidRequest
	case status == 401:
		return KindAuthentication
	case status == 402:
		return KindInsufficientCredit
	case status == 403:
		return KindPermission
	case status == 404:
		return KindNotFound
	case status == 409:
		return KindConflict
	case status == 429:
		return KindRateLimit
	}
	return KindAPI
}

func newAPIError(status int, hdr http.Header, raw []byte) *APIError {
	msg := http.StatusText(status)
	var j struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(raw, &j) == nil && len(j.Detail) > 0 {
		var s string
		if json.Unmarshal(j.Detail, &s) == nil {
			msg = s
		} else {
			var list []struct {
				Msg string `json:"msg"`
				Loc []any  `json:"loc"`
			}
			if json.Unmarshal(j.Detail, &list) == nil && len(list) > 0 {
				parts := make([]string, 0, len(list))
				for _, l := range list {
					parts = append(parts, l.Msg)
				}
				msg = strings.Join(parts, "; ")
			} else {
				msg = string(j.Detail)
			}
		}
	}
	return &APIError{Kind: kindOf(status), Status: status, Message: msg, RequestID: hdr.Get("X-Request-Id"), RetryAfter: hdr.Get("Retry-After"), Body: raw}
}
