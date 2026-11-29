package provider

// Helpers shared by the webhook config, status page, on-call and API token
// resources. Unlike uptimewarden_monitor (table-driven over sixty fields),
// these resources use typed models.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

// configureClient is the shared Configure body.
func configureClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *client.Client {
	if req.ProviderData == nil {
		return nil
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data type", fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData))
		return nil
	}
	return c
}

// isSet reports whether v is a known, non-null value.
func isSet(v attr.Value) bool { return !v.IsNull() && !v.IsUnknown() }

// apiString maps an API string pointer to state: nil and "" are null (the
// API stores a cleared field as "").
func apiString(p *string) types.String {
	if p == nil || *p == "" {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

// clearable is the value to send for an optional string: "" clears it.
func clearable(v types.String) string {
	if v.IsNull() {
		return ""
	}
	return v.ValueString()
}

// stringSet builds a set of strings (nil → empty set).
func stringSet(in []string) types.Set {
	vals := make([]attr.Value, 0, len(in))
	for _, s := range in {
		vals = append(vals, types.StringValue(s))
	}
	return types.SetValueMust(types.StringType, vals)
}

// setStrings returns a set's strings, sorted.
func setStrings(ctx context.Context, s types.Set) ([]string, diag.Diagnostics) {
	out := []string{}
	if !isSet(s) {
		return out, nil
	}
	diags := s.ElementsAs(ctx, &out, false)
	sort.Strings(out)
	return out, diags
}

// jsonEqual reports whether two JSON texts hold the same value.
func jsonEqual(a, b string) bool {
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// jsonState maps an API JSON value to a state string: the prior text when it
// holds the same value (so formatting never shows as a change), otherwise the
// compact API JSON.
func jsonState(raw json.RawMessage, prior types.String) types.String {
	if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
		return types.StringNull()
	}
	if isSet(prior) && jsonEqual(prior.ValueString(), string(raw)) {
		return prior
	}
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return types.StringValue(string(raw))
	}
	return types.StringValue(buf.String())
}

// timeState maps an API timestamp to state, keeping the prior text when it
// names the same instant ("2027-01-01T03:00:00+03:00" == "2027-01-01T00:00:00.000Z").
func timeState(api *string, prior types.String) types.String {
	if api == nil || *api == "" {
		return types.StringNull()
	}
	if isSet(prior) && sameInstant(prior.ValueString(), *api) {
		return prior
	}
	return types.StringValue(*api)
}

func sameInstant(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA == nil && errB == nil && ta.Equal(tb)
}

// addWarnings turns API warnings into Terraform warnings.
func addWarnings(d *diag.Diagnostics, summary string, warnings []string) {
	for _, w := range warnings {
		d.AddWarning(summary, w)
	}
}
