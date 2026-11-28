---
page_title: "uptimewarden_status_page Resource"
description: |-
  Manages a public status page and the monitors it shows.
---

# uptimewarden_status_page

Manages a public status page through `/api/v1/status-pages`: its address,
branding, what visitors see, password protection, automatic incidents and
which monitors appear on it (`/api/v1/status-pages/{id}/monitors`).

The provider's token needs `status_pages:read` and `status_pages:write`. Plan
limits (number of pages, custom domains, hiding the "Powered by" badge) are the
dashboard's.

## Example Usage

```hcl
resource "uptimewarden_monitor" "api" {
  name = "API"
  type = "http"
  url  = "https://api.acme.com/health"
}

resource "uptimewarden_monitor" "web" {
  name = "Website"
  type = "http"
  url  = "https://www.acme.com"
}

resource "uptimewarden_status_page" "public" {
  name        = "Acme public status"
  title       = "Acme status"
  slug        = "acme"
  description = "Live status of Acme services"
  theme       = jsonencode({ primaryColor = "#E5A524", darkMode = true })

  show_history        = true
  history_days        = 90
  auto_incidents      = "outages"
  allow_subscriptions = true

  monitors = [
    uptimewarden_monitor.api.id,
    uptimewarden_monitor.web.id,
  ]
}
```

## Schema

### Required

- `name` (String) — Name shown in the dashboard. API field: `name`.
- `title` (String) — Title shown on the page. API field: `title`.

### Optional

- `slug` (String) — URL slug. API default: derived from `name`. API field: `slug`.
- `description` (String) — Description. Once set it can be changed but not removed (the API ignores an empty value), so removing it fails at plan time. API field: `description`.
- `domain` (String) — Custom domain, e.g. `status.acme.com` (paid plans). Removing it disconnects the domain. API field: `domain`.
- `logo_url` (String) — Logo URL. Can be changed, not removed. API field: `logoUrl`.
- `favicon_url` (String) — Favicon URL. Can be changed, not removed. API field: `faviconUrl`.
- `custom_html` (String) — Custom HTML. Can be changed, not removed. API field: `customHtml`.
- `is_public` (Boolean) — Whether the page is published. API default: true. API field: `isPublic`.
- `password` (String, Sensitive) — Protects the page with a password. Write-only: the provider keeps the configured value in state; removing it removes the protection. API field: `password`.
- `theme` (String) — Theme as JSON (`jsonencode({ primaryColor = "#E5A524", darkMode = true })`). Replaces the whole theme. API default: UptimeWarden's theme. API field: `theme`.
- `custom_meta_tags` (String) — Custom meta tags as JSON. API field: `customMetaTags`.
- `allow_subscriptions` (Boolean) — Visitors may subscribe to updates. API default: true. API field: `allowSubscriptions`.
- `show_history` (Boolean) — Show uptime history. API default: true. API field: `showHistory`.
- `history_days` (Number) — Days of history shown. API default: 30. API field: `historyDays`.
- `show_response_time` (Boolean) — API default: true. API field: `showResponseTime`.
- `show_uptime` (Boolean) — API default: true. API field: `showUptime`.
- `hide_powered_by` (Boolean) — Hide the "Powered by UptimeWarden" badge (plans with white label). API default: false. API field: `hidePoweredBy`.
- `auto_incidents` (String) — Monitor incidents that appear on the page by themselves: `off`, `outages` or `all`. API default: `outages`. API field: `autoIncidents`.
- `auto_incident_min_minutes` (Number) — Minutes an incident lasts before it appears, 0–1440. API default: 5. API field: `autoIncidentMinMinutes`.
- `monitors` (Set of String) — Public IDs of the monitors on the page. Monitors are added and removed one by one to match. Leave it out to manage the page's monitors elsewhere.

### Read-Only

- `id` (String) — Public ID (ULID).
- `password_protected` (Boolean) — Whether the page has a password.
- `domain_verification_status` (String) — `unconfigured`, `pending`, `verified`, …
- `created_at` (String) — Creation time (RFC 3339).

## Import

```bash
terraform import uptimewarden_status_page.public <publicId>
```

`password` imports as null (the API never returns it); `monitors` imports as
the page's current monitors.
