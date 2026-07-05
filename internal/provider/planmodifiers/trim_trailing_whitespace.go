package planmodifiers

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// TrimTrailingWhitespaceString strips trailing whitespace (including
// newlines) from the planned string. Firefly III's server silently
// trims trailing whitespace on write for free-text fields like `notes`,
// so a plan value of "foo\n" produces a stored value of "foo", which
// the framework then flags as "provider produced inconsistent result".
// Trimming at plan time makes plan == stored value.
func TrimTrailingWhitespaceString() planmodifier.String {
	return trimTrailingWhitespaceStringModifier{}
}

type trimTrailingWhitespaceStringModifier struct{}

func (trimTrailingWhitespaceStringModifier) Description(context.Context) string {
	return "Strips trailing whitespace from the planned value; matches Firefly's server-side normalisation."
}

func (trimTrailingWhitespaceStringModifier) MarkdownDescription(ctx context.Context) string {
	return trimTrailingWhitespaceStringModifier{}.Description(ctx)
}

func (trimTrailingWhitespaceStringModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.PlanValue
	if resp.PlanValue.IsNull() || resp.PlanValue.IsUnknown() {
		return
	}
	trimmed := strings.TrimRight(resp.PlanValue.ValueString(), " \t\r\n")
	if trimmed != resp.PlanValue.ValueString() {
		resp.PlanValue = stringPlanValue(trimmed)
	}
}
