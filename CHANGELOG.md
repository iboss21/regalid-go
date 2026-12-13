# Changelog

## 0.1.0 — 2026-12-13

First release.

- `regalid.New(key, options...)` with `WithBaseURL`, `WithHTTPClient`, `WithMaxRetries`, `WithTimeout`. Standard library only.
- Sessions: `Create`, `Get`, `List`, `Iter` (auto-paging), `Update`, `Delete`, `Simulate`. All methods take a `context.Context`.
- `Workflows.List`, `Sanctions.Screen`, `Business.Verify`, `AML.Screen`, `Checks.AgeBarcode / PassportMRZ / FaceMatch`.
- Automatic `Idempotency-Key` on every POST, reused across retries (`WithIdempotencyKey` to set your own).
- Retries on 409, 429, 5xx and network errors with exponential backoff and jitter, honouring `Retry-After`.
- `*APIError` with `Kind` (`errors.As`), status, the API's `detail` message and the raw body.
- Package `webhook`: `Verify` / `ConstructEvent`, constant-time HMAC-SHA256 check of `X-RegalID-Signature` with a 300 s tolerance; passes the shared cross-SDK vectors.
