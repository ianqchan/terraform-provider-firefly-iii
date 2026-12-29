package fireflytypes

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// DateOnlyString is a string attribute type whose values compare equal when
// they denote the same calendar day. It exists because Firefly III declares
// several date attributes as `format: date-time`: it accepts a plain
// "2026-01-15" on write and echoes back a full timestamp in the application
// timezone, "2026-01-15T00:00:00+08:00".
//
// Storing that response verbatim on an Optional (or Required) attribute that
// is not Computed breaks the post-apply consistency check:
//
//	Error: Provider produced inconsistent result after apply
//	When applying changes to fireflyiii_account.maybank_credit, provider
//	produced an unexpected new value: .monthly_payment_date: was
//	cty.StringVal("2026-01-15"), but now
//	cty.StringVal("2026-01-15T00:00:00+08:00").
//
// Normalising the state alone fixes the reported error but still rejects HCL
// written in timestamp form, because a plan modifier that rewrites the plan
// to match the normalised state diverges from a non-null config and trips the
// other check (see the discussion in trimmed_string.go). Semantic equality
// covers both: core treats the two spellings of the same day as identical for
// the plan and the post-apply comparison, so no plan modifier is needed.
//
// State is still written in canonical YYYY-MM-DD form by
// NewDateOnlyStringPointerValue, so `terraform show` and any reference to the
// attribute read as a date rather than a timestamp, and a genuine change of
// day in the Firefly UI still shows up as drift.
//
// Usage:
//
//	"monthly_payment_date": schema.StringAttribute{
//	    Optional:   true,
//	    CustomType: fireflytypes.DateOnlyStringType{},
//	}
//
// and in the resource model struct:
//
//	MonthlyPaymentDate fireflytypes.DateOnlyStringValue `tfsdk:"monthly_payment_date"`

// dateOnlyLayouts are the timestamp shapes Firefly has emitted for its
// `format: date-time` fields: RFC 3339, and the older `+0000` offset form.
var dateOnlyLayouts = []string{time.RFC3339, "2006-01-02T15:04:05-0700"}

// DateOnly reduces a Firefly date-time value to its YYYY-MM-DD calendar day.
// The day is read in the offset the server returned rather than converted to
// UTC, so a date the server stored as local midnight keeps the day the user
// wrote. Values that do not parse as a timestamp — including a plain
// YYYY-MM-DD — are returned unchanged.
func DateOnly(s string) string {
	s = strings.TrimSpace(s)
	for _, layout := range dateOnlyLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return s
}

var (
	_ basetypes.StringTypable                    = DateOnlyStringType{}
	_ basetypes.StringValuableWithSemanticEquals = DateOnlyStringValue{}
)

// DateOnlyStringType is the attribute type. It embeds basetypes.StringType so
// the schema plumbing and Terraform value conversion are inherited.
type DateOnlyStringType struct {
	basetypes.StringType
}

func (t DateOnlyStringType) String() string {
	return "fireflytypes.DateOnlyStringType"
}

func (t DateOnlyStringType) ValueType(_ context.Context) attr.Value {
	return DateOnlyStringValue{}
}

func (t DateOnlyStringType) Equal(o attr.Type) bool {
	other, ok := o.(DateOnlyStringType)
	if !ok {
		return false
	}
	return t.StringType.Equal(other.StringType)
}

func (t DateOnlyStringType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return DateOnlyStringValue{StringValue: in}, nil
}

func (t DateOnlyStringType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type from StringType.ValueFromTerraform: %T", attrValue)
	}
	return DateOnlyStringValue{StringValue: stringValue}, nil
}

// DateOnlyStringValue is the value type. It embeds basetypes.StringValue so
// ValueString(), IsNull(), IsUnknown(), etc. all work unchanged.
type DateOnlyStringValue struct {
	basetypes.StringValue
}

// NewDateOnlyStringNull returns a null DateOnlyStringValue.
func NewDateOnlyStringNull() DateOnlyStringValue {
	return DateOnlyStringValue{StringValue: basetypes.NewStringNull()}
}

// NewDateOnlyStringUnknown returns an unknown DateOnlyStringValue.
func NewDateOnlyStringUnknown() DateOnlyStringValue {
	return DateOnlyStringValue{StringValue: basetypes.NewStringUnknown()}
}

// NewDateOnlyStringValue wraps a Go string, normalising it to YYYY-MM-DD.
func NewDateOnlyStringValue(s string) DateOnlyStringValue {
	return DateOnlyStringValue{StringValue: basetypes.NewStringValue(DateOnly(s))}
}

// NewDateOnlyStringPointerValue wraps a *string, mapping nil to null.
// Convenience for encoding API responses where the field is optional.
func NewDateOnlyStringPointerValue(p *string) DateOnlyStringValue {
	if p == nil {
		return NewDateOnlyStringNull()
	}
	return NewDateOnlyStringValue(*p)
}

func (v DateOnlyStringValue) Type(_ context.Context) attr.Type {
	return DateOnlyStringType{}
}

func (v DateOnlyStringValue) Equal(o attr.Value) bool {
	other, ok := o.(DateOnlyStringValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals returns true when both values name the same calendar
// day, ignoring the time-of-day and offset Firefly attaches to it.
// Null/unknown values are never semantically equal to anything; the framework
// handles those paths separately, which is what keeps the
// preserve-when-the-server-omitted-the-field logic distinguishable.
func (v DateOnlyStringValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	other, ok := newValuable.(DateOnlyStringValue)
	if !ok {
		diags.AddError(
			"Semantic Equality Type Mismatch",
			fmt.Sprintf("Expected DateOnlyStringValue, got %T. Please report this to the provider developers.", newValuable),
		)
		return false, diags
	}

	if v.IsNull() || v.IsUnknown() || other.IsNull() || other.IsUnknown() {
		return false, diags
	}

	return DateOnly(v.ValueString()) == DateOnly(other.ValueString()), diags
}

// AsPointer converts to *string for API payloads, treating null/unknown as
// nil. The value is normalised to YYYY-MM-DD on the way out as well, so the
// payload always matches what the provider records in state.
func (v DateOnlyStringValue) AsPointer() *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := DateOnly(v.ValueString())
	return &s
}
