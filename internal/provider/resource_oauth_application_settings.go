package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	oauthApplicationSettingsID   = "oauth_application_settings"
	oauthApplicationSettingsPath = "/instance/oauth_application_settings"
)

var (
	_ resource.Resource                = &OAuthApplicationSettingsResource{}
	_ resource.ResourceWithConfigure   = &OAuthApplicationSettingsResource{}
	_ resource.ResourceWithImportState = &OAuthApplicationSettingsResource{}
)

func NewOAuthApplicationSettingsResource() resource.Resource {
	return &OAuthApplicationSettingsResource{}
}

// OAuthApplicationSettingsResource manages the instance-wide settings of the
// OAuth authorization server a Clerk instance runs: dynamic client
// registration, default and allowed scopes for dynamic clients, PKCE and the
// access token format. The Clerk Go SDK has no wrapper for these endpoints,
// so the resource calls them through the SDK backend directly.
type OAuthApplicationSettingsResource struct {
	backend clerk.Backend
}

type OAuthApplicationSettingsResourceModel struct {
	ID                                                     types.String `tfsdk:"id"`
	DynamicOAuthClientRegistration                         types.Bool   `tfsdk:"dynamic_oauth_client_registration"`
	DynamicClientAllowedScopes                             types.Set    `tfsdk:"dynamic_client_allowed_scopes"`
	DefaultScopes                                          types.Set    `tfsdk:"default_scopes"`
	OAuthJWTAccessTokens                                   types.Bool   `tfsdk:"oauth_jwt_access_tokens"`
	AudClaimEnabled                                        types.Bool   `tfsdk:"aud_claim_enabled"`
	AudClaimRefreshBackfillEnabled                         types.Bool   `tfsdk:"aud_claim_refresh_backfill_enabled"`
	PKCERequired                                           types.Bool   `tfsdk:"pkce_required"`
	ClientIDMetadataDocumentsAdvertised                    types.Bool   `tfsdk:"client_id_metadata_documents_advertised"`
	ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients types.Bool   `tfsdk:"client_id_metadata_documents_only_allow_pre_registered_clients"`
	ClientIDMetadataDocumentsBlockImplicitlyAllowedClients types.Bool   `tfsdk:"client_id_metadata_documents_block_implicitly_allowed_clients"`
	OIDCSignOutEnabled                                     types.Bool   `tfsdk:"oidc_sign_out_enabled"`
}

// oauthApplicationSettings is the API object returned by
// GET and PATCH /instance/oauth_application_settings.
type oauthApplicationSettings struct {
	clerk.APIResource
	Object                                                 string   `json:"object"`
	DynamicOAuthClientRegistration                         bool     `json:"dynamic_oauth_client_registration"`
	DynamicClientAllowedScopes                             []string `json:"dynamic_client_allowed_scopes"`
	DefaultScopes                                          []string `json:"default_scopes"`
	OAuthJWTAccessTokens                                   bool     `json:"oauth_jwt_access_tokens"`
	AudClaimEnabled                                        bool     `json:"aud_claim_enabled"`
	AudClaimRefreshBackfillEnabled                         bool     `json:"aud_claim_refresh_backfill_enabled"`
	PKCERequired                                           bool     `json:"pkce_required"`
	ClientIDMetadataDocumentsAdvertised                    bool     `json:"client_id_metadata_documents_advertised"`
	ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients bool     `json:"client_id_metadata_documents_only_allow_pre_registered_clients"`
	ClientIDMetadataDocumentsBlockImplicitlyAllowedClients bool     `json:"client_id_metadata_documents_block_implicitly_allowed_clients"`
	// OIDCSignOutEnabled is returned by the API but not documented in its
	// spec, which also does not list it as a PATCH field.
	OIDCSignOutEnabled bool `json:"oidc_sign_out_enabled"`
}

// updateOAuthApplicationSettingsParams is the PATCH body. Every field is
// omitted when empty, so only the attributes set in the configuration are
// sent and everything else on the instance is left as it is. The scope lists
// are raw JSON so that an empty set in the configuration can be sent as an
// explicit null, which resets the list.
type updateOAuthApplicationSettingsParams struct {
	clerk.APIParams
	DynamicOAuthClientRegistration                         *bool           `json:"dynamic_oauth_client_registration,omitempty"`
	DynamicClientAllowedScopes                             json.RawMessage `json:"dynamic_client_allowed_scopes,omitempty"`
	DefaultScopes                                          json.RawMessage `json:"default_scopes,omitempty"`
	OAuthJWTAccessTokens                                   *bool           `json:"oauth_jwt_access_tokens,omitempty"`
	AudClaimEnabled                                        *bool           `json:"aud_claim_enabled,omitempty"`
	AudClaimRefreshBackfillEnabled                         *bool           `json:"aud_claim_refresh_backfill_enabled,omitempty"`
	PKCERequired                                           *bool           `json:"pkce_required,omitempty"`
	ClientIDMetadataDocumentsAdvertised                    *bool           `json:"client_id_metadata_documents_advertised,omitempty"`
	ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients *bool           `json:"client_id_metadata_documents_only_allow_pre_registered_clients,omitempty"`
	ClientIDMetadataDocumentsBlockImplicitlyAllowedClients *bool           `json:"client_id_metadata_documents_block_implicitly_allowed_clients,omitempty"`
}

func (r *OAuthApplicationSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(ProviderData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			"Expected ProviderData, got something else. Please report this issue.",
		)
		return
	}
	if data.APIKey == "" {
		resp.Diagnostics.AddError(
			"Missing Clerk API Key",
			"The clerk_oauth_application_settings resource requires an api_key. Set it in the provider configuration or via the CLERK_API_KEY environment variable.",
		)
		return
	}
	r.backend = clerk.NewBackend(&clerk.BackendConfig{
		Key: clerk.String(data.APIKey),
	})
}

func (r *OAuthApplicationSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oauth_application_settings"
}

func (r *OAuthApplicationSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	optionalBool := func(description string) schema.BoolAttribute {
		return schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: description + " Leave unset to keep the instance's current value.",
			PlanModifiers: []planmodifier.Bool{
				boolplanmodifier.UseStateForUnknown(),
			},
		}
	}
	optionalScopes := func(description string) schema.SetAttribute {
		return schema.SetAttribute{
			ElementType: types.StringType,
			Optional:    true,
			Computed:    true,
			Description: description,
			PlanModifiers: []planmodifier.Set{
				setplanmodifier.UseStateForUnknown(),
			},
		}
	}

	resp.Schema = schema.Schema{
		Description: "Manages the OAuth application settings of a Clerk instance: dynamic client registration, " +
			"the scopes dynamic clients get, PKCE and the access token format. This is a singleton resource — only " +
			"one can exist per instance. Only the attributes set in the configuration are sent to Clerk; the rest " +
			"keep their current values. Destroying the resource removes it from state and leaves the settings on " +
			"the instance unchanged.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Synthetic identifier for this singleton resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"dynamic_oauth_client_registration": optionalBool(
				"Whether dynamic OAuth client registration (RFC 7591) is enabled for the instance."),
			"dynamic_client_allowed_scopes": optionalScopes(
				"The most a dynamically registered or automatically admitted Client ID Metadata Document (CIMD) " +
					"client can be granted. Built-in scope keys and custom scope keys from the instance's scope " +
					"catalog; Clerk rejects unknown keys. `default_scopes` must be a subset. Set to `[]` to remove " +
					"the instance-wide ceiling; `[]` in state means there is none. Leave unset to keep the instance's current value."),
			"default_scopes": optionalScopes(
				"Scopes assigned when a dynamically registered or first-contact CIMD client omits `scope`. " +
					"Built-in scope keys and custom scope keys from the instance's scope catalog; Clerk rejects " +
					"unknown keys and `offline_access`. Set to `[]` to reset to Clerk's defaults; `[]` in " +
					"state means Clerk's defaults apply. Leave unset to keep the instance's current value."),
			"oauth_jwt_access_tokens": optionalBool(
				"Whether OAuth access tokens are JWTs. When false, they are opaque."),
			"aud_claim_enabled": optionalBool(
				"Whether OAuth access tokens can include an `aud` claim derived from the RFC 8707 `resource` parameter."),
			"aud_claim_refresh_backfill_enabled": optionalBool(
				"Whether refresh grants without a `resource` can adopt the requested resource when audience claims are enabled."),
			"pkce_required": optionalBool(
				"Whether all new authorization-code requests must use PKCE with the S256 challenge method."),
			"client_id_metadata_documents_advertised": optionalBool(
				"Whether the instance advertises support for Client ID Metadata Documents in its OAuth authorization server metadata."),
			"client_id_metadata_documents_only_allow_pre_registered_clients": optionalBool(
				"Whether new unknown CIMD clients are rejected. Previously admitted and pre-registered clients stay admitted."),
			"client_id_metadata_documents_block_implicitly_allowed_clients": optionalBool(
				"Whether recorded implicitly allowed CIMD clients are rejected on future lookups. Does not revoke issued access tokens."),
			"oidc_sign_out_enabled": schema.BoolAttribute{
				Computed: true,
				Description: "Whether OIDC sign-out is enabled, as reported by the API. Read-only: the field is " +
					"returned by the API but not documented, and Clerk's API reference does not list it as updatable.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *OAuthApplicationSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Config, &resp.State, &resp.Diagnostics)
	tflog.Debug(ctx, "Created OAuth application settings")
}

func (r *OAuthApplicationSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Config, &resp.State, &resp.Diagnostics)
	tflog.Debug(ctx, "Updated OAuth application settings")
}

// apply sends the configured attributes, and only those, then stores what
// Clerk returns. Building the request from the configuration rather than the
// plan keeps unset attributes, whose plan values come from prior state, out of
// the request.
func (r *OAuthApplicationSettingsResource) apply(ctx context.Context, config tfConfigGetter, state stateSetter, diags *diag.Diagnostics) {
	var model OAuthApplicationSettingsResourceModel
	diags.Append(config.Get(ctx, &model)...)
	if diags.HasError() {
		return
	}

	params, d := buildOAuthApplicationSettingsParams(ctx, &model)
	diags.Append(d...)
	if diags.HasError() {
		return
	}

	// A configuration that sets nothing changes nothing: read the current
	// settings instead of sending an empty PATCH.
	apiReq := clerk.NewAPIRequest(http.MethodGet, oauthApplicationSettingsPath)
	if !reflect.DeepEqual(*params, updateOAuthApplicationSettingsParams{}) {
		apiReq = clerk.NewAPIRequest(http.MethodPatch, oauthApplicationSettingsPath)
		apiReq.SetParams(params)
	}
	settings := &oauthApplicationSettings{}
	if err := r.backend.Call(ctx, apiReq, settings); err != nil {
		action := "update"
		if apiReq.Method == http.MethodGet {
			action = "read"
		}
		diags.AddError("Unable to "+action+" OAuth application settings", err.Error())
		return
	}

	diags.Append(mapOAuthApplicationSettingsToModel(ctx, settings, &model)...)
	if diags.HasError() {
		return
	}
	diags.Append(state.Set(ctx, &model)...)
}

func (r *OAuthApplicationSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OAuthApplicationSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings := &oauthApplicationSettings{}
	if err := r.backend.Call(ctx, clerk.NewAPIRequest(http.MethodGet, oauthApplicationSettingsPath), settings); err != nil {
		resp.Diagnostics.AddError("Unable to read OAuth application settings", err.Error())
		return
	}

	resp.Diagnostics.Append(mapOAuthApplicationSettingsToModel(ctx, settings, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete only forgets the settings. There is no "unset" for them, and
// resetting an authorization server's settings to Clerk's defaults could lock
// out clients that rely on them.
func (r *OAuthApplicationSettingsResource) Delete(ctx context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	tflog.Debug(ctx, "Removed OAuth application settings from state; the instance's settings are unchanged")
}

func (r *OAuthApplicationSettingsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), oauthApplicationSettingsID)...)
}

type tfConfigGetter interface {
	Get(context.Context, any) diag.Diagnostics
}

type stateSetter interface {
	Set(context.Context, any) diag.Diagnostics
}

func buildOAuthApplicationSettingsParams(ctx context.Context, model *OAuthApplicationSettingsResourceModel) (*updateOAuthApplicationSettingsParams, diag.Diagnostics) {
	var diags diag.Diagnostics
	params := &updateOAuthApplicationSettingsParams{}

	boolParam := func(value types.Bool) *bool {
		if value.IsNull() || value.IsUnknown() {
			return nil
		}
		return clerk.Bool(value.ValueBool())
	}
	// An empty set is sent as null, which resets the list on Clerk's side:
	// Clerk's default scopes, or no allowed-scopes ceiling.
	scopesParam := func(value types.Set) json.RawMessage {
		if value.IsNull() || value.IsUnknown() {
			return nil
		}
		var scopes []string
		diags.Append(value.ElementsAs(ctx, &scopes, false)...)
		if len(scopes) == 0 {
			return json.RawMessage("null")
		}
		raw, err := json.Marshal(scopes)
		if err != nil {
			diags.AddError("Unable to encode scopes", err.Error())
			return nil
		}
		return raw
	}

	params.DynamicOAuthClientRegistration = boolParam(model.DynamicOAuthClientRegistration)
	params.DynamicClientAllowedScopes = scopesParam(model.DynamicClientAllowedScopes)
	params.DefaultScopes = scopesParam(model.DefaultScopes)
	params.OAuthJWTAccessTokens = boolParam(model.OAuthJWTAccessTokens)
	params.AudClaimEnabled = boolParam(model.AudClaimEnabled)
	params.AudClaimRefreshBackfillEnabled = boolParam(model.AudClaimRefreshBackfillEnabled)
	params.PKCERequired = boolParam(model.PKCERequired)
	params.ClientIDMetadataDocumentsAdvertised = boolParam(model.ClientIDMetadataDocumentsAdvertised)
	params.ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients = boolParam(model.ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients)
	params.ClientIDMetadataDocumentsBlockImplicitlyAllowedClients = boolParam(model.ClientIDMetadataDocumentsBlockImplicitlyAllowedClients)
	return params, diags
}

// mapOAuthApplicationSettingsToModel overwrites model with Clerk's settings.
// Clerk reports a reset scope list as null; it is stored as an empty set,
// the configuration value that requests the reset, so a configured `[]`, a
// removed attribute and an import all agree with state.
func mapOAuthApplicationSettingsToModel(ctx context.Context, settings *oauthApplicationSettings, model *OAuthApplicationSettingsResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	scopes := func(values []string) types.Set {
		if values == nil {
			values = []string{}
		}
		set, d := types.SetValueFrom(ctx, types.StringType, values)
		diags.Append(d...)
		return set
	}

	model.ID = types.StringValue(oauthApplicationSettingsID)
	model.DynamicOAuthClientRegistration = types.BoolValue(settings.DynamicOAuthClientRegistration)
	model.DynamicClientAllowedScopes = scopes(settings.DynamicClientAllowedScopes)
	model.DefaultScopes = scopes(settings.DefaultScopes)
	model.OAuthJWTAccessTokens = types.BoolValue(settings.OAuthJWTAccessTokens)
	model.AudClaimEnabled = types.BoolValue(settings.AudClaimEnabled)
	model.AudClaimRefreshBackfillEnabled = types.BoolValue(settings.AudClaimRefreshBackfillEnabled)
	model.PKCERequired = types.BoolValue(settings.PKCERequired)
	model.ClientIDMetadataDocumentsAdvertised = types.BoolValue(settings.ClientIDMetadataDocumentsAdvertised)
	model.ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients = types.BoolValue(settings.ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients)
	model.ClientIDMetadataDocumentsBlockImplicitlyAllowedClients = types.BoolValue(settings.ClientIDMetadataDocumentsBlockImplicitlyAllowedClients)
	model.OIDCSignOutEnabled = types.BoolValue(settings.OIDCSignOutEnabled)
	return diags
}
