package regalid_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	regalid "github.com/iboss21/regalid-go"
	"github.com/iboss21/regalid-go/webhook"
)

// TestIntegration runs against a real engine (sdks/testing/up.sh). Skipped unless REGALID_IT=1.
func TestIntegration(t *testing.T) {
	if os.Getenv("REGALID_IT") != "1" {
		t.Skip("set REGALID_IT=1 to run against a test engine")
	}
	ctx := context.Background()
	c := regalid.New(os.Getenv("REGALID_TEST_KEY"), regalid.WithBaseURL(os.Getenv("REGALID_BASE_URL")))
	ref := fmt.Sprintf("it-go-%d", rand.Int63())
	idem := regalid.NewIdempotencyKey()
	s1, err := c.Sessions.Create(ctx, &regalid.SessionCreateParams{Reference: ref, Checks: []string{"id"}}, regalid.WithIdempotencyKey(idem))
	if err != nil {
		t.Fatal("create:", err)
	}
	if !strings.HasPrefix(s1.ID, "tst_") || s1.Mode != "test" {
		t.Fatalf("created %+v", s1)
	}
	s2, err := c.Sessions.Create(ctx, &regalid.SessionCreateParams{Reference: ref, Checks: []string{"id"}}, regalid.WithIdempotencyKey(idem))
	if err != nil || s2.ID != s1.ID {
		t.Fatalf("idempotent replay: %v %v vs %v", err, s2, s1.ID)
	}
	got, err := c.Sessions.Get(ctx, s1.ID)
	if err != nil || got.Status != "created" || got.Reference == nil || *got.Reference != ref {
		t.Fatalf("get %+v %v", got, err)
	}
	l, err := c.Sessions.List(ctx, &regalid.SessionListParams{Limit: 5})
	found := false
	for _, s := range l.Data {
		found = found || s.ID == s1.ID
	}
	if err != nil || !found {
		t.Fatalf("list: %v found=%v", err, found)
	}
	wf, err := c.Workflows.List(ctx)
	if err != nil || len(wf) < 1 {
		t.Fatalf("workflows %v %v", wf, err)
	}
	_, err = c.Sessions.Get(ctx, "tst_does_not_exist")
	var ae *regalid.APIError
	if !errors.As(err, &ae) || ae.Kind != regalid.KindNotFound {
		t.Fatalf("want not found, got %v", err)
	}
	sim, err := c.Sessions.Simulate(ctx, s1.ID, "approved")
	if err != nil || sim.Status != "approved" {
		t.Fatalf("simulate %+v %v", sim, err)
	}
	body, header := waitHook(t, s1.ID)
	secret := os.Getenv("REGALID_WEBHOOK_SECRET")
	ev, err := webhook.ConstructEvent(body, header, secret)
	if err != nil {
		t.Fatal("engine-signed webhook did not verify:", err)
	}
	var data regalid.Session
	if err := json.Unmarshal(ev.Data, &data); err != nil || data.ID != s1.ID || ev.Event != "session.finished" {
		t.Fatalf("event %+v %v", ev, err)
	}
	var se *webhook.SignatureError
	if err := webhook.Verify(body, header, "whsec_wrong"); !errors.As(err, &se) || se.Code != webhook.CodeMismatch {
		t.Fatalf("wrong secret: %v", err)
	}
	t.Logf("session %s created, replayed, fetched, listed, simulated; webhook verified", s1.ID)
}

func waitHook(t *testing.T, sid string) ([]byte, string) {
	dir := os.Getenv("REGALID_HOOK_DIR")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			var h struct {
				Headers map[string]string `json:"headers"`
				Body    string            `json:"body_b64"`
			}
			if json.Unmarshal(raw, &h) != nil || h.Headers["x-regalid-event"] != "session.finished" {
				continue
			}
			b, _ := base64.StdEncoding.DecodeString(h.Body)
			if strings.Contains(string(b), sid) {
				return b, h.Headers["x-regalid-signature"]
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("no session.finished webhook for", sid)
	return nil, ""
}
