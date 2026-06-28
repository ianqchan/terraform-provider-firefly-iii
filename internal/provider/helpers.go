package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

// clientFromProviderData unwraps the *firefly.Client passed to every
// resource/datasource via the Configure step. Returns false on the
// pre-Configure call (req.ProviderData == nil) which the caller must
// silently tolerate.
func clientFromResourceData(req resource.ConfigureRequest, resp *resource.ConfigureResponse) (*firefly.Client, bool) {
	if req.ProviderData == nil {
		return nil, false
	}
	c, ok := req.ProviderData.(*firefly.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data type",
			fmt.Sprintf("Expected *firefly.Client, got %T. This is a provider bug.", req.ProviderData),
		)
		return nil, false
	}
	return c, true
}

func clientFromDataSourceData(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) (*firefly.Client, bool) {
	if req.ProviderData == nil {
		return nil, false
	}
	c, ok := req.ProviderData.(*firefly.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data type",
			fmt.Sprintf("Expected *firefly.Client, got %T. This is a provider bug.", req.ProviderData),
		)
		return nil, false
	}
	return c, true
}

// ---- Framework <-> Go pointer conversions. ----
//
// The Firefly client uses pointer types (e.g. *string, *bool) so that
// omitempty can distinguish "user did not set this" from "user set this
// to the zero value". The framework's types.String / types.Bool model
// the same distinction (Null / Unknown / value) but use different
// shapes, so each resource ends up doing a lot of conversion.
//
// These helpers keep that conversion in one place.

func strFromTF(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func strToTF(p *string) types.String {
	if p == nil {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

// strToTFNonEmpty is like strToTF but maps the empty string to Null.
// Useful for Firefly fields that omit-when-empty on read.
func strToTFNonEmpty(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

func boolFromTF(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}

func boolToTF(p *bool) types.Bool {
	if p == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*p)
}

func intFromTF(v types.Int64) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	i := int(v.ValueInt64())
	return &i
}

func intToTF(p *int) types.Int64 {
	if p == nil {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*p))
}

func float64FromTF(v types.Float64) *float64 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	f := v.ValueFloat64()
	return &f
}

func float64ToTF(p *float64) types.Float64 {
	if p == nil {
		return types.Float64Null()
	}
	return types.Float64Value(*p)
}

// ctxLog is a tiny indirection so resources can log without importing
// tflog directly in every file. Most resources don't need this; kept
// here for the (small) cases where they do.
var _ = context.Background
