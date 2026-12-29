package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/fireflytypes"
)

// The reported failure: Firefly declares monthly_payment_date and
// opening_balance_date as `format: date-time`, so it stores "2026-01-15" as
// local midnight and hands back a full timestamp. Because
// monthly_payment_date is Optional and not Computed, storing that string
// verbatim failed the post-apply consistency check:
//
//	Provider produced inconsistent result after apply: .monthly_payment_date:
//	was cty.StringVal("2026-01-15"), but now
//	cty.StringVal("2026-01-15T00:00:00+08:00")
func TestAccountToStateNormalisesDateTimes(t *testing.T) {
	mpd := "2026-01-15T00:00:00+08:00"
	obd := "2026-01-01T00:00:00+08:00"
	item := firefly.Item[firefly.Account]{ID: "50", Attributes: firefly.Account{
		Name:               "Maybank Credit",
		Type:               firefly.AccountTypeAsset,
		MonthlyPaymentDate: &mpd,
		OpeningBalanceAt:   &obd,
	}}

	state := accountModel{
		MonthlyPaymentDate: fireflytypes.NewDateOnlyStringValue("2026-01-15"),
		OpeningBalanceDate: fireflytypes.NewDateOnlyStringValue("2026-01-01"),
	}
	accountToState(item, &state)

	if got := state.MonthlyPaymentDate.ValueString(); got != "2026-01-15" {
		t.Errorf("monthly_payment_date = %q, want 2026-01-15", got)
	}
	if got := state.OpeningBalanceDate.ValueString(); got != "2026-01-01" {
		t.Errorf("opening_balance_date = %q, want 2026-01-01", got)
	}
}

// Create can drop these fields even though they were sent, so an empty
// server response must not overwrite the plan with null.
func TestAccountToStatePreservesDatesWhenServerOmitsThem(t *testing.T) {
	item := firefly.Item[firefly.Account]{ID: "50", Attributes: firefly.Account{
		Name: "Maybank Credit",
		Type: firefly.AccountTypeAsset,
	}}

	state := accountModel{
		MonthlyPaymentDate: fireflytypes.NewDateOnlyStringValue("2026-01-15"),
		OpeningBalanceDate: fireflytypes.NewDateOnlyStringValue("2026-01-01"),
	}
	accountToState(item, &state)

	if got := state.MonthlyPaymentDate.ValueString(); got != "2026-01-15" {
		t.Errorf("monthly_payment_date = %q, want the plan value 2026-01-15", got)
	}
	if got := state.OpeningBalanceDate.ValueString(); got != "2026-01-01" {
		t.Errorf("opening_balance_date = %q, want the plan value 2026-01-01", got)
	}
}

// An unset date stays unset; preserving must not invent a value.
func TestAccountToStateLeavesDatesNullWhenNeitherSideSetsThem(t *testing.T) {
	item := firefly.Item[firefly.Account]{ID: "12", Attributes: firefly.Account{
		Name: "Maybank",
		Type: firefly.AccountTypeAsset,
	}}

	var state accountModel
	accountToState(item, &state)

	if !state.MonthlyPaymentDate.IsNull() {
		t.Errorf("monthly_payment_date = %q, want null", state.MonthlyPaymentDate.ValueString())
	}
	if !state.OpeningBalanceDate.IsNull() {
		t.Errorf("opening_balance_date = %q, want null", state.OpeningBalanceDate.ValueString())
	}
}

func TestAccountToAPISendsDateOnly(t *testing.T) {
	m := accountModel{
		Name:               types.StringValue("Maybank Credit"),
		Type:               types.StringValue(firefly.AccountTypeAsset),
		MonthlyPaymentDate: fireflytypes.NewDateOnlyStringValue("2026-01-15T00:00:00+08:00"),
	}
	out := accountToAPI(m, true)
	if out.MonthlyPaymentDate == nil || *out.MonthlyPaymentDate != "2026-01-15" {
		t.Errorf("wire monthly_payment_date = %v, want 2026-01-15", out.MonthlyPaymentDate)
	}
}
