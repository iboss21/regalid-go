package regalid

import "encoding/json"

// Session statuses.
const (
	StatusCreated    = "created"
	StatusStarted    = "started"
	StatusProcessing = "processing"
	StatusApproved   = "approved"
	StatusDeclined   = "declined"
	StatusReview     = "review"
	StatusExpired    = "expired"
)

// Review is a reviewer's decision on a session.
type Review struct {
	By   string `json:"by"`
	Note string `json:"note"`
}

// Session is one verification of one person.
type Session struct {
	ID              string          `json:"id"`
	Reference       *string         `json:"reference"`
	Status          string          `json:"status"`
	Mode            string          `json:"mode"`
	Checks          []string        `json:"checks"`
	WorkflowID      *int64          `json:"workflow_id"`
	WorkflowVersion *int64          `json:"workflow_version"`
	Created         string          `json:"created"`
	Finished        *string         `json:"finished"`
	URL             string          `json:"url"`
	Metadata        map[string]any  `json:"metadata"`
	Purged          bool            `json:"purged"`
	Result          json.RawMessage `json:"result,omitempty"`
	Review          *Review         `json:"review,omitempty"`
}

// CreatedSession is the response of Sessions.Create.
type CreatedSession struct {
	ID               string   `json:"id"`
	URL              *string  `json:"url"`
	Status           string   `json:"status"`
	Mode             string   `json:"mode"`
	Checks           []string `json:"checks"`
	WorkflowID       *int64   `json:"workflow_id"`
	WorkflowVersion  *int64   `json:"workflow_version"`
	ExpiresInMinutes int      `json:"expires_in_minutes"`
	Reused           bool     `json:"reused,omitempty"`
}

// SessionCreateParams are the options of POST /v1/sessions. All fields are optional.
type SessionCreateParams struct {
	Reference   string         `json:"reference,omitempty"`
	WorkflowID  int64          `json:"workflow_id,omitempty"`
	Checks      []string       `json:"checks,omitempty"`
	CallbackURL string         `json:"callback_url,omitempty"`
	ReturnURL   string         `json:"return_url,omitempty"`
	Language    string         `json:"language,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ReuseToken  string         `json:"reuse_token,omitempty"`
	Reusable    bool           `json:"reusable,omitempty"`
	MinAge      int            `json:"min_age,omitempty"`
}

// SessionListParams filter GET /v1/sessions.
type SessionListParams struct {
	Status string // created, started, approved, ...
	Limit  int    // 1-200, default 50
	Before string // session id: return sessions created before it
}

// SessionList is one page of sessions.
type SessionList struct {
	Data    []Session `json:"data"`
	HasMore bool      `json:"has_more"`
}

// SessionUpdateParams change a finished session's decision.
type SessionUpdateParams struct {
	Status string `json:"status"` // approved or declined
	Note   string `json:"note,omitempty"`
}

// DeletedSession is the response of Sessions.Delete.
type DeletedSession struct {
	ID     string `json:"id"`
	Purged bool   `json:"purged"`
}

// Workflow is a saved set of checks and rules.
type Workflow struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Version  int64    `json:"version"`
	Checks   []string `json:"checks"`
	DocTypes []string `json:"doc_types"`
	Default  bool     `json:"default"`
}

// SanctionsParams screen a person by name.
type SanctionsParams struct {
	Name    string `json:"name"`
	DOB     string `json:"dob,omitempty"` // YYYY-MM-DD
	Country string `json:"country,omitempty"`
}

// BusinessParams look a company up in official registries.
type BusinessParams struct {
	Name               string `json:"name,omitempty"`
	Country            string `json:"country,omitempty"`
	RegistrationNumber string `json:"registration_number,omitempty"`
	LEI                string `json:"lei,omitempty"`
}

// AMLParams screen a name against PEP and sanctions data.
type AMLParams struct {
	Name      string `json:"name"`
	BirthDate string `json:"birth_date,omitempty"`
	Country   string `json:"country,omitempty"`
}

// Result is a JSON object whose shape depends on the check. Decode the fields you need.
type Result map[string]any

// FaceMatchResult is the response of Checks.FaceMatch.
type FaceMatchResult struct {
	OK        bool     `json:"ok"`
	Distance  *float64 `json:"distance,omitempty"`
	Threshold *float64 `json:"threshold,omitempty"`
	Verdict   string   `json:"verdict,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}
