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
