// Package planmodifiers holds reusable string/bool/etc plan modifiers
// shared across resources.
package planmodifiers

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// UppercaseString returns a plan modifier that uppercases the planned
// value for a string attribute. Useful for fields the Firefly server
// itself normalises to uppercase (IBAN, ISO 4217 currency codes), so
// `terraform plan` after `terraform apply` is silent even if the user
// originally wrote a lowercase value in HCL.
//
// The modifier only acts on configured values; computed/null/unknown
// planned values are left alone so refresh-only or fresh-create flows
// don't surprise the framework.
func UppercaseString() planmodifier.String {
	return uppercaseStringModifier{}
}

type uppercaseStringModifier struct{}

func (uppercaseStringModifier) Description(context.Context) string {
	return "Uppercases the planned string value so it matches the server-side normalisation."
}

func (uppercaseStringModifier) MarkdownDescription(ctx context.Context) string {
	return uppercaseStringModifier{}.Description(ctx)
}

func (uppercaseStringModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v := strings.ToUpper(strings.ReplaceAll(req.ConfigValue.ValueString(), " ", ""))
	// Mutate PlanValue directly via the framework helpers.
	resp.PlanValue = req.PlanValue
	if resp.PlanValue.IsNull() || resp.PlanValue.IsUnknown() {
		return
	}
	if resp.PlanValue.ValueString() != v {
		// Re-wrap with the normalised value.
		resp.PlanValue = stringPlanValue(v)
	}
}
