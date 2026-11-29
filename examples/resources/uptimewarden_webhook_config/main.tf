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
