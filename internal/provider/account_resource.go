package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/fireflytypes"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/planmodifiers"
)

var _ resource.Resource = &accountResource{}
var _ resource.ResourceWithConfigure = &accountResource{}
var _ resource.ResourceWithImportState = &accountResource{}
var _ resource.ResourceWithValidateConfig = &accountResource{}

func NewAccountResource() resource.Resource { return &accountResource{} }

type accountResource struct{ client *firefly.Client }

// accountModel mirrors the schema for both the resource and data source.
// The provider's canonical money attribute is currency_code; currency_id
// is computed from it (server-side resolution).
type accountModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`

	Active          types.Bool   `tfsdk:"active"`
	Order           types.Int64  `tfsdk:"order"`
	IncludeNetWorth types.Bool   `tfsdk:"include_net_worth"`
	IBAN            types.String `tfsdk:"iban"`
	BIC             types.String `tfsdk:"bic"`
	AccountNumber   types.String `tfsdk:"account_number"`

	OpeningBalance     types.String                     `tfsdk:"opening_balance"`
	OpeningBalanceDate fireflytypes.DateOnlyStringValue `tfsdk:"opening_balance_date"`
	VirtualBalance     types.String                     `tfsdk:"virtual_balance"`

	CurrencyCode types.String `tfsdk:"currency_code"`
	CurrencyID   types.String `tfsdk:"currency_id"`

	AccountRole        types.String                     `tfsdk:"account_role"`
	CreditCardType     types.String                     `tfsdk:"credit_card_type"`
	MonthlyPaymentDate fireflytypes.DateOnlyStringValue `tfsdk:"monthly_payment_date"`

	LiabilityType      types.String `tfsdk:"liability_type"`
	LiabilityDirection types.String `tfsdk:"liability_direction"`
	Interest           types.String `tfsdk:"interest"`
	InterestPeriod     types.String `tfsdk:"interest_period"`

	Notes     fireflytypes.TrimmedStringValue `tfsdk:"notes"`
	Latitude  types.Float64                   `tfsdk:"latitude"`
	Longitude types.Float64                   `tfsdk:"longitude"`
	ZoomLevel types.Int64                     `tfsdk:"zoom_level"`

	// SafeDelete, when true (the default), refuses to destroy an asset
	// account whose current_balance is non-zero. Firefly cascade-deletes
	// every transaction touching the account, which is irreversible.
	SafeDelete types.Bool `tfsdk:"safe_delete"`

	CurrentBalance types.String `tfsdk:"current_balance"`
	CreatedAt      types.String `tfsdk:"created_at"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
}

func (r *accountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_account"
}

func (r *accountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III account (asset, liability, expense, revenue, or cash). `type` is immutable after creation.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, Description: "Account name. Must be unique within its type."},
			"type": schema.StringAttribute{
				Required:    true,
				Description: "Account type. One of: asset, expense, revenue, cash, liability, liabilities. Immutable; changing forces replacement.",
				Validators:  []validator.String{stringvalidator.OneOf(firefly.ValidAccountTypesWritable...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},

			"active":            schema.BoolAttribute{Optional: true, Computed: true, Description: "Whether the account is active. Defaults to true."},
			"order":             schema.Int64Attribute{Optional: true, Computed: true, Description: "Display order. Server may reassign."},
			"include_net_worth": schema.BoolAttribute{Optional: true, Computed: true, Description: "Whether this account contributes to net-worth calculations."},

			"iban":           schema.StringAttribute{Optional: true, Computed: true, Description: "IBAN. Stored uppercase; the provider uppercases on write.", PlanModifiers: []planmodifier.String{planmodifiers.UppercaseString()}},
			"bic":            schema.StringAttribute{Optional: true, Description: "BIC / SWIFT code."},
			"account_number": schema.StringAttribute{Optional: true, Description: "Account number / IBAN alternative."},

			"opening_balance":      schema.StringAttribute{Optional: true, Computed: true, Description: "Opening balance, as a string with 2 decimal places (e.g. \"1000.00\")."},
			"opening_balance_date": schema.StringAttribute{Optional: true, Computed: true, CustomType: fireflytypes.DateOnlyStringType{}, Description: "Date of the opening balance, YYYY-MM-DD. Firefly stores this as a timestamp; the custom string type absorbs the round-trip, so a timestamp in HCL is also accepted."},
			"virtual_balance":      schema.StringAttribute{Optional: true, Computed: true, Description: "Virtual balance adjustment."},

			"currency_code": schema.StringAttribute{Optional: true, Computed: true, Description: "ISO 4217 currency code (e.g. \"USD\"). Defaults to the user's primary currency. Mutually exclusive with currency_id; supply either.", PlanModifiers: []planmodifier.String{planmodifiers.UppercaseString()}},
			"currency_id":   schema.StringAttribute{Optional: true, Computed: true, Description: "Numeric Firefly currency ID. Prefer looking this up via the fireflyiii_currency data source rather than hardcoding. Mutually exclusive with currency_code."},

			"account_role":         schema.StringAttribute{Optional: true, Computed: true, Description: "Role of an asset account. Required when type=asset. One of: defaultAsset, sharedAsset, savingAsset, ccAsset, cashWalletAsset.", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidAccountRoles...)}},
			"credit_card_type":     schema.StringAttribute{Optional: true, Description: "Credit card billing model. Required when account_role=ccAsset. Only legal value is \"monthlyFull\".", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidCreditCardTypes...)}},
			"monthly_payment_date": schema.StringAttribute{Optional: true, CustomType: fireflytypes.DateOnlyStringType{}, Description: "Date credit-card debt is paid each month, YYYY-MM-DD. Firefly stores this as a timestamp; the custom string type absorbs the round-trip, so a timestamp in HCL is also accepted."},

			"liability_type":      schema.StringAttribute{Optional: true, Description: "Required when type=liability. One of: loan, debt, mortgage.", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidLiabilityTypes...)}},
			"liability_direction": schema.StringAttribute{Optional: true, Description: "Required when type=liability. One of: credit, debit.", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidLiabilityDirections...)}},
			"interest":            schema.StringAttribute{Optional: true, Description: "Liability interest rate as a string (e.g. \"5.5\")."},
			"interest_period":     schema.StringAttribute{Optional: true, Description: "How often interest is applied. One of: daily, weekly, monthly, quarterly, half-year, yearly.", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidInterestPeriods...)}},

			"notes":      schema.StringAttribute{Optional: true, CustomType: fireflytypes.TrimmedStringType{}, Description: "Free-form notes. Firefly strips trailing whitespace on write; the custom string type absorbs the round-trip so heredoc configs don't churn."},
			"latitude":   schema.Float64Attribute{Optional: true},
			"longitude":  schema.Float64Attribute{Optional: true},
			"zoom_level": schema.Int64Attribute{Optional: true},

			"safe_delete": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "When true (the default), refuses to destroy an asset account with a non-zero current_balance. Set to false to permit cascade-deletion of all linked transactions.",
			},

			"current_balance": schema.StringAttribute{Computed: true, Description: "Current balance as a string. Read-only."},
			"created_at":      schema.StringAttribute{Computed: true},
			"updated_at":      schema.StringAttribute{Computed: true},
		},
	}
}

// ValidateConfig enforces the type-conditional fields that the Firefly
// server itself will reject. Doing it client-side gives a useful diag at
// plan time instead of a 422 at apply.
func (r *accountResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg accountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// currency_code and currency_id are two ways to say the same thing.
	// Firefly's API accepts either but will error if they disagree; catch
	// both-set at plan time so the error is actionable.
	codeSet := !cfg.CurrencyCode.IsNull() && !cfg.CurrencyCode.IsUnknown() && cfg.CurrencyCode.ValueString() != ""
	idSet := !cfg.CurrencyID.IsNull() && !cfg.CurrencyID.IsUnknown() && cfg.CurrencyID.ValueString() != ""
	if codeSet && idSet {
		resp.Diagnostics.AddAttributeError(path.Root("currency_id"),
			"currency_code and currency_id are mutually exclusive",
			"Set exactly one; the provider (and Firefly) will resolve the other.")
	}

	if cfg.Type.IsNull() || cfg.Type.IsUnknown() {
		return
	}
	switch cfg.Type.ValueString() {
	case firefly.AccountTypeAsset:
		if cfg.AccountRole.IsNull() || cfg.AccountRole.IsUnknown() || cfg.AccountRole.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("account_role"), "account_role is required for asset accounts",
				"Firefly requires every asset account to specify a role (defaultAsset, sharedAsset, ...).")
		}
		if !cfg.AccountRole.IsNull() && !cfg.AccountRole.IsUnknown() && cfg.AccountRole.ValueString() == "ccAsset" {
			if cfg.CreditCardType.IsNull() || cfg.CreditCardType.IsUnknown() || cfg.CreditCardType.ValueString() == "" {
				resp.Diagnostics.AddAttributeError(path.Root("credit_card_type"), "credit_card_type is required when account_role=ccAsset",
					"Firefly requires credit-card asset accounts to declare a billing model. Only \"monthlyFull\" is supported.")
			}
			if cfg.MonthlyPaymentDate.IsNull() || cfg.MonthlyPaymentDate.IsUnknown() || cfg.MonthlyPaymentDate.ValueString() == "" {
				resp.Diagnostics.AddAttributeError(path.Root("monthly_payment_date"), "monthly_payment_date is required when account_role=ccAsset",
					"Firefly requires a monthly payment date for credit-card asset accounts.")
			}
		}
	case firefly.AccountTypeLiability, firefly.AccountTypeLiabilities:
		if cfg.LiabilityType.IsNull() || cfg.LiabilityType.IsUnknown() || cfg.LiabilityType.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("liability_type"), "liability_type is required for liability accounts",
				"Firefly requires one of: loan, debt, mortgage.")
		}
		if cfg.LiabilityDirection.IsNull() || cfg.LiabilityDirection.IsUnknown() || cfg.LiabilityDirection.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("liability_direction"), "liability_direction is required for liability accounts",
				"Firefly requires one of: credit, debit.")
		}
		if cfg.InterestPeriod.IsNull() || cfg.InterestPeriod.IsUnknown() || cfg.InterestPeriod.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("interest_period"), "interest_period is required for liability accounts",
				"Firefly requires one of: daily, weekly, monthly, quarterly, half-year, yearly.")
		}
	}
}

func (r *accountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *accountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan accountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.CreateAccount(ctx, accountToAPI(plan, true))
	if err != nil {
		resp.Diagnostics.AddError("Create account failed", err.Error())
		return
	}
	accountToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state accountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetAccount(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read account failed", err.Error())
		return
	}
	accountToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *accountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan accountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// type is RequiresReplace so by the time we get here it hasn't
	// changed; client strips it from the body anyway.
	out, err := r.client.UpdateAccount(ctx, plan.ID.ValueString(), accountToAPI(plan, false))
	if err != nil {
		resp.Diagnostics.AddError("Update account failed", err.Error())
		return
	}
	accountToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state accountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Default safe_delete=true (Null is treated as enabled). The user
	// must explicitly set safe_delete=false to allow cascade.
	safe := state.SafeDelete.IsNull() || state.SafeDelete.IsUnknown() || state.SafeDelete.ValueBool()
	if safe && state.Type.ValueString() == firefly.AccountTypeAsset {
		bal := strings.TrimSpace(state.CurrentBalance.ValueString())
		if bal != "" && bal != "0" && bal != "0.0" && bal != "0.00" && !strings.HasPrefix(bal, "0.000") {
			resp.Diagnostics.AddError(
				"Refusing to delete asset account with non-zero balance",
				fmt.Sprintf("Account %q has current_balance=%q. Set safe_delete=false to permit cascade-deletion of all linked transactions, or move funds out first.", state.Name.ValueString(), bal),
			)
			return
		}
	}
	if err := r.client.DeleteAccount(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete account failed", err.Error())
	}
}

func (r *accountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// accountToAPI builds the wire-format Account. onCreate distinguishes
// create (type is required) from update (type is stripped server-side).
func accountToAPI(m accountModel, onCreate bool) firefly.Account {
	// Firefly ignores currency_code/currency_id on revenue/expense
	// accounts (they inherit per-transaction currency and the API
	// returns the user's default when read). Sending MYR on a revenue
	// account then reading back EUR produces "provider produced
	// inconsistent result after apply"; drop both fields on the wire
	// for those types so the plan matches what the server stores.
	currencyCode := m.CurrencyCode
	currencyID := m.CurrencyID
	if t := m.Type.ValueString(); t == "revenue" || t == "expense" {
		currencyCode = types.StringNull()
		currencyID = types.StringNull()
	}
	out := firefly.Account{
		Name:               m.Name.ValueString(),
		Active:             boolFromTF(m.Active),
		Order:              intFromTF(m.Order),
		IncludeNetWorth:    boolFromTF(m.IncludeNetWorth),
		IBAN:               normaliseIBAN(strFromTF(m.IBAN)),
		BIC:                strFromTF(m.BIC),
		AccountNumber:      strFromTF(m.AccountNumber),
		OpeningBalance:     strFromTF(m.OpeningBalance),
		OpeningBalanceAt:   m.OpeningBalanceDate.AsPointer(),
		VirtualBalance:     strFromTF(m.VirtualBalance),
		CurrencyCode:       normaliseCurrencyCode(strFromTF(currencyCode)),
		CurrencyID:         strFromTF(currencyID),
		AccountRole:        strFromTF(m.AccountRole),
		CreditCardType:     strFromTF(m.CreditCardType),
		MonthlyPaymentDate: m.MonthlyPaymentDate.AsPointer(),
		LiabilityType:      strFromTF(m.LiabilityType),
		LiabilityDirection: strFromTF(m.LiabilityDirection),
		Interest:           strFromTF(m.Interest),
		InterestPeriod:     strFromTF(m.InterestPeriod),
		Notes:              m.Notes.AsPointer(),
		Latitude:           float64FromTF(m.Latitude),
		Longitude:          float64FromTF(m.Longitude),
		ZoomLevel:          intFromTF(m.ZoomLevel),
	}
	if onCreate {
		out.Type = m.Type.ValueString()
	}
	return out
}

func accountToState(out firefly.Item[firefly.Account], m *accountModel) {
	m.ID = types.StringValue(out.ID)
	m.Name = types.StringValue(out.Attributes.Name)
	if out.Attributes.Type != "" {
		m.Type = types.StringValue(out.Attributes.Type)
	}
	m.Active = boolToTF(out.Attributes.Active)
	m.Order = intToTF(out.Attributes.Order)
	m.IncludeNetWorth = boolToTF(out.Attributes.IncludeNetWorth)
	m.IBAN = strToTF(out.Attributes.IBAN)
	m.BIC = strToTF(out.Attributes.BIC)
	m.AccountNumber = strToTF(out.Attributes.AccountNumber)
	m.OpeningBalance = strToTF(out.Attributes.OpeningBalance)
	// Optional+Computed with a non-null config still requires state == plan
	// after apply, so an omitted response must not null out the plan value.
	m.OpeningBalanceDate = preserveDateIfServerEmpty(m.OpeningBalanceDate, out.Attributes.OpeningBalanceAt)
	m.VirtualBalance = strToTF(out.Attributes.VirtualBalance)
	// Firefly returns the user's default currency on revenue/expense
	// accounts regardless of what was sent (they inherit per-txn
	// currency). Trusting the server here creates permanent drift when
	// the default differs from the tf-declared value. So preserve the
	// plan-supplied currency_code, but pin currency_id (and unset
	// currency_code) to null when the plan didn't supply one — both
	// are declared Computed and would otherwise stay Unknown after
	// apply, which the framework rejects.
	if t := m.Type.ValueString(); t == "revenue" || t == "expense" {
		if m.CurrencyCode.IsUnknown() {
			m.CurrencyCode = types.StringNull()
		}
		m.CurrencyID = types.StringNull()
	} else {
		m.CurrencyCode = strToTF(out.Attributes.CurrencyCode)
		m.CurrencyID = strToTF(out.Attributes.CurrencyID)
	}
	m.AccountRole = strToTF(out.Attributes.AccountRole)
	// Firefly's Create response for ccAsset accounts omits
	// credit_card_type and monthly_payment_date even when they were
	// sent; a subsequent Read returns them. Preserve any plan-supplied
	// value if the server responded empty so terraform doesn't flag
	// "provider produced inconsistent result after apply". When the
	// server does answer, monthly_payment_date comes back as a
	// `format: date-time` timestamp, which DateOnlyString normalises to
	// the configured day.
	m.CreditCardType = preserveIfServerEmpty(m.CreditCardType, out.Attributes.CreditCardType)
	m.MonthlyPaymentDate = preserveDateIfServerEmpty(m.MonthlyPaymentDate, out.Attributes.MonthlyPaymentDate)
	m.LiabilityType = strToTF(out.Attributes.LiabilityType)
	m.LiabilityDirection = strToTF(out.Attributes.LiabilityDirection)
	m.Interest = strToTF(out.Attributes.Interest)
	m.InterestPeriod = strToTF(out.Attributes.InterestPeriod)
	m.Notes = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Notes)
	m.Latitude = float64ToTF(out.Attributes.Latitude)
	m.Longitude = float64ToTF(out.Attributes.Longitude)
	m.ZoomLevel = intToTF(out.Attributes.ZoomLevel)
	m.CurrentBalance = strToTFNonEmpty(out.Attributes.CurrentBalance)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
	// SafeDelete is provider-side state; preserve whatever's already in
	// the model. If unset (fresh Create), default to true.
	if m.SafeDelete.IsNull() || m.SafeDelete.IsUnknown() {
		m.SafeDelete = types.BoolValue(true)
	}
}

// preserveIfServerEmpty returns the server value when non-nil AND
// non-empty; otherwise keeps the caller-supplied model value. Used for
// fields Firefly's Create response drops but Read returns.
func preserveIfServerEmpty(current types.String, serverValue *string) types.String {
	if serverValue != nil && *serverValue != "" {
		return types.StringValue(*serverValue)
	}
	return current
}

// preserveDateIfServerEmpty is preserveIfServerEmpty for the
// DateOnlyStringValue model fields: the server value wins when present,
// normalised to YYYY-MM-DD, otherwise the plan value is kept.
func preserveDateIfServerEmpty(current fireflytypes.DateOnlyStringValue, serverValue *string) fireflytypes.DateOnlyStringValue {
	if serverValue != nil && *serverValue != "" {
		return fireflytypes.NewDateOnlyStringValue(*serverValue)
	}
	return current
}

func normaliseIBAN(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.ReplaceAll(*p, " ", ""))
	return &v
}

func normaliseCurrencyCode(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.TrimSpace(*p))
	return &v
}
