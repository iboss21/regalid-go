// Package webhook verifies Regal ID webhook signatures.
//
// Header X-RegalID-Signature: "t=<unix seconds>,v1=<hex>", where
// v1 = hex(HMAC-SHA256(secret, t + "." + rawBody)). This matches engine/server.py sign().
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// SignatureHeader is the HTTP header that carries the signature.
const SignatureHeader = "X-RegalID-Signature"

// DefaultTolerance is the largest accepted distance between the signature timestamp and the clock.
const DefaultTolerance = 300 * time.Second

// Error codes.
const (
	CodeMalformedHeader  = "malformed_header"
	CodeTimestampOutside = "timestamp_out_of_tolerance"
	CodeMismatch         = "signature_mismatch"
)

// SignatureError is returned when a webhook fails verification. Code is one of the Code* constants.
type SignatureError struct {
	Code    string
	Message string
}

func (e *SignatureError) Error() string { return "regalid webhook: " + e.Code + ": " + e.Message }

// Event is a decoded webhook body.
type Event struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// Options tunes verification. Zero value: 300 s tolerance, current clock.
type Options struct {
	// Tolerance in seconds-precision duration. Negative means "no timestamp check". Zero means DefaultTolerance.
	Tolerance time.Duration
	// Now returns the current time (for tests).
	Now func() time.Time
}

// Verify checks the signature with a 300 s tolerance against the current clock.
func Verify(payload []byte, header, secret string) error {
	return VerifyWithOptions(payload, header, secret, Options{})
}

// VerifyWithOptions checks the signature with custom tolerance or clock.
func VerifyWithOptions(payload []byte, header, secret string, o Options) error {
	tol := o.Tolerance
	if tol == 0 {
		tol = DefaultTolerance
	}
	now := time.Now()
	if o.Now != nil {
		now = o.Now()
	}
	var ts string
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts = v
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if ts == "" || len(sigs) == 0 {
		return &SignatureError{CodeMalformedHeader, "header must contain t and v1"}
	}
	t, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return &SignatureError{CodeMalformedHeader, "t is not a unix timestamp"}
	}
	if tol > 0 {
		d := now.Unix() - t
		if d < 0 {
			d = -d
		}
		if d > int64(tol/time.Second) {
			return &SignatureError{CodeTimestampOutside, "timestamp is outside the tolerance"}
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(payload)
	want := []byte(hex.EncodeToString(mac.Sum(nil)))
	ok := false
	for _, s := range sigs {
		if hmac.Equal([]byte(s), want) {
			ok = true
		}
	}
	if !ok {
		return &SignatureError{CodeMismatch, "no v1 signature matches"}
	}
	return nil
}

// ConstructEvent verifies the signature, then decodes the body into an Event.
func ConstructEvent(payload []byte, header, secret string) (*Event, error) {
	return ConstructEventWithOptions(payload, header, secret, Options{})
}

// ConstructEventWithOptions is ConstructEvent with custom options.
func ConstructEventWithOptions(payload []byte, header, secret string, o Options) (*Event, error) {
	if err := VerifyWithOptions(payload, header, secret, o); err != nil {
		return nil, err
	}
	var e Event
	if err := json.Unmarshal(payload, &e); err != nil {
		return nil, err
	}
	return &e, nil
}
