package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &currencyDataSource{}
var _ datasource.DataSourceWithConfigure = &currencyDataSource{}

// NewCurrencyDataSource resolves a Firefly currency by its ISO 4217
// code (e.g. "MYR"). The primary use case is populating currency_id on
// resources that need the numeric Firefly ID without hardcoding it:
//
//	data "fireflyiii_currency" "myr" { code = "MYR" }
//
//	resource "fireflyiii_budget_limit" "monthly_food" {
//	  currency_id = data.fireflyiii_currency.myr.id
//	  ...
//	}
//
// Currencies are installation-level configuration in Firefly and are
// not managed by this provider — only read.
func NewCurrencyDataSource() datasource.DataSource { return &currencyDataSource{} }

type currencyDataSource struct {
	client *firefly.Client
}

type currencyDataModel struct {
	ID            types.String `tfsdk:"id"`
	Code          types.String `tfsdk:"code"`
	Name          types.String `tfsdk:"name"`
	Symbol        types.String `tfsdk:"symbol"`
	DecimalPlaces types.Int64  `tfsdk:"decimal_places"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	Default       types.Bool   `tfsdk:"default"`
	Primary       types.Bool   `tfsdk:"primary"`
	Native        types.Bool   `tfsdk:"native"`
	CreatedAt     types.String `tfsdk:"created_at"`
	UpdatedAt     types.String `tfsdk:"updated_at"`
}

func (d *currencyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_currency"
}

func (d *currencyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up a Firefly III currency by ISO 4217 code. Currencies are server-side configuration; this data source is read-only.",
		Attributes: map[string]schema.Attribute{
			"code": schema.StringAttribute{
				Description: "ISO 4217 currency code (e.g. \"MYR\", \"USD\"). Case-insensitive; normalised to uppercase before lookup.",
				Required:    true,
			},

			"id":             schema.StringAttribute{Description: "Numeric Firefly currency ID.", Computed: true},
			"name":           schema.StringAttribute{Description: "Human-readable currency name (e.g. \"Malaysian ringgit\").", Computed: true},
			"symbol":         schema.StringAttribute{Description: "Currency symbol (e.g. \"RM\", \"$\").", Computed: true},
			"decimal_places": schema.Int64Attribute{Description: "Number of decimal places (typically 2, sometimes 0 or 3).", Computed: true},
			"enabled":        schema.BoolAttribute{Description: "Whether the currency is available for use.", Computed: true},
			"default":        schema.BoolAttribute{Description: "Whether this is the user's default currency.", Computed: true},
			"primary":        schema.BoolAttribute{Description: "Whether this is Firefly's primary (installation-wide) currency.", Computed: true},
			"native":         schema.BoolAttribute{Description: "Whether this is a native (shipped-with-Firefly) currency, as opposed to a user-added one.", Computed: true},
			"created_at":     schema.StringAttribute{Computed: true},
			"updated_at":     schema.StringAttribute{Computed: true},
		},
	}
}

func (d *currencyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *currencyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg currencyDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	code := strings.ToUpper(strings.TrimSpace(cfg.Code.ValueString()))
	if code == "" {
		resp.Diagnostics.AddError("Missing currency code", "`code` must be a non-empty ISO 4217 currency code.")
		return
	}

	out, err := d.client.GetCurrency(ctx, code)
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.Diagnostics.AddError(
				"Currency not found",
				fmt.Sprintf("No Firefly currency with code %q. Enable or create it in the Firefly UI first (Options → Currencies).", code),
			)
			return
		}
		resp.Diagnostics.AddError("Read currency failed", err.Error())
		return
	}

	cfg.ID = types.StringValue(out.ID)
	cfg.Code = types.StringValue(out.Attributes.Code)
	cfg.Name = types.StringValue(out.Attributes.Name)
	cfg.Symbol = types.StringValue(out.Attributes.Symbol)
	cfg.DecimalPlaces = types.Int64Value(int64(out.Attributes.DecimalPlaces))
	cfg.Enabled = types.BoolValue(out.Attributes.Enabled)
	cfg.Default = types.BoolValue(out.Attributes.Default)
	cfg.Primary = types.BoolValue(out.Attributes.Primary)
	cfg.Native = types.BoolValue(out.Attributes.Native)
	cfg.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	cfg.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)

	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
