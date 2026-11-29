---
page_title: "uptimewarden_webhook_config Resource"
description: |-
  Manages an outgoing webhook: address, authentication, signing secret, filters, quiet hours and notification templates.
---

# uptimewarden_webhook_config

Manages an outgoing webhook through `/api/v1/webhooks/configs`: where alerts
are sent, how the request is authenticated and signed, which alert and monitor
types go out, quiet hours and the per-alert notification templates. Monitors
send to it through `uptimewarden_monitor.selected_webhook_ids`.

The provider's token needs `webhooks:read` and `webhooks:write`. Creating one
is a plan feature (custom webhooks) and counts against your plan's webhook
limit; a refused request fails with the API's own message.

A plain `http://` address is accepted; the API's warning that alerts, the
signature and credentials then travel unencrypted is shown as a Terraform
warning.

## Example Usage

```hcl
# type_id is the dashboard's webhook type (1 = Custom webhook, 2 = Slack).
resource "uptimewarden_webhook_config" "ops" {
  type_id     = 1
  name        = "Ops receiver"
  url         = "https://hooks.acme.com/uptimewarden"
  description = "Incident bus"

  auth_method = "bearer"
  auth_token  = var.ops_hook_token

  headers             = { "X-Env" = "prod" }
  timeout             = 10
  retry_count         = 2
  enabled_alert_types = ["down", "recovery", "ssl"]

  quiet_hours_enabled  = true
  quiet_hours_start    = "23:00"
  quiet_hours_end      = "07:00"
  quiet_hours_timezone = "Europe/Istanbul"

  notification_templates = {
    down = {
      content = jsonencode({ text = "{{monitor.name}} is down: {{error}}" })
      format  = "json"
    }
  }
}

variable "ops_hook_token" {
  type      = string
  sensitive = true
}

# The receiver verifies signatures with this secret.
output "ops_hook_signing_secret" {
  value     = uptimewarden_webhook_config.ops.secret
  sensitive = true
}

resource "uptimewarden_monitor" "api" {
  name                 = "API"
  type                 = "http"
  url                  = "https://api.acme.com/health"
  selected_webhook_ids = [uptimewarden_webhook_config.ops.id]
}
```

## Credentials and the signing secret

`auth_token`, `auth_password` and `secret_key` are write-only: UptimeWarden
stores them encrypted and only ever answers that one is set. The provider
keeps the value you configured in state (marked sensitive) and sends it only
when it changes. A credential removed outside Terraform shows up as a change;
one changed outside Terraform does not.

Every delivery is signed. Leave `secret_key` out and UptimeWarden generates a
secret, returned once on create: the provider keeps it in `secret`. With
`secret_key` set, `secret` is that value. Removing `secret_key` from the
configuration has UptimeWarden generate a new secret (a rotation), again
kept in `secret`.

## Schema

### Required

- `type_id` (Number) — Webhook type id from the dashboard's webhook type list (`1` = Custom webhook, `2` = Slack). Changing it replaces the webhook. API field: `typeId`.
- `name` (String) — Name, 1–100 characters. API field: `name`.
- `url` (String) — The http(s) address alerts are sent to. API field: `url`.

### Optional

- `description` (String) — Description. API field: `description`.
- `http_method` (String) — `GET`, `POST`, `PUT`, `PATCH` or `DELETE`. API default: `POST`. API field: `httpMethod`.
- `auth_method` (String) — `none`, `bearer` (sends `auth_token`), `basic` (`auth_username` + `auth_password`) or `custom` (`auth_token` is a JSON object of headers). API field: `authMethod`.
- `auth_username` (String) — Basic auth user name. API field: `authUsername`.
- `auth_token` (String, Sensitive) — Bearer token, or for `custom` a JSON object of headers. Write-only. API field: `authToken`.
- `auth_password` (String, Sensitive) — Basic auth password. Write-only. API field: `authPassword`.
- `secret_key` (String, Sensitive) — Your own signing secret (see above). Write-only. API field: `secretKey`.
- `headers` (Map of String) — Extra request headers. The API refuses headers it would never send (`Host`, hop-by-hop headers, …) with a 400 naming them. It stores header values encrypted and shows secret-looking ones (`Authorization`, names containing `key`, `token`, `secret`, `auth`, …) as `*****`; the provider keeps your configured value for those, so they do not show as drift. A change made to such a header outside Terraform is therefore not detected. API field: `headers`.
- `message_format` (String) — `json` (default), `markdown`, `html`, `plain` or `text`. Removing it goes back to `json`. API field: `messageFormat`.
- `timeout` (Number) — Request timeout, 1–300 seconds. API default: 30. API field: `timeout`.
- `retry_count` (Number) — Retries after a failed delivery, 0–3 (0 = never retry). API default: 3. API field: `retryCount`.
- `retry_delay` (Number) — Least wait in seconds before the first retry, 0–300. Retries follow the alert schedule of 30 s, 2 min and 5 min; the first waits max(30 s, `retry_delay`). API default: 5. API field: `retryDelay`.
- `enabled_alert_types` (Set of String) — Alert types sent, e.g. `down`, `recovery`, `ssl`. Empty = every type. API field: `enabledAlertTypes`.
- `enabled_monitor_types` (Set of String) — Monitor types whose alerts are sent, e.g. `http`. Empty = every type. API field: `enabledMonitorTypes`.
- `quiet_hours_enabled` (Boolean) — Hold alerts during quiet hours. API default: false. API field: `quietHoursEnabled`.
- `quiet_hours_start` (String) — `HH:MM`. API field: `quietHoursStart`.
- `quiet_hours_end` (String) — `HH:MM`. API field: `quietHoursEnd`.
- `quiet_hours_timezone` (String) — IANA time zone, e.g. `Europe/Istanbul`. API default: `UTC`. API field: `quietHoursTimezone`.
- `is_active` (Boolean) — Whether alerts are sent. API default: true. API field: `isActive`.
- `notification_templates` (Map of Object) — Message templates keyed by alert type (`down`, `recovery`, `ssl`, `ssl_warning`, `high_response`, …). When set it is the complete list: templates for other alert types are deleted. Leave it out to leave the webhook's templates alone (`/api/v1/webhooks/configs/{id}/notification-templates`).
  - `content` (String, Required) — Template body. JSON content is stored as JSON, anything else as text.
  - `format` (String, Optional) — `json`, `markdown`, `html` or `plain`. Default `json`.

An optional attribute marked "API default" that is left out keeps the value
UptimeWarden holds.

### Read-Only

- `id` (String) — Public ID (ULID).
- `secret` (String, Sensitive) — The signing secret (see above). Null after import.
- `created_at` (String) — Creation time (RFC 3339).

## Import

```bash
terraform import uptimewarden_webhook_config.ops <publicId>
```

Credentials and `secret` import as null (the API never returns them): set the
credentials in the configuration and the next apply sends them.
`notification_templates` is imported when the webhook has templates.
