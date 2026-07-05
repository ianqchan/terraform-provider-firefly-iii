// Package fireflytypes holds custom terraform-plugin-framework attribute
// types used across Firefly resources.
package fireflytypes

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TrimmedString is a string attribute type whose values compare equal
// when they differ only in trailing whitespace. It exists because
// Firefly III silently trims trailing whitespace on write for free-text
// fields (notes, description, etc.), so a heredoc config of "foo\n"
// round-trips to a stored value of "foo".
//
// Terraform core enforces two consistency checks that both break in
// the presence of that server-side normalisation:
//
//   1. plan value must equal config value for Optional (or
//      Optional+Computed with non-null config) attributes;
//   2. state value after apply must equal plan value.
//
// A plan modifier cannot satisfy both simultaneously: trimming at plan
// time makes plan != config; passing config through untouched makes
// state != plan. The blessed plugin-framework escape hatch is a custom
// type implementing basetypes.StringValuableWithSemanticEquals, which
// tells terraform core to treat two values as identical for both
// checks whenever SemanticEquals returns true. This is the framework
// equivalent of SDKv2's DiffSuppressFunc.
//
// Usage:
//
//	"notes": schema.StringAttribute{
//	    Optional:   true,
//	    CustomType: fireflytypes.TrimmedStringType{},
//	}
//
// and in the resource model struct:
//
//	Notes fireflytypes.TrimmedStringValue `tfsdk:"notes"`

var (
	_ basetypes.StringTypable                    = TrimmedStringType{}
	_ basetypes.StringValuableWithSemanticEquals = TrimmedStringValue{}
)

// TrimmedStringType is the attribute type. It embeds basetypes.StringType
// so all the boilerplate (Terraform value ↔ attr.Value conversion,
// schema plumbing) is inherited.
type TrimmedStringType struct {
	basetypes.StringType
}

func (t TrimmedStringType) String() string {
	return "fireflytypes.TrimmedStringType"
}

func (t TrimmedStringType) ValueType(_ context.Context) attr.Value {
	return TrimmedStringValue{}
}

func (t TrimmedStringType) Equal(o attr.Type) bool {
	other, ok := o.(TrimmedStringType)
	if !ok {
		return false
	}
	return t.StringType.Equal(other.StringType)
}

func (t TrimmedStringType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return TrimmedStringValue{StringValue: in}, nil
}

func (t TrimmedStringType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type from StringType.ValueFromTerraform: %T", attrValue)
	}
	return TrimmedStringValue{StringValue: stringValue}, nil
}

// TrimmedStringValue is the value type. It embeds basetypes.StringValue
// so ValueString(), IsNull(), IsUnknown(), etc. all work unchanged.
type TrimmedStringValue struct {
	basetypes.StringValue
}

// NewTrimmedStringNull returns a null TrimmedStringValue.
func NewTrimmedStringNull() TrimmedStringValue {
	return TrimmedStringValue{StringValue: basetypes.NewStringNull()}
}

// NewTrimmedStringUnknown returns an unknown TrimmedStringValue.
func NewTrimmedStringUnknown() TrimmedStringValue {
	return TrimmedStringValue{StringValue: basetypes.NewStringUnknown()}
}

// NewTrimmedStringValue wraps a Go string.
func NewTrimmedStringValue(s string) TrimmedStringValue {
	return TrimmedStringValue{StringValue: basetypes.NewStringValue(s)}
}

// NewTrimmedStringPointerValue wraps a *string, mapping nil to null.
// Convenience for encoding API responses where the field is optional.
func NewTrimmedStringPointerValue(p *string) TrimmedStringValue {
	if p == nil {
		return NewTrimmedStringNull()
	}
	return NewTrimmedStringValue(*p)
}

func (v TrimmedStringValue) Type(_ context.Context) attr.Type {
	return TrimmedStringType{}
}

func (v TrimmedStringValue) Equal(o attr.Value) bool {
	other, ok := o.(TrimmedStringValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals returns true when the two values differ only in
// trailing whitespace (spaces, tabs, CR, LF). Null/unknown values are
// never semantically equal to anything (the framework handles those
// paths separately).
func (v TrimmedStringValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	other, ok := newValuable.(TrimmedStringValue)
	if !ok {
		diags.AddError(
			"Semantic Equality Type Mismatch",
			fmt.Sprintf("Expected TrimmedStringValue, got %T. Please report this to the provider developers.", newValuable),
		)
		return false, diags
	}

	if v.IsNull() || v.IsUnknown() || other.IsNull() || other.IsUnknown() {
		return false, diags
	}

	a := strings.TrimRight(v.ValueString(), " \t\r\n")
	b := strings.TrimRight(other.ValueString(), " \t\r\n")
	return a == b, diags
}

// AsPointer converts to *string for API payloads, treating null/unknown
// as nil. Trailing whitespace is stripped so the payload matches what
// the server will store — this keeps our post-apply state consistent
// with what we sent, and avoids the trimmed vs non-trimmed round-trip
// noise entirely.
func (v TrimmedStringValue) AsPointer() *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := strings.TrimRight(v.ValueString(), " \t\r\n")
	return &s
}
