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
