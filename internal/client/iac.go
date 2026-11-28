package client

// Status pages, on-call schedules, escalation policies and API tokens over
// /api/v1 (public ids only).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// ---------------------------------------------------------------------------
// Status pages
// ---------------------------------------------------------------------------

// StatusPage is a row of /api/v1/status-pages. The password is never
// returned; PasswordProtected says whether one is set.
type StatusPage struct {
	PublicID                 string          `json:"publicId"`
	Name                     string          `json:"name"`
	Slug                     string          `json:"slug"`
	Domain                   *string         `json:"domain"`
	DomainVerificationStatus string          `json:"domainVerificationStatus"`
	Title                    string          `json:"title"`
	Description              *string         `json:"description"`
	LogoURL                  *string         `json:"logoUrl"`
	FaviconURL               *string         `json:"faviconUrl"`
	Theme                    json.RawMessage `json:"theme"`
	IsPublic                 bool            `json:"isPublic"`
	AllowSubscriptions       bool            `json:"allowSubscriptions"`
	ShowHistory              bool            `json:"showHistory"`
	HistoryDays              int64           `json:"historyDays"`
	ShowResponseTime         bool            `json:"showResponseTime"`
	ShowUptime               bool            `json:"showUptime"`
	CustomMetaTags           json.RawMessage `json:"customMetaTags"`
	CustomHTML               *string         `json:"customHtml"`
	HidePoweredBy            bool            `json:"hidePoweredBy"`
	AutoIncidents            string          `json:"autoIncidents"`
	AutoIncidentMinMinutes   int64           `json:"autoIncidentMinMinutes"`
	PasswordProtected        bool            `json:"passwordProtected"`
	CreatedAt                string          `json:"createdAt"`
}

// StatusPageMonitor is a monitor shown on a status page.
type StatusPageMonitor struct {
	MonitorPublicID string `json:"monitorPublicId"`
}

func statusPagePath(id string) string { return "/api/v1/status-pages/" + url.PathEscape(id) }

// GetStatusPage fetches a status page by public id.
func (c *Client) GetStatusPage(ctx context.Context, id string) (*StatusPage, error) {
	var out StatusPage
	if err := c.call(ctx, http.MethodGet, statusPagePath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateStatusPage creates a status page.
func (c *Client) CreateStatusPage(ctx context.Context, body map[string]any) (*StatusPage, error) {
	var out StatusPage
	if err := c.call(ctx, http.MethodPost, "/api/v1/status-pages", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateStatusPage PATCHes a status page; only the fields in body change.
func (c *Client) UpdateStatusPage(ctx context.Context, id string, body map[string]any) (*StatusPage, error) {
	var out StatusPage
	if err := c.call(ctx, http.MethodPatch, statusPagePath(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteStatusPage deletes a status page.
func (c *Client) DeleteStatusPage(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, statusPagePath(id), nil, nil)
}

// ListStatusPageMonitors lists the monitors on a status page.
func (c *Client) ListStatusPageMonitors(ctx context.Context, id string) ([]StatusPageMonitor, error) {
	var out []StatusPageMonitor
	if err := c.call(ctx, http.MethodGet, statusPagePath(id)+"/monitors", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AddStatusPageMonitor puts a monitor on a status page (an upsert).
func (c *Client) AddStatusPageMonitor(ctx context.Context, id, monitorID string) error {
	return c.call(ctx, http.MethodPost, statusPagePath(id)+"/monitors", map[string]any{"monitorId": monitorID}, nil)
}

// RemoveStatusPageMonitor takes a monitor off a status page.
func (c *Client) RemoveStatusPageMonitor(ctx context.Context, id, monitorID string) error {
	return c.call(ctx, http.MethodDelete, statusPagePath(id)+"/monitors/"+url.PathEscape(monitorID), nil, nil)
}

// ---------------------------------------------------------------------------
// On-call: schedules and escalation policies
// ---------------------------------------------------------------------------

// OnCallMember is one day of an on-call rotation.
type OnCallMember struct {
	UserPublicID string `json:"userPublicId"`
	DayOfWeek    int64  `json:"dayOfWeek"`
}

// OnCallSchedule is a row of /api/v1/on-call/schedules.
type OnCallSchedule struct {
	PublicID string         `json:"publicId"`
	Name     string         `json:"name"`
	Timezone string         `json:"timezone"`
	Members  []OnCallMember `json:"members"`
}

// OnCallScheduleRequest is the POST/PUT body (a full replace).
type OnCallScheduleRequest struct {
	Name     string         `json:"name"`
	Timezone string         `json:"timezone"`
	Members  []OnCallMember `json:"members"`
}

// EscalationStep is one step of an escalation policy.
type EscalationStep struct {
	StepOrder      int64            `json:"stepOrder"`
	TargetType     string           `json:"targetType"`
	TargetPublicID string           `json:"targetPublicId"`
	WaitMinutes    int64            `json:"waitMinutes"`
	Channels       []string         `json:"channels"`
	ChannelMinSev  map[string]int64 `json:"channelMinSev,omitempty"`
}

// OnCallPolicy is a row of /api/v1/on-call/policies.
type OnCallPolicy struct {
	PublicID    string           `json:"publicId"`
	Name        string           `json:"name"`
	RepeatCount int64            `json:"repeatCount"`
	Steps       []EscalationStep `json:"steps"`
}

// OnCallPolicyRequest is the POST/PUT body (a full replace).
type OnCallPolicyRequest struct {
	Name        string           `json:"name"`
	RepeatCount int64            `json:"repeatCount"`
	Steps       []EscalationStep `json:"steps"`
}

// ListOnCallSchedules returns the caller's on-call schedules.
func (c *Client) ListOnCallSchedules(ctx context.Context) ([]OnCallSchedule, error) {
	var out []OnCallSchedule
	err := c.call(ctx, http.MethodGet, "/api/v1/on-call/schedules", nil, &out)
	return out, err
}

// GetOnCallSchedule finds a schedule in the list (the API has no single
// GET). A schedule that is not listed is a 404 APIError.
func (c *Client) GetOnCallSchedule(ctx context.Context, id string) (*OnCallSchedule, error) {
	all, err := c.ListOnCallSchedules(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].PublicID == id {
			return &all[i], nil
		}
	}
	return nil, notListed("/api/v1/on-call/schedules", id)
}

// CreateOnCallSchedule creates a schedule.
func (c *Client) CreateOnCallSchedule(ctx context.Context, body OnCallScheduleRequest) (*OnCallSchedule, error) {
	var out OnCallSchedule
	if err := c.call(ctx, http.MethodPost, "/api/v1/on-call/schedules", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateOnCallSchedule replaces a schedule. The API answers 204, so the
// schedule is read back from the list.
func (c *Client) UpdateOnCallSchedule(ctx context.Context, id string, body OnCallScheduleRequest) (*OnCallSchedule, error) {
	if err := c.call(ctx, http.MethodPut, "/api/v1/on-call/schedules/"+url.PathEscape(id), body, nil); err != nil {
		return nil, err
	}
	return c.GetOnCallSchedule(ctx, id)
}

// DeleteOnCallSchedule deletes a schedule. The API refuses (409) while an
// escalation policy pages it.
func (c *Client) DeleteOnCallSchedule(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/api/v1/on-call/schedules/"+url.PathEscape(id), nil, nil)
}

// ListOnCallPolicies returns the caller's escalation policies with steps.
func (c *Client) ListOnCallPolicies(ctx context.Context) ([]OnCallPolicy, error) {
	var out []OnCallPolicy
	err := c.call(ctx, http.MethodGet, "/api/v1/on-call/policies", nil, &out)
	return out, err
}

// GetOnCallPolicy finds a policy in the list (the API has no single GET).
func (c *Client) GetOnCallPolicy(ctx context.Context, id string) (*OnCallPolicy, error) {
	all, err := c.ListOnCallPolicies(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].PublicID == id {
			return &all[i], nil
		}
	}
	return nil, notListed("/api/v1/on-call/policies", id)
}

// CreateOnCallPolicy creates an escalation policy.
func (c *Client) CreateOnCallPolicy(ctx context.Context, body OnCallPolicyRequest) (*OnCallPolicy, error) {
	var out OnCallPolicy
	if err := c.call(ctx, http.MethodPost, "/api/v1/on-call/policies", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateOnCallPolicy replaces a policy (answers 204) and reads it back.
func (c *Client) UpdateOnCallPolicy(ctx context.Context, id string, body OnCallPolicyRequest) (*OnCallPolicy, error) {
	if err := c.call(ctx, http.MethodPut, "/api/v1/on-call/policies/"+url.PathEscape(id), body, nil); err != nil {
		return nil, err
	}
	return c.GetOnCallPolicy(ctx, id)
}

// DeleteOnCallPolicy deletes an escalation policy.
func (c *Client) DeleteOnCallPolicy(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/api/v1/on-call/policies/"+url.PathEscape(id), nil, nil)
}

// ---------------------------------------------------------------------------
// API tokens
// ---------------------------------------------------------------------------

// APIToken is a row of /api/v1/api-tokens (never the secret).
type APIToken struct {
	PublicID    string   `json:"publicId"`
	Name        string   `json:"name"`
	Prefix      string   `json:"prefix"`
	Permissions []string `json:"permissions"`
	ExpiresAt   *string  `json:"expiresAt"`
	IsActive    bool     `json:"isActive"`
	CreatedAt   string   `json:"createdAt"`
}

// CreatedAPIToken is the POST answer: the row plus the plaintext token,
// which is returned only here.
type CreatedAPIToken struct {
	Token      APIToken `json:"token"`
	PlainToken string   `json:"plainToken"`
}

// ListAPITokens returns the account's API tokens.
func (c *Client) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	var out []APIToken
	err := c.call(ctx, http.MethodGet, "/api/v1/api-tokens", nil, &out)
	return out, err
}

// GetAPIToken finds a token in the list (the API has no single GET).
func (c *Client) GetAPIToken(ctx context.Context, id string) (*APIToken, error) {
	all, err := c.ListAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].PublicID == id {
			return &all[i], nil
		}
	}
	return nil, notListed("/api/v1/api-tokens", id)
}

// CreateAPIToken mints a token. expiresAt nil = the API's default (the
// calling token's expiry, or none).
func (c *Client) CreateAPIToken(ctx context.Context, name string, permissions []string, expiresAt *string) (*CreatedAPIToken, error) {
	body := map[string]any{"name": name, "permissions": permissions}
	if expiresAt != nil {
		body["expiresAt"] = *expiresAt
	}
	var out CreatedAPIToken
	if err := c.call(ctx, http.MethodPost, "/api/v1/api-tokens", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RenameAPIToken changes a token's name.
func (c *Client) RenameAPIToken(ctx context.Context, id, name string) (*APIToken, error) {
	var out APIToken
	if err := c.call(ctx, http.MethodPatch, "/api/v1/api-tokens/"+url.PathEscape(id), map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteAPIToken deletes a token.
func (c *Client) DeleteAPIToken(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/api/v1/api-tokens/"+url.PathEscape(id), nil, nil)
}

// notListed is the 404 for a row missing from a list endpoint.
func notListed(path, id string) error {
	return &APIError{StatusCode: http.StatusNotFound, URL: path, Message: id + " is not in " + path}
}
