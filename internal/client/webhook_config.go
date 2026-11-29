package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// WebhookConfig is a row of /api/v1/webhooks/configs. Credentials
// (authToken, authPassword, secretKey) come back as the "*****" mask or null,
// never in the clear; the Has* booleans say whether one is stored.
type WebhookConfig struct {
	PublicID            string          `json:"publicId"`
	TypeID              int64           `json:"typeId"`
	Name                string          `json:"name"`
	Description         *string         `json:"description"`
	URL                 string          `json:"url"`
	HTTPMethod          string          `json:"httpMethod"`
	AuthMethod          *string         `json:"authMethod"`
	AuthUsername        *string         `json:"authUsername"`
	HasAuthToken        bool            `json:"hasAuthToken"`
	HasAuthPassword     bool            `json:"hasAuthPassword"`
	HasSecretKey        bool            `json:"hasSecretKey"`
	Headers             json.RawMessage `json:"headers"`
	MessageFormat       *string         `json:"messageFormat"`
	Timeout             int64           `json:"timeout"`
	RetryCount          int64           `json:"retryCount"`
	RetryDelay          int64           `json:"retryDelay"`
	EnabledAlertTypes   []string        `json:"enabledAlertTypes"`
	EnabledMonitorTypes []string        `json:"enabledMonitorTypes"`
	QuietHoursEnabled   bool            `json:"quietHoursEnabled"`
	QuietHoursStart     *string         `json:"quietHoursStart"`
	QuietHoursEnd       *string         `json:"quietHoursEnd"`
	QuietHoursTimezone  string          `json:"quietHoursTimezone"`
	IsActive            bool            `json:"isActive"`
	CreatedAt           string          `json:"createdAt"`
	// Secret is the signing secret, returned once: on create when the server
	// generated it, and on a PATCH with rotateSecret:true.
	Secret string `json:"secret,omitempty"`
	// Warnings are things to know about what was saved (a plain-http url).
	Warnings []string `json:"warnings,omitempty"`
}

// WebhookTemplate is one notification template of a webhook config.
type WebhookTemplate struct {
	AlarmType       string `json:"alarmType"`
	TemplateContent string `json:"templateContent"`
	Format          string `json:"format"`
}

func webhookConfigPath(id string) string {
	return "/api/v1/webhooks/configs/" + url.PathEscape(id)
}

// GetWebhookConfig fetches a webhook config by public id.
func (c *Client) GetWebhookConfig(ctx context.Context, id string) (*WebhookConfig, error) {
	var out WebhookConfig
	if err := c.call(ctx, http.MethodGet, webhookConfigPath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateWebhookConfig creates a webhook config. body uses the API's field names.
func (c *Client) CreateWebhookConfig(ctx context.Context, body map[string]any) (*WebhookConfig, error) {
	var out WebhookConfig
	if err := c.call(ctx, http.MethodPost, "/api/v1/webhooks/configs", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateWebhookConfig PATCHes a webhook config; only the fields in body change.
func (c *Client) UpdateWebhookConfig(ctx context.Context, id string, body map[string]any) (*WebhookConfig, error) {
	var out WebhookConfig
	if err := c.call(ctx, http.MethodPatch, webhookConfigPath(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteWebhookConfig deletes a webhook config.
func (c *Client) DeleteWebhookConfig(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, webhookConfigPath(id), nil, nil)
}

// ListWebhookTemplates lists a webhook config's notification templates.
func (c *Client) ListWebhookTemplates(ctx context.Context, id string) ([]WebhookTemplate, error) {
	var out []WebhookTemplate
	if err := c.call(ctx, http.MethodGet, webhookConfigPath(id)+"/notification-templates", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PutWebhookTemplate creates or replaces the template for one alert type.
func (c *Client) PutWebhookTemplate(ctx context.Context, id, alertType, content, format string) error {
	body := map[string]any{"templateContent": content, "format": format}
	return c.call(ctx, http.MethodPut, webhookConfigPath(id)+"/notification-templates/"+url.PathEscape(alertType), body, nil)
}

// DeleteWebhookTemplate removes the template for one alert type.
func (c *Client) DeleteWebhookTemplate(ctx context.Context, id, alertType string) error {
	return c.call(ctx, http.MethodDelete, webhookConfigPath(id)+"/notification-templates/"+url.PathEscape(alertType), nil, nil)
}
