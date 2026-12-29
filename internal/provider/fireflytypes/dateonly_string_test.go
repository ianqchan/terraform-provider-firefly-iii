package fireflytypes

import (
	"context"
	"testing"
)

func TestDateOnly(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"already a date", "2026-01-15", "2026-01-15"},
		{"midnight in app timezone", "2026-01-15T00:00:00+08:00", "2026-01-15"},
		{"midnight UTC", "2026-01-15T00:00:00+00:00", "2026-01-15"},
		{"end of day", "2026-04-30T23:59:59+00:00", "2026-04-30"},
		{"offset without colon", "2026-01-15T00:00:00+0000", "2026-01-15"},
		{"surrounding whitespace", " 2026-01-15T00:00:00+08:00 ", "2026-01-15"},
		// The day must be read in the server's offset, not UTC: 00:30 at
		// +08:00 is the 15th there but 2026-01-14T16:30Z.
		{"early morning positive offset", "2026-01-15T00:30:00+08:00", "2026-01-15"},
		{"empty", "", ""},
		{"garbage passes through", "not-a-date", "not-a-date"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DateOnly(tc.in); got != tc.want {
				t.Errorf("DateOnly(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestDateOnlyStringValueConstructors(t *testing.T) {
	if got := NewDateOnlyStringPointerValue(nil); !got.IsNull() {
		// Null is what an unset optional field must map to; Unknown would
		// trip the "computed attributes must be known after apply" rule.
		t.Errorf("NewDateOnlyStringPointerValue(nil) = %v, want null", got)
	}
	if got := NewDateOnlyStringUnknown(); !got.IsUnknown() {
		t.Errorf("NewDateOnlyStringUnknown() = %v, want unknown", got)
	}
	ts := "2026-01-15T00:00:00+08:00"
	if got := NewDateOnlyStringPointerValue(&ts); got.ValueString() != "2026-01-15" {
		t.Errorf("NewDateOnlyStringPointerValue(ptr) = %q, want 2026-01-15", got.ValueString())
	}
	if p := NewDateOnlyStringValue("2026-01-15T00:00:00+08:00").AsPointer(); p == nil || *p != "2026-01-15" {
		t.Errorf("AsPointer() = %v, want pointer to 2026-01-15", p)
	}
	if p := NewDateOnlyStringNull().AsPointer(); p != nil {
		t.Errorf("null AsPointer() = %v, want nil", p)
	}
}

func TestDateOnlyStringSemanticEquals(t *testing.T) {
	ctx := context.Background()
	equal := []struct{ a, b string }{
		{"2026-01-15", "2026-01-15T00:00:00+08:00"},
		{"2026-01-15T00:00:00+08:00", "2026-01-15"},
		{"2026-01-15T00:00:00+00:00", "2026-01-15T23:59:59+00:00"},
		{"2026-01-15", "2026-01-15"},
	}
	for _, tc := range equal {
		a := NewDateOnlyStringValue(tc.a)
		ok, diags := a.StringSemanticEquals(ctx, NewDateOnlyStringValue(tc.b))
		if diags.HasError() {
			t.Fatalf("%q vs %q: unexpected diags %v", tc.a, tc.b, diags)
		}
		if !ok {
			t.Errorf("%q and %q should be semantically equal", tc.a, tc.b)
		}
	}

	different := []struct{ a, b string }{
		{"2026-01-15", "2026-01-20"},
		{"2026-01-15T00:00:00+08:00", "2026-01-16T00:00:00+08:00"},
	}
	for _, tc := range different {
		a := NewDateOnlyStringValue(tc.a)
		ok, _ := a.StringSemanticEquals(ctx, NewDateOnlyStringValue(tc.b))
		if ok {
			t.Errorf("%q and %q name different days and must not be equal", tc.a, tc.b)
		}
	}

	// A real day change must still register as drift, otherwise the
	// attribute silently stops being managed.
	remote := NewDateOnlyStringValue("2026-02-03T00:00:00+08:00")
	local := NewDateOnlyStringValue("2026-01-15")
	if ok, _ := local.StringSemanticEquals(ctx, remote); ok {
		t.Error("editing the date in the Firefly UI must show up as drift")
	}
}
