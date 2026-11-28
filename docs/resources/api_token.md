---
page_title: "uptimewarden_api_token Resource"
description: |-
  Manages an UptimeWarden API token, e.g. a narrow token for a CI job.
---

# uptimewarden_api_token

Manages an API token through `/api/v1/api-tokens`, for example a read-only
token for a CI job or a dashboard.

The provider's token needs `api_tokens:read` and `api_tokens:write`, and the
account's plan must include API access. UptimeWarden bounds what one token
can do to another:

- a new token carries only permissions the provider's token has, and never
  `admin`;
- it cannot outlive the provider's token: without `expires_at` it expires
  with it (or never, when the provider's token has no expiry);
- tokens with permissions the provider's token lacks cannot be renamed or
  deleted with it.

The token value is returned once, on create, and kept in `token`: treat the
state file as a secret.

## Example Usage

```hcl
# A read-only token for a CI job. The provider's own token must carry these
# permissions (and api_tokens:write).
resource "uptimewarden_api_token" "ci" {
  name        = "CI status checks"
  permissions = ["monitors:read", "monitors:results:read", "incidents:read"]
  expires_at  = "2027-06-30T00:00:00Z"
}

output "ci_token" {
  value     = uptimewarden_api_token.ci.token
  sensitive = true
}
```

## Schema

### Required

- `name` (String) — 1–100 characters. Changes in place. API field: `name`.
- `permissions` (Set of String) — e.g. `monitors:read`, `monitors:results:read`, `incidents:read`, `webhooks:read`. Changing them replaces the token. API field: `permissions`.

### Optional

- `expires_at` (String) — Expiry, RFC 3339 (`2027-06-30T00:00:00Z`). Changing it replaces the token. Default: the provider token's expiry. API field: `expiresAt`.

### Read-Only

- `id` (String) — Public ID (ULID).
- `token` (String, Sensitive) — The token (`uptw_...`). Null after import.
- `prefix` (String) — The token's visible prefix.
- `is_active` (Boolean) — Whether the token works. A token switched off (by a password reset, for example) cannot be switched back on; Terraform plans to replace it.
- `created_at` (String) — Creation time (RFC 3339).

## Import

```bash
terraform import uptimewarden_api_token.ci <publicId>
```

`token` imports as null. An imported `expires_at` is in the API's form
(`2027-06-29T21:00:00.000Z`); if your configuration writes the same instant
differently, the next apply records your spelling without replacing the token.
