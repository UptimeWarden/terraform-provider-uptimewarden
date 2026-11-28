package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// After import the state holds the API's form of the expiry; a configuration
// naming the same instant with an offset must plan no change.
func TestSameInstantKeepsState(t *testing.T) {
	cases := []struct {
		config, state string
		keep          bool
	}{
		{"2027-06-01T00:00:00+03:00", "2027-05-31T21:00:00.000Z", true},
		{"2027-06-01T00:00:00Z", "2027-06-01T00:00:00.000Z", true},
		{"2027-06-02T00:00:00Z", "2027-06-01T00:00:00.000Z", false},
	}
	for _, c := range cases {
		req := planmodifier.StringRequest{ConfigValue: types.StringValue(c.config), StateValue: types.StringValue(c.state), PlanValue: types.StringValue(c.config)}
		resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
		sameInstantKeepsState{}.PlanModifyString(context.Background(), req, resp)
		if got := resp.PlanValue.ValueString() == c.state; got != c.keep {
			t.Errorf("%s vs %s: kept state = %v, want %v", c.config, c.state, got, c.keep)
		}
	}
}
