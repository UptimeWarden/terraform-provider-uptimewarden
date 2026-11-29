---
page_title: "UptimeWarden Provider"
description: |-
  The UptimeWarden provider manages UptimeWarden monitors, webhooks, status pages, escalation policies, on-call schedules and API tokens.
---

# UptimeWarden Provider

The UptimeWarden provider manages your UptimeWarden setup as code: the same
`terraform plan`, review process and state file as the rest of your
infrastructure.

It authenticates with an UptimeWarden API token (`uptw_...`) on the `/api/v1`
API and offers:

- resources `uptimewarden_monitor` (every monitor setting the dashboard has),
  `uptimewarden_webhook_config`, `uptimewarden_status_page`,
  `uptimewarden_escalation_policy`, `uptimewarden_on_call_schedule` and
  `uptimewarden_api_token`;
- data sources `uptimewarden_monitor`, `uptimewarden_regions`,
  `uptimewarden_escalation_policy` and `uptimewarden_webhook` (by name).

## Example Usage

```hcl
terraform {
  required_providers {
    uptimewarden = {
      source  = "uptimewarden/uptimewarden"
      version = "~> 0.1"
    }
  }
}

provider "uptimewarden" {}
```

Set your API token via environment variable:

```bash
export UW_API_TOKEN="uptw_xxxxxxxxxxxxxxxxxxxxxxxxxxxx"
```

Or inline (not recommended for production):

```hcl
provider "uptimewarden" {
  api_token = "uptw_xxxxxxxxxxxxxxxxxxxxxxxxxxxx"
}
```

The token needs the permissions of the resources you use:

- monitors: `monitors:read`, `monitors:create`, `monitors:delete` (the Monitor Manager group);
- webhooks: `webhooks:read`, `webhooks:write`;
- status pages: `status_pages:read`, `status_pages:write`;
- escalation policies and on-call schedules: `on_call:read`, `on_call:write`;
- API tokens: `api_tokens:read`, `api_tokens:write`, plus every permission a
  token it creates gets.

Values that UptimeWarden returns only once or never (the API token value, the
webhook signing secret, credentials and passwords you set) are kept in state,
marked sensitive: store state securely.

## Schema

### Optional

- `api_token` (String, Sensitive) — UptimeWarden API token. Required, either here or via the `UW_API_TOKEN` environment variable.
- `base_url` (String) — API base URL. Defaults to `https://app.uptimewarden.online`. Can also be set via `UW_API_URL` (the same variable the CLI and GitHub Actions read). `UW_BASE_URL` is still accepted as an alias; `UW_API_URL` wins when both are set.
