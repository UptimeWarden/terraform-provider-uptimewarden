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
