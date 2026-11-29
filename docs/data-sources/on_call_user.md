---
page_title: "uptimewarden_on_call_user Data Source"
description: |-
  Looks up a person you may put on call by e-mail.
---

# data.uptimewarden_on_call_user

Looks up a person you may put on call (you or a member of your teams) by
e-mail (`GET /api/v1/on-call/assignable-users`), for
`uptimewarden_on_call_schedule` members and `uptimewarden_escalation_policy`
steps. Needs the `on_call:read` permission.

The e-mail must match exactly one person (case-insensitive); otherwise the
read fails and lists the addresses that exist.

## Example Usage

```hcl
data "uptimewarden_on_call_user" "alice" {
  email = "alice@acme.com"
}

resource "uptimewarden_escalation_policy" "api" {
  name = "API"
  steps = [
    { target_type = "user", target_id = data.uptimewarden_on_call_user.alice.id },
  ]
}
```

## Schema

### Required

- `email` (String) — E-mail address (case-insensitive exact match).

### Read-Only

- `id` (String) — The person's public ID (ULID).
- `first_name` (String) — First name.
- `last_name` (String) — Last name.
- `has_phone` (Boolean) — Whether the person has a phone number for SMS and voice.
- `has_push` (Boolean) — Whether the person has the mobile app with push on.
