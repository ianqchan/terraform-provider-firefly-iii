package planmodifiers

import "github.com/hashicorp/terraform-plugin-framework/types"

// stringPlanValue is a tiny wrapper so the modifier file doesn't import
// the heavyweight types package directly. Kept in its own file so it can
// be replaced with a different value constructor in tests if needed.
func stringPlanValue(s string) types.String { return types.StringValue(s) }
