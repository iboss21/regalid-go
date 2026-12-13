# regalid-go

Official Go client for [Regal ID](https://regalid.com) identity verification: create verification sessions, read results, run standalone checks and verify signed webhooks.

- Go 1.21+, standard library only
- MIT licence, version 0.1.0
- Module path `github.com/iboss21/regalid-go` is a **placeholder**: that repository does not exist yet. Until it does, use a `replace` directive pointing at this folder (below). See `sdks/PUBLISHING.md`.

## Install

```bash
go get github.com/iboss21/regalid-go@v0.1.0   # after the module repository is published
```

Before that:

```
// go.mod
require github.com/iboss21/regalid-go v0.1.0
replace github.com/iboss21/regalid-go => ../path/to/luckycheck/sdks/go
```

## Quickstart

### 1. Server: create a session

```go
rid := regalid.New(os.Getenv("REGALID_SECRET_KEY")) // rid_test_... or rid_live_...

s, err := rid.Sessions.Create(ctx, &regalid.SessionCreateParams{
	Reference: "user_42",                      // your own id, comes back in every webhook
	ReturnURL: "https://example.com/verified", // https only; ?regal_id=<id> is appended
})
if err != nil {
	return err
}
fmt.Println(s.ID, *s.URL) // send the person to *s.URL
```

### 2. Client: open the hosted flow

Redirect to the session URL, or open it in a modal with [`@regalid/js`](../js):

```html
<script src="https://regalid.com/sdk.js"></script>
<script>RegalID.open({ url: SESSION_URL, onFinished: (r) => console.log(r.id, r.status) });</script>
```

The client-side result is a hint. Confirm on the server with the webhook or `Sessions.Get`.

### 3. Server: verify the webhook

```go
import "github.com/iboss21/regalid-go/webhook"

func handler(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body) // the raw bytes, before any JSON decoding
	ev, err := webhook.ConstructEvent(raw, r.Header.Get(webhook.SignatureHeader), os.Getenv("REGALID_WEBHOOK_SECRET"))
	if err != nil {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	var s regalid.Session
	_ = json.Unmarshal(ev.Data, &s)
	if ev.Event == "session.finished" && s.Status == regalid.StatusApproved {
		// mark s.Reference as verified
	}
	w.WriteHeader(http.StatusOK)
}
```

`*webhook.SignatureError` has `Code`: `malformed_header`, `timestamp_out_of_tolerance` or `signature_mismatch`. Tolerance is 300 s; change it with `webhook.VerifyWithOptions(..., webhook.Options{Tolerance: ...})` (negative turns the check off).

## Reference

| Call | API |
| --- | --- |
| `Sessions.Create(ctx, *SessionCreateParams, ...RequestOption)` | `POST /v1/sessions` |
| `Sessions.Get(ctx, id)` | `GET /v1/sessions/{id}` |
| `Sessions.List(ctx, *SessionListParams{Status, Limit, Before})` | `GET /v1/sessions` |
| `Sessions.Iter(ctx, *SessionListParams)` (auto-paging: `for it.Next() { it.Session() }; it.Err()`) | `GET /v1/sessions` |
| `Sessions.Update(ctx, id, *SessionUpdateParams{Status, Note})` | `PATCH /v1/sessions/{id}` |
| `Sessions.Delete(ctx, id)` | `DELETE /v1/sessions/{id}` |
| `Sessions.Simulate(ctx, id, "approved")` (test mode) | `POST /v1/sessions/{id}/simulate` |
| `Workflows.List(ctx)` | `GET /v1/workflows` |
| `Sanctions.Screen(ctx, *SanctionsParams)` | `POST /v1/sanctions` |
| `Business.Verify(ctx, *BusinessParams)` | `POST /v1/business` |
| `AML.Screen(ctx, *AMLParams)` | `POST /v1/aml/screen` |
| `Checks.AgeBarcode(ctx, jpeg)` / `Checks.PassportMRZ(ctx, jpeg)` | `POST /v1/age/barcode`, `/v1/passport/mrz` |
| `Checks.FaceMatch(ctx, a, b)` | `POST /v1/face-match` |

Standalone checks return `regalid.Result` (`map[string]any`) because their shape depends on the check; `Session.Result` is a `json.RawMessage` for the same reason.

### Options

```go
rid := regalid.New(key,
	regalid.WithBaseURL("https://id.example.com"), // self-hosted engine
	regalid.WithHTTPClient(myClient),
	regalid.WithMaxRetries(2),
	regalid.WithTimeout(60*time.Second), // per attempt
)
```

### Retries and idempotency

Every POST carries an `Idempotency-Key` (random unless you pass `regalid.WithIdempotencyKey(k)`), reused across retries, so a retried create never makes two sessions. 409, 429, 5xx and network errors are retried with exponential backoff and jitter, honouring `Retry-After`.

### Errors

Every API failure is a `*regalid.APIError`:

```go
var e *regalid.APIError
if errors.As(err, &e) {
	switch e.Kind {
	case regalid.KindNotFound:           // 404
	case regalid.KindInsufficientCredit: // 402
	case regalid.KindRateLimit:          // 429, after retries
	}
	log.Println(e.Status, e.Message, e.RequestID)
}
```

Kinds: `invalid_request` (400, 422), `authentication` (401), `insufficient_credit` (402), `permission` (403), `not_found` (404), `conflict` (409), `rate_limit` (429), `api` (5xx), `connection` (no response). `regalid.IsNotFound(err)` is a shortcut.

## Tests

```bash
go test ./...                               # httptest servers + the shared webhook vectors
REGALID_IT=1 go test -run Integration -v .  # against a test engine, see sdks/testing
```
