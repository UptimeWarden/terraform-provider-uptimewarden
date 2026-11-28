---
page_title: "uptimewarden_on_call_schedule Resource"
description: |-
  Manages a weekly on-call rotation.
---

# uptimewarden_on_call_schedule

Manages a weekly on-call rotation through `/api/v1/on-call/schedules`: who is
on call on each day of the week, in the schedule's time zone. An
`uptimewarden_escalation_policy` step pages it with `target_type = "schedule"`.

The provider's token needs `on_call:read` and `on_call:write`, and the
account's plan must include escalation policies. Members are named by user
public ID (you or a team member). Overrides (holiday swaps) stay in the
dashboard.

A schedule that a policy still pages cannot be deleted; Terraform deletes the
policy (or its step) first when both are in the configuration.

## Example Usage

```hcl
# Look people up by e-mail (you or members of your teams).
data "uptimewarden_on_call_user" "alice" { email = "alice@acme.com" }
data "uptimewarden_on_call_user" "bob" { email = "bob@acme.com" }

locals {
  alice = data.uptimewarden_on_call_user.alice.id
  bob   = data.uptimewarden_on_call_user.bob.id
}

resource "uptimewarden_on_call_schedule" "primary" {
  name     = "Primary rotation"
  timezone = "Europe/Istanbul"

  members = [
    { user_id = local.alice, day_of_week = 1 }, # Monday
    { user_id = local.alice, day_of_week = 2 },
    { user_id = local.alice, day_of_week = 3 },
    { user_id = local.bob, day_of_week = 4 },
    { user_id = local.bob, day_of_week = 5 },
  ]
}
```

## Schema

### Required

- `name` (String) — 1–255 characters. API field: `name`.

### Optional

- `timezone` (String) — IANA time zone the days are counted in. Default `UTC`. API field: `timezone`.
- `members` (Set of Object) — At most one person per day, up to 7. API field: `members`.
  - `user_id` (String, Required) — Public ID of the user. API field: `userPublicId`.
  - `day_of_week` (Number, Required) — `0` = Sunday … `6` = Saturday. API field: `dayOfWeek`.

### Read-Only

- `id` (String) — Public ID (ULID).

## Import

```bash
terraform import uptimewarden_on_call_schedule.primary <publicId>
```
