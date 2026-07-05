package provider

import (
	"context"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

// Version is overridden at build time via -ldflags. Used in User-Agent.
var Version = "dev"

// New returns a constructor for the provider, wired with the build-time
// version string. The Terraform plugin runtime calls New().
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &fireflyProvider{version: version}
	}
}

type fireflyProvider struct {
	version string
}

// Metadata sets the provider TypeName used as the prefix for every
// resource and data source ("fireflyiii_account", etc.).
//
// We deliberately use "fireflyiii" (no hyphen) even though the repo and
// registry source contain "firefly-iii"; HCL identifiers must match
// [a-z][a-z0-9_]* so the hyphenated form is illegal here. See README §
// Naming.
func (p *fireflyProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "fireflyiii"
	resp.Version = p.version
}

// providerModel is the decoded form of the provider's HCL config block.
type providerModel struct {
	BaseURL            types.String `tfsdk:"base_url"`
	Token              types.String `tfsdk:"token"`
	InsecureSkipVerify types.Bool   `tfsdk:"insecure_skip_verify"`
	RequestTimeoutSec  types.Int64  `tfsdk:"request_timeout_seconds"`
	ExtraHeaders       types.Map    `tfsdk:"extra_headers"`
}

func (p *fireflyProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Firefly III (https://www.firefly-iii.org) objects as Terraform resources.",
		Attributes: map[string]schema.Attribute{
			"base_url": schema.StringAttribute{
				Description: "Root URL of the Firefly III instance, without the `/api` suffix (e.g. `https://finance.example.com`). May also be set via FIREFLYIII_BASE_URL.",
				Optional:    true,
			},
			"token": schema.StringAttribute{
				Description: "Personal Access Token created in Firefly under Profile → OAuth → Personal access tokens. May also be set via FIREFLYIII_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"insecure_skip_verify": schema.BoolAttribute{
				Description: "Skip TLS certificate verification. Only useful for Firefly instances behind self-signed certs on a trusted network. Defaults to false.",
				Optional:    true,
			},
			"request_timeout_seconds": schema.Int64Attribute{
				Description: "Per-request HTTP timeout in seconds. Defaults to 30.",
				Optional:    true,
			},
			"extra_headers": schema.MapAttribute{
				Description: "Extra HTTP headers to set on every request. Intended for edge auth that layers on top of the Firefly PAT (e.g. X-API-Key at an Envoy Gateway apiKeyAuth SecurityPolicy, cf-access-client-id / cf-access-client-secret for Cloudflare Access service tokens). Reserved headers set by the client (Authorization, Accept, Content-Type, User-Agent, X-Trace-Id) are silently ignored.",
				Optional:    true,
				Sensitive:   true,
				ElementType: types.StringType,
			},
		},
	}
}

// Configure builds the firefly.Client used by every resource and data
// source. It runs once at provider startup. Any missing-config error
// here aborts the run before Terraform attempts to read or mutate
// anything.
func (p *fireflyProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	baseURL := stringOrEnv(cfg.BaseURL, "FIREFLYIII_BASE_URL")
	token := stringOrEnv(cfg.Token, "FIREFLYIII_TOKEN")

	if baseURL == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("base_url"),
			"Missing Firefly III base URL",
			"Set provider.base_url in HCL or the FIREFLYIII_BASE_URL environment variable.",
		)
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Missing Firefly III token",
			"Set provider.token in HCL or the FIREFLYIII_TOKEN environment variable.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	var opts []firefly.Option
	if !cfg.InsecureSkipVerify.IsNull() && cfg.InsecureSkipVerify.ValueBool() {
		opts = append(opts, firefly.WithInsecureSkipVerify())
		resp.Diagnostics.AddWarning(
			"TLS verification disabled",
			"insecure_skip_verify=true. The provider will not validate the Firefly server's TLS certificate.",
		)
	}
	if !cfg.RequestTimeoutSec.IsNull() && cfg.RequestTimeoutSec.ValueInt64() > 0 {
		opts = append(opts, firefly.WithTimeout(time.Duration(cfg.RequestTimeoutSec.ValueInt64())*time.Second))
	}
	if !cfg.ExtraHeaders.IsNull() && !cfg.ExtraHeaders.IsUnknown() {
		raw := make(map[string]string, len(cfg.ExtraHeaders.Elements()))
		resp.Diagnostics.Append(cfg.ExtraHeaders.ElementsAs(ctx, &raw, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if len(raw) > 0 {
			opts = append(opts, firefly.WithExtraHeaders(raw))
		}
	}

	client, err := firefly.NewClient(baseURL, token, opts...)
	if err != nil {
		resp.Diagnostics.AddError("Failed to construct Firefly III client", err.Error())
		return
	}

	about, err := client.Health(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to reach Firefly III",
			"GET "+client.BaseURL()+"/api/v1/about failed: "+err.Error(),
		)
		return
	}
	tflog.Info(ctx, "connected to Firefly III", map[string]any{
		"version":     about.Version,
		"api_version": about.APIVersion,
		"base_url":    client.BaseURL(),
	})

	// Make the client available to all resources and data sources.
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *fireflyProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewCategoryResource,
		NewTagResource,
		NewBudgetResource,
		NewBudgetLimitResource,
		NewAccountResource,
		NewRuleGroupResource,
		NewRuleResource,
	}
}

func (p *fireflyProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewCategoryDataSource,
		NewTagDataSource,
		NewBudgetDataSource,
		NewAccountDataSource,
		NewCurrencyDataSource,
		NewRuleGroupDataSource,
		NewRuleDataSource,
	}
}

func stringOrEnv(s types.String, envVar string) string {
	if !s.IsNull() && !s.IsUnknown() && s.ValueString() != "" {
		return s.ValueString()
	}
	return os.Getenv(envVar)
}
