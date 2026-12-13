package regalid

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTest(t *testing.T, h http.HandlerFunc, opts ...Option) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("rid_test_x", append([]Option{WithBaseURL(srv.URL)}, opts...)...)
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestCreateSendsAuthJSONAndIdempotency(t *testing.T) {
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/sessions" {
			t.Errorf("bad route %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer rid_test_x" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("bad headers %v", r.Header)
		}
		if r.Header.Get("Idempotency-Key") != "k1" {
			t.Errorf("idempotency key %q", r.Header.Get("Idempotency-Key"))
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b["reference"] != "u1" || b["checks"].([]any)[0] != "id" {
			t.Errorf("body %v", b)
		}
		w.Write([]byte(`{"id":"tst_1","url":"https://regalid.com/verify/tst_1","status":"created","mode":"test","checks":["id"],"expires_in_minutes":120}`))
	})
	s, err := c.Sessions.Create(context.Background(), &SessionCreateParams{Reference: "u1", Checks: []string{"id"}}, WithIdempotencyKey("k1"))
	if err != nil || s.ID != "tst_1" || *s.URL == "" || s.ExpiresInMinutes != 120 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestRetriesKeepSameIdempotencyKey(t *testing.T) {
	var mu sync.Mutex
	keys := []string{}
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		if n < 3 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader([]int{429, 503}[n-1])
			w.Write([]byte(`{"detail":"slow down"}`))
			return
		}
		w.Write([]byte(`{"id":"tst_2","status":"created"}`))
	})
	s, err := c.Sessions.Create(context.Background(), nil)
	if err != nil || s.ID != "tst_2" {
		t.Fatal(err)
	}
	if len(keys) != 3 || keys[0] == "" || keys[0] != keys[1] || keys[1] != keys[2] {
		t.Fatalf("keys %v", keys)
	}
}

func TestGivesUpAfterMaxRetries(t *testing.T) {
	n := 0
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		w.WriteHeader(500)
		w.Write([]byte(`{"detail":"Internal error. It has been logged."}`))
	}, WithMaxRetries(1))
	_, err := c.Sessions.Get(context.Background(), "x")
	var e *APIError
	if !errors.As(err, &e) || e.Kind != KindAPI || e.Status != 500 || n != 2 || !strings.Contains(e.Message, "Internal") {
		t.Fatalf("%v n=%d", err, n)
	}
}

func TestTypedErrorsNoRetry(t *testing.T) {
	cases := map[int]Kind{400: KindInvalidRequest, 401: KindAuthentication, 402: KindInsufficientCredit, 403: KindPermission, 404: KindNotFound, 422: KindInvalidRequest}
	for code, kind := range cases {
		n := 0
		c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
			n++
			w.WriteHeader(code)
			w.Write([]byte(`{"detail":"nope"}`))
		})
		_, err := c.Sessions.Get(context.Background(), "x")
		var e *APIError
		if !errors.As(err, &e) || e.Kind != kind || e.Message != "nope" || n != 1 {
			t.Fatalf("%d: %v n=%d", code, err, n)
		}
	}
}

func TestValidationDetailList(t *testing.T) {
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		w.Write([]byte(`{"detail":[{"loc":["body","a"],"msg":"field required"}]}`))
	})
	_, err := c.Checks.FaceMatch(context.Background(), []byte("a"), []byte("b"))
	var e *APIError
	if !errors.As(err, &e) || e.Message != "field required" {
		t.Fatal(err)
	}
}

func TestConnectionErrorRetried(t *testing.T) {
	c := New("k", WithBaseURL("http://127.0.0.1:1"), WithMaxRetries(2))
	c.sleep = func(context.Context, time.Duration) error { return nil }
	_, err := c.Workflows.List(context.Background())
	var e *APIError
	if !errors.As(err, &e) || e.Kind != KindConnection {
		t.Fatal(err)
	}
}

func TestTimeout(t *testing.T) {
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }, WithTimeout(50*time.Millisecond), WithMaxRetries(0))
	_, err := c.Sessions.Get(context.Background(), "x")
	var e *APIError
	if !errors.As(err, &e) || e.Kind != KindConnection {
		t.Fatal(err)
	}
}

func TestIterPages(t *testing.T) {
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("before") {
		case "":
			if r.URL.Query().Get("limit") != "2" || r.URL.Query().Get("status") != "approved" {
				t.Errorf("query %v", r.URL.Query())
			}
			w.Write([]byte(`{"data":[{"id":"s1"},{"id":"s2"}],"has_more":true}`))
		case "s2":
			w.Write([]byte(`{"data":[{"id":"s3"}],"has_more":false}`))
		default:
			t.Errorf("unexpected before")
		}
	})
	it := c.Sessions.Iter(context.Background(), &SessionListParams{Limit: 2, Status: "approved"})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Session().ID)
	}
	if it.Err() != nil || strings.Join(ids, ",") != "s1,s2,s3" {
		t.Fatalf("%v %v", ids, it.Err())
	}
}

func TestOtherEndpoints(t *testing.T) {
	seen := map[string]string{}
	c := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen[r.Method+" "+r.URL.Path] = r.Header.Get("Content-Type") + "|" + string(b)
		switch r.URL.Path {
		case "/v1/workflows":
			w.Write([]byte(`{"data":[{"id":7,"name":"KYC","version":2,"checks":["id"],"doc_types":["passport"],"default":true}]}`))
		case "/v1/face-match":
			w.Write([]byte(`{"ok":true,"distance":0.3,"threshold":0.5,"verdict":"match"}`))
		default:
			w.Write([]byte(`{"id":"x","ok":true,"purged":true,"status":"approved"}`))
		}
	})
	ctx := context.Background()
	wf, err := c.Workflows.List(ctx)
	if err != nil || len(wf) != 1 || wf[0].ID != 7 || !wf[0].Default {
		t.Fatal(wf, err)
	}
	if _, err := c.Sanctions.Screen(ctx, &SanctionsParams{Name: "John Doe", DOB: "1980-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Business.Verify(ctx, &BusinessParams{Name: "Acme", Country: "GB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AML.Screen(ctx, &AMLParams{Name: "John Doe"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Checks.AgeBarcode(ctx, []byte{0xff, 0xd8}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Checks.PassportMRZ(ctx, []byte{0xff, 0xd8}); err != nil {
		t.Fatal(err)
	}
	fm, err := c.Checks.FaceMatch(ctx, []byte("A"), []byte("B"))
	if err != nil || fm.Verdict != "match" {
		t.Fatal(err)
	}
	if _, err := c.Sessions.Update(ctx, "s1", &SessionUpdateParams{Status: "approved", Note: "ok"}); err != nil {
		t.Fatal(err)
	}
	if d, err := c.Sessions.Delete(ctx, "s1"); err != nil || !d.Purged {
		t.Fatal(err)
	}
	if _, err := c.Sessions.Simulate(ctx, "tst_1", "declined"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen["POST /v1/sanctions"], `"dob":"1980-01-01"`) || !strings.Contains(seen["PATCH /v1/sessions/s1"], `"status":"approved"`) ||
		!strings.HasPrefix(seen["POST /v1/age/barcode"], "application/octet-stream|") || !strings.HasPrefix(seen["POST /v1/face-match"], "multipart/form-data") ||
		!strings.Contains(seen["POST /v1/sessions/tst_1/simulate"], "declined") || seen["DELETE /v1/sessions/s1"] == "" {
		t.Fatalf("%v", seen)
	}
}
