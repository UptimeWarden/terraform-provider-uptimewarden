# User public IDs are shown in the dashboard (Team settings).
locals {
  alice = "01J9ZP4M3K8Q5R6S7T8V9W0A11"
  bob   = "01J9ZP4M3K8Q5R6S7T8V9W0B22"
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
