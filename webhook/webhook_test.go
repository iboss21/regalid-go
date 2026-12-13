package webhook

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

type vector struct {
	Name      string  `json:"name"`
	Secret    string  `json:"secret"`
	Body      string  `json:"body"`
	Header    string  `json:"header"`
	Now       int64   `json:"now"`
	Tolerance int64   `json:"tolerance"`
	Valid     bool    `json:"valid"`
	Error     *string `json:"error"`
}

func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/webhook-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Vectors []vector }
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) != 21 {
		t.Fatalf("want 21 vectors, got %d", len(f.Vectors))
	}
	for _, v := range f.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			tol := time.Duration(v.Tolerance) * time.Second
			if v.Tolerance == 0 {
				tol = -1
			}
			err := VerifyWithOptions([]byte(v.Body), v.Header, v.Secret, Options{Tolerance: tol, Now: func() time.Time { return time.Unix(v.Now, 0) }})
			if v.Valid {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			var se *SignatureError
			if !errors.As(err, &se) {
				t.Fatalf("want SignatureError, got %v", err)
			}
			if se.Code != *v.Error {
				t.Fatalf("want %s, got %s", *v.Error, se.Code)
			}
		})
	}
}

func TestConstructEvent(t *testing.T) {
	raw, _ := os.ReadFile("../../testdata/webhook-vectors.json")
	var f struct{ Vectors []vector }
	_ = json.Unmarshal(raw, &f)
	v := f.Vectors[0]
	e, err := ConstructEventWithOptions([]byte(v.Body), v.Header, v.Secret, Options{Now: func() time.Time { return time.Unix(v.Now, 0) }})
	if err != nil || e.Event != "session.approved" || len(e.Data) == 0 {
		t.Fatalf("bad event %+v %v", e, err)
	}
}
