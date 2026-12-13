package regalid

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
)

// SessionsService covers /v1/sessions.
type SessionsService struct{ c *Client }

// Create starts a verification session. A random Idempotency-Key is sent unless you pass WithIdempotencyKey.
func (s *SessionsService) Create(ctx context.Context, p *SessionCreateParams, opts ...RequestOption) (*CreatedSession, error) {
	if p == nil {
		p = &SessionCreateParams{}
	}
	b, err := jsonBody(p)
	if err != nil {
		return nil, err
	}
	var out CreatedSession
	return &out, s.c.do(ctx, http.MethodPost, "/v1/sessions", nil, b, &out, opts...)
}

// Get returns one session with its result.
func (s *SessionsService) Get(ctx context.Context, id string) (*Session, error) {
	var out Session
	return &out, s.c.do(ctx, http.MethodGet, "/v1/sessions/"+url.PathEscape(id), nil, nil, &out)
}

// List returns one page of sessions, newest first (without results).
func (s *SessionsService) List(ctx context.Context, p *SessionListParams) (*SessionList, error) {
	q := url.Values{}
	if p != nil {
		if p.Status != "" {
			q.Set("status", p.Status)
		}
		if p.Limit > 0 {
			q.Set("limit", strconv.Itoa(p.Limit))
		}
		if p.Before != "" {
			q.Set("before", p.Before)
		}
	}
	var out SessionList
	return &out, s.c.do(ctx, http.MethodGet, "/v1/sessions", q, nil, &out)
}

// Iter walks every session matching p across pages. Call Next until it returns false, then check Err.
func (s *SessionsService) Iter(ctx context.Context, p *SessionListParams) *SessionIter {
	cp := SessionListParams{}
	if p != nil {
		cp = *p
	}
	return &SessionIter{svc: s, ctx: ctx, p: cp, more: true}
}

// SessionIter is an auto-paging iterator over sessions.
type SessionIter struct {
	svc  *SessionsService
	ctx  context.Context
	p    SessionListParams
	page []Session
	cur  Session
	more bool
	err  error
}

// Next advances to the next session.
func (it *SessionIter) Next() bool {
	for len(it.page) == 0 {
		if !it.more || it.err != nil {
			return false
		}
		l, err := it.svc.List(it.ctx, &it.p)
		if err != nil {
			it.err = err
			return false
		}
		it.page, it.more = l.Data, l.HasMore && len(l.Data) > 0
		if len(l.Data) > 0 {
			it.p.Before = l.Data[len(l.Data)-1].ID
		}
	}
	it.cur, it.page = it.page[0], it.page[1:]
	return true
}

// Session returns the current session.
func (it *SessionIter) Session() Session { return it.cur }

// Err returns the error that stopped the iteration, if any.
func (it *SessionIter) Err() error { return it.err }

// Update approves or declines a finished session (PATCH).
func (s *SessionsService) Update(ctx context.Context, id string, p *SessionUpdateParams) (*Session, error) {
	b, err := jsonBody(p)
	if err != nil {
		return nil, err
	}
	var out Session
	return &out, s.c.do(ctx, http.MethodPatch, "/v1/sessions/"+url.PathEscape(id), nil, b, &out)
}

// Delete purges a session's personal data and images.
func (s *SessionsService) Delete(ctx context.Context, id string) (*DeletedSession, error) {
	var out DeletedSession
	return &out, s.c.do(ctx, http.MethodDelete, "/v1/sessions/"+url.PathEscape(id), nil, nil, &out)
}

// Simulate finishes a test session (tst_) with approved, declined or review.
func (s *SessionsService) Simulate(ctx context.Context, id, status string, opts ...RequestOption) (*Session, error) {
	b, err := jsonBody(map[string]string{"status": status})
	if err != nil {
		return nil, err
	}
	var out Session
	return &out, s.c.do(ctx, http.MethodPost, "/v1/sessions/"+url.PathEscape(id)+"/simulate", nil, b, &out, opts...)
}

// WorkflowsService covers /v1/workflows.
type WorkflowsService struct{ c *Client }

// List returns the application's workflows.
func (s *WorkflowsService) List(ctx context.Context) ([]Workflow, error) {
	var out struct {
		Data []Workflow `json:"data"`
	}
	err := s.c.do(ctx, http.MethodGet, "/v1/workflows", nil, nil, &out)
	return out.Data, err
}

// SanctionsService covers POST /v1/sanctions.
type SanctionsService struct{ c *Client }

// Screen checks a name against sanctions lists.
func (s *SanctionsService) Screen(ctx context.Context, p *SanctionsParams, opts ...RequestOption) (Result, error) {
	return postJSON(ctx, s.c, "/v1/sanctions", p, opts)
}

// BusinessService covers POST /v1/business.
type BusinessService struct{ c *Client }

// Verify looks a business up in official registries and screens it.
func (s *BusinessService) Verify(ctx context.Context, p *BusinessParams, opts ...RequestOption) (Result, error) {
	return postJSON(ctx, s.c, "/v1/business", p, opts)
}

// AMLService covers POST /v1/aml/screen.
type AMLService struct{ c *Client }

// Screen runs a PEP and sanctions screen.
func (s *AMLService) Screen(ctx context.Context, p *AMLParams, opts ...RequestOption) (Result, error) {
	return postJSON(ctx, s.c, "/v1/aml/screen", p, opts)
}

func postJSON(ctx context.Context, c *Client, path string, p any, opts []RequestOption) (Result, error) {
	b, err := jsonBody(p)
	if err != nil {
		return nil, err
	}
	var out Result
	return out, c.do(ctx, http.MethodPost, path, nil, b, &out, opts...)
}

// ChecksService covers the standalone image checks.
type ChecksService struct{ c *Client }

// AgeBarcode reads the PDF417 barcode of a US/Canadian licence photo and returns the age results.
func (s *ChecksService) AgeBarcode(ctx context.Context, image []byte, opts ...RequestOption) (Result, error) {
	var out Result
	return out, s.c.do(ctx, http.MethodPost, "/v1/age/barcode", nil, &body{image, "application/octet-stream"}, &out, opts...)
}

// PassportMRZ reads and checks a passport's machine-readable zone.
func (s *ChecksService) PassportMRZ(ctx context.Context, image []byte, opts ...RequestOption) (Result, error) {
	var out Result
	return out, s.c.do(ctx, http.MethodPost, "/v1/passport/mrz", nil, &body{image, "application/octet-stream"}, &out, opts...)
}

// FaceMatch compares the faces in two images.
func (s *ChecksService) FaceMatch(ctx context.Context, a, b []byte, opts ...RequestOption) (*FaceMatchResult, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range []struct {
		name string
		data []byte
	}{{"a", a}, {"b", b}} {
		fw, err := w.CreateFormFile(f.name, f.name+".jpg")
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	var out FaceMatchResult
	return &out, s.c.do(ctx, http.MethodPost, "/v1/face-match", nil, &body{buf.Bytes(), w.FormDataContentType()}, &out, opts...)
}
