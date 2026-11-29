package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const hookRes = "uptimewarden_webhook_config.test"

// Create sends the API's field names, a configured 0 retry count is sent on
// create (no follow-up PATCH), the generated signing
// secret lands in state once, credentials stay write-only, and removing
// secret_key rotates the secret.
func TestWebhookConfig_Lifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	base := providerBlock(srv.URL)
	v1 := base + `
resource "uptimewarden_webhook_config" "test" {
  type_id             = 1
  name                = "Ops hook"
  url                 = "https://hooks.acme.com/uw"
  description         = "ops"
  auth_method         = "bearer"
  auth_token          = "tok-1"
  headers             = { "X-Env" = "prod", "X-Api-Key" = "k-1" }
  retry_count         = 0
  enabled_alert_types = ["down", "recovery"]
  quiet_hours_start   = "22:00"
  quiet_hours_end     = "06:00"
  notification_templates = {
    down = { content = "DOWN {{monitor.name}}", format = "plain" }
  }
}
`
	v2 := base + `
resource "uptimewarden_webhook_config" "test" {
  type_id             = 1
  name                = "Ops hook"
  url                 = "https://hooks.acme.com/uw"
  secret_key          = "mine"
  retry_count         = 2
  is_active           = false
  enabled_alert_types = ["down"]
  notification_templates = {
    recovery = { content = "UP" }
  }
}
`
	v3 := base + `
resource "uptimewarden_webhook_config" "test" {
  type_id = 1
  name    = "Ops hook"
  url     = "http://hooks.acme.com/uw"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: v1,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(hookRes, "retry_count", "0"),
					resource.TestCheckResourceAttr(hookRes, "retry_delay", "5"),
					resource.TestCheckResourceAttr(hookRes, "timeout", "30"),
					resource.TestCheckResourceAttr(hookRes, "http_method", "POST"),
					resource.TestCheckResourceAttr(hookRes, "auth_token", "tok-1"),
					resource.TestCheckResourceAttr(hookRes, "headers.X-Env", "prod"),
					// Masked by the API, kept from the configuration (no drift).
					resource.TestCheckResourceAttr(hookRes, "headers.X-Api-Key", "k-1"),
					resource.TestCheckResourceAttr(hookRes, "notification_templates.down.format", "plain"),
					resource.TestCheckResourceAttr(hookRes, "quiet_hours_timezone", "UTC"),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources[hookRes]
						want := "generated-" + rs.Primary.ID[len(rs.Primary.ID)-4:]
						if got := rs.Primary.Attributes["secret"]; got != want {
							return fmt.Errorf("secret = %q, want %q", got, want)
						}
						if len(api.ic.hookPatch) != 0 {
							return fmt.Errorf("create needed a follow-up PATCH: %v", api.ic.hookPatch)
						}
						return nil
					},
				),
			},
			{
				Config: v2,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(hookRes, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(hookRes, "secret", "mine"),
					resource.TestCheckResourceAttr(hookRes, "is_active", "false"),
					resource.TestCheckNoResourceAttr(hookRes, "auth_token"),
					resource.TestCheckNoResourceAttr(hookRes, "description"),
					resource.TestCheckNoResourceAttr(hookRes, "headers"),
					resource.TestCheckNoResourceAttr(hookRes, "notification_templates.down"),
					resource.TestCheckResourceAttr(hookRes, "notification_templates.recovery.format", "json"),
					func(s *terraform.State) error {
						last := api.ic.hookPatch[len(api.ic.hookPatch)-1]
						for k, want := range map[string]any{"authToken": "", "description": "", "authMethod": "", "secretKey": "mine", "retryCount": 2.0} {
							if last[k] != want {
								return fmt.Errorf("PATCH %s = %#v, want %#v (body %v)", k, last[k], want, last)
							}
						}
						if _, sent := last["name"]; sent {
							return fmt.Errorf("unchanged name was sent: %v", last)
						}
						return nil
					},
				),
			},
			{
				// Removing secret_key has UptimeWarden generate a new secret.
				Config: v3,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith(hookRes, "secret", func(v string) error {
						if len(v) < 8 || v[:8] != "rotated-" {
							return fmt.Errorf("secret %q is not the rotated one", v)
						}
						return nil
					}),
					resource.TestCheckNoResourceAttr(hookRes, "secret_key"),
				),
			},
			{
				// v3 leaves templates alone (the recovery one stays on the
				// API), so import brings it in; the secret never comes back.
				ResourceName: hookRes, ImportState: true, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"secret", "notification_templates"},
			},
			{
				// Deleted outside Terraform: the 404 drops it from state.
				PreConfig: func() { delete(api.ic.hooks, firstKey(api.ic.hooks)) },
				Config:    v3,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(hookRes, plancheck.ResourceActionCreate),
				}},
			},
		},
	})
}

func TestWebhookConfig_MessageFormatRemovalIsJSON(t *testing.T) {
	_, srv := newFakeAPI(t)
	cfg := func(extra string) string {
		return providerBlock(srv.URL) + fmt.Sprintf(`
resource "uptimewarden_webhook_config" "test" {
  type_id = 2
  name    = "Slack"
  url     = "https://hooks.slack.com/x"
  %s
}
`, extra)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg(`message_format = "markdown"`)},
			// Removing it goes back to the default, json.
			{Config: cfg(``), Check: resource.TestCheckResourceAttr(hookRes, "message_format", "json")},
		},
	})
}

const pageRes = "uptimewarden_status_page.test"

func TestStatusPage_LifecycleAndMonitors(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(body string) string {
		return providerBlock(srv.URL) + `
resource "uptimewarden_monitor" "a" {
  name = "A"
  type = "http"
  url  = "https://a.example"
}
resource "uptimewarden_monitor" "b" {
  name = "B"
  type = "http"
  url  = "https://b.example"
}
resource "uptimewarden_status_page" "test" {
  name  = "Acme"
  title = "Acme status"
` + body + `
}
`
	}
	v1 := cfg(`
  description = "All systems"
  theme       = jsonencode({ darkMode = true, primaryColor = "#161618" })
  password    = "pw"
  monitors    = [uptimewarden_monitor.a.id]
`)
	v2 := cfg(`
  description = "Mostly fine"
  slug        = "acme-status"
  theme       = jsonencode({ primaryColor = "#161618", darkMode = true })
  monitors    = [uptimewarden_monitor.b.id]
`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: v1,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pageRes, "slug", "acme"),
					resource.TestCheckResourceAttr(pageRes, "password_protected", "true"),
					resource.TestCheckResourceAttr(pageRes, "is_public", "true"),
					resource.TestCheckResourceAttr(pageRes, "custom_meta_tags", "[]"),
					resource.TestCheckResourceAttr(pageRes, "monitors.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(pageRes, "monitors.*", "uptimewarden_monitor.a", "id"),
				),
			},
			{
				Config: v2,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pageRes, "slug", "acme-status"),
					resource.TestCheckResourceAttr(pageRes, "password_protected", "false"),
					resource.TestCheckNoResourceAttr(pageRes, "password"),
					resource.TestCheckTypeSetElemAttrPair(pageRes, "monitors.*", "uptimewarden_monitor.b", "id"),
					resource.TestCheckResourceAttr(pageRes, "monitors.#", "1"),
					func(*terraform.State) error {
						for _, m := range api.ic.pageMons {
							if len(m) != 1 {
								return fmt.Errorf("page monitors on the API: %v", m)
							}
						}
						return nil
					},
				),
			},
			{ResourceName: pageRes, ImportState: true, ImportStateVerify: true},
			// Removing an optional text clears it on the API.
			{Config: cfg(``), Check: resource.TestCheckNoResourceAttr(pageRes, "description")},
		},
	})
}

func TestOnCall_ScheduleAndPolicy(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(members, steps string) string {
		return providerBlock(srv.URL) + fmt.Sprintf(`
resource "uptimewarden_on_call_schedule" "rot" {
  name    = "Primary"
  members = [%s]
}
resource "uptimewarden_escalation_policy" "p" {
  name  = "P1"
  steps = [%s]
}
`, members, steps)
	}
	user := testUserID
	v1 := cfg(
		fmt.Sprintf(`{ user_id = %q, day_of_week = 1 }, { user_id = %q, day_of_week = 2 }`, user, user),
		fmt.Sprintf(`{ target_type = "user", target_id = %q, channels = ["sms", "email"], channel_min_severity = { sms = 1 } },
		 { target_type = "schedule", target_id = uptimewarden_on_call_schedule.rot.id, wait_minutes = 15 }`, user))
	v2 := cfg(
		fmt.Sprintf(`{ user_id = %q, day_of_week = 6 }`, user),
		`{ target_type = "schedule", target_id = uptimewarden_on_call_schedule.rot.id, wait_minutes = 0 }`)
	const pol, sch = "uptimewarden_escalation_policy.p", "uptimewarden_on_call_schedule.rot"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: v1,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(sch, "timezone", "UTC"),
					resource.TestCheckResourceAttr(sch, "members.#", "2"),
					resource.TestCheckResourceAttr(pol, "repeat_count", "0"),
					resource.TestCheckResourceAttr(pol, "steps.0.wait_minutes", "5"),
					resource.TestCheckResourceAttr(pol, "steps.0.channel_min_severity.sms", "1"),
					resource.TestCheckResourceAttr(pol, "steps.1.channels.#", "3"),
					resource.TestCheckResourceAttrPair(pol, "steps.1.target_id", sch, "id"),
				),
			},
			{
				Config: v2,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(pol, plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction(sch, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pol, "steps.#", "1"),
					resource.TestCheckResourceAttr(pol, "steps.0.wait_minutes", "0"),
					resource.TestCheckResourceAttr(sch, "members.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(sch, "members.*", map[string]string{"day_of_week": "6"}),
				),
			},
			{ResourceName: pol, ImportState: true, ImportStateVerify: true},
			{ResourceName: sch, ImportState: true, ImportStateVerify: true},
			{
				PreConfig: func() { delete(api.ic.policies, firstKey(api.ic.policies)) },
				Config:    v2,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(pol, plancheck.ResourceActionCreate),
				}},
			},
		},
	})
}

const tokRes = "uptimewarden_api_token.test"

func TestAPIToken_Lifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	cfg := func(name, perms, extra string) string {
		return providerBlock(srv.URL) + fmt.Sprintf(`
resource "uptimewarden_api_token" "test" {
  name        = %q
  permissions = [%s]
  %s
}
`, name, perms, extra)
	}
	var firstID string
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg("ci", `"monitors:read"`, `expires_at = "2027-06-01T00:00:00+03:00"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(tokRes, "expires_at", "2027-06-01T00:00:00+03:00"),
					resource.TestCheckResourceAttr(tokRes, "is_active", "true"),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources[tokRes]
						firstID = rs.Primary.ID
						if rs.Primary.Attributes["token"] != "uptw_secret_"+firstID {
							return fmt.Errorf("token = %q", rs.Primary.Attributes["token"])
						}
						return nil
					},
				),
			},
			{
				// The name changes in place.
				Config: cfg("ci-renamed", `"monitors:read"`, `expires_at = "2027-05-31T21:00:00Z"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tokRes, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttrWith(tokRes, "id", func(v string) error {
					if v != firstID {
						return fmt.Errorf("id changed: %s -> %s", firstID, v)
					}
					return nil
				}),
			},
			{
				Config: cfg("ci-renamed", `"monitors:read", "incidents:read"`, `expires_at = "2027-05-31T21:00:00Z"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tokRes, plancheck.ResourceActionDestroyBeforeCreate),
				}},
			},
			{
				// A token switched off elsewhere is replaced.
				PreConfig: func() {
					for _, tok := range api.ic.tokens {
						tok["isActive"] = false
					}
				},
				Config: cfg("ci-renamed", `"monitors:read", "incidents:read"`, `expires_at = "2027-05-31T21:00:00Z"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tokRes, plancheck.ResourceActionDestroyBeforeCreate),
				}},
				Check: resource.TestCheckResourceAttr(tokRes, "is_active", "true"),
			},
			{ResourceName: tokRes, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"token", "expires_at"}},
			{
				Config:      cfg("broad", `"monitors:create"`, ``),
				ExpectError: errRe(`UptimeWarden API 403: A token can grant only permissions it has itself: monitors:create`),
			},
		},
	})
}

func firstKey[V any](m map[string]V) string {
	for k := range m {
		return k
	}
	return ""
}

func TestOnCallUserDataSource(t *testing.T) {
	_, srv := newFakeAPI(t)
	cfg := func(email string) string {
		return providerBlock(srv.URL) + fmt.Sprintf(`
data "uptimewarden_on_call_user" "ada" {
  email = %q
}
`, email)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProviderFactories(),
		Steps: []resource.TestStep{
			{Config: cfg("ada@example.com"), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.uptimewarden_on_call_user.ada", "id", "01HWUSER0000000000000000AD"),
				resource.TestCheckResourceAttr("data.uptimewarden_on_call_user.ada", "first_name", "Ada"),
				resource.TestCheckResourceAttr("data.uptimewarden_on_call_user.ada", "has_phone", "true"),
			)},
			{Config: cfg("nobody@example.com"), ExpectError: errRe(`No on-call user named`)},
		},
	})
}
