---
page_title: "uptimewarden_escalation_policy Resource"
description: |-
  Manages an on-call escalation policy: who is paged, in which order, on which channels.
---

# uptimewarden_escalation_policy

Manages an escalation policy through `/api/v1/on-call/policies`: who is paged,
in which order and on which channels while an incident is not acknowledged.
Monitors use it through `uptimewarden_monitor.escalation_policy_id`.

The provider's token needs `on_call:read` and `on_call:write`, and the
account's plan must include escalation policies. Steps name their targets by
public ID only: a user (you or a team member) or an
`uptimewarden_on_call_schedule`.

Each apply replaces the policy's steps as a whole (the API's `PUT`). The API
has no single-policy read, so the provider reads a policy from the list.

## Example Usage

```hcl
resource "uptimewarden_on_call_schedule" "primary" {
  name = "Primary rotation"
  members = [
    { user_id = "01J9ZP4M3K8Q5R6S7T8V9W0A11", day_of_week = 1 },
  ]
}

resource "uptimewarden_escalation_policy" "p1" {
  name         = "P1 on-call"
  repeat_count = 1

  steps = [
    {
      # Whoever is on call today, by push and SMS.
      target_type = "schedule"
      target_id   = uptimewarden_on_call_schedule.primary.id
      channels    = ["push", "sms"]
    },
    {
      # Then the team lead; call only for Critical incidents.
      target_type          = "user"
      target_id            = "01J9ZP4M3K8Q5R6S7T8V9W0L33"
      wait_minutes         = 10
      channels             = ["email", "voice"]
      channel_min_severity = { voice = 1 }
    },
  ]
}

resource "uptimewarden_monitor" "api" {
  name                 = "API"
  type                 = "http"
  url                  = "https://api.acme.com/health"
  escalation_policy_id = uptimewarden_escalation_policy.p1.id
}
```

## Schema

### Required

- `name` (String) — 1–255 characters. API field: `name`.
- `steps` (List of Object) — The steps in the order they run, 1–10. The position in the list is the step's order (`stepOrder`). API field: `steps`.
  - `target_type` (String, Required) — `user` or `schedule`. API field: `targetType`.
  - `target_id` (String, Required) — Public ID of the user or schedule. API field: `targetPublicId`.
  - `wait_minutes` (Number, Optional) — Minutes before the next step, 0–1440. Default 5. API field: `waitMinutes`.
  - `channels` (Set of String, Optional) — `email`, `sms`, `push`, `voice`, … Default `email`, `sms`, `push`. API field: `channels`.
  - `channel_min_severity` (Map of Number, Optional) — Channel → the lowest severity (1 Critical … 4 Low) that still uses it; `{ voice = 1 }` calls only for Critical incidents. Keys must be in `channels`. API field: `channelMinSev`.

### Optional

- `repeat_count` (Number) — Times the policy starts again from the first step after the last one while nobody acknowledges, 0–3. Default 0. API field: `repeatCount`.

### Read-Only

- `id` (String) — Public ID (ULID).

## Import

```bash
terraform import uptimewarden_escalation_policy.p1 <publicId>
```
