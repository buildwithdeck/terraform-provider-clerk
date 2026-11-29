package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const oauthSettingsResponse = `{
	"object": "oauth_application_settings",
	"dynamic_oauth_client_registration": true,
	"dynamic_client_allowed_scopes": null,
	"default_scopes": ["leve:read"],
	"oauth_jwt_access_tokens": true,
	"aud_claim_enabled": false,
	"aud_claim_refresh_backfill_enabled": false,
	"pkce_required": true,
	"client_id_metadata_documents_advertised": false,
	"client_id_metadata_documents_only_allow_pre_registered_clients": false,
	"client_id_metadata_documents_block_implicitly_allowed_clients": false
}`

type recordedRequest struct {
	method string
	path   string
	body   map[string]any
}

func newOAuthSettingsTestServer(t *testing.T) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recordedRequest{method: r.Method, path: r.URL.Path}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &rec.body); err != nil {
				t.Errorf("request body is not JSON: %s", raw)
			}
		}
		requests = append(requests, rec)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(oauthSettingsResponse))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func newOAuthSettingsTestResource(serverURL string) *OAuthApplicationSettingsResource {
	return &OAuthApplicationSettingsResource{
		backend: clerk.NewBackend(&clerk.BackendConfig{
			Key: clerk.String("sk_test_x"),
			URL: clerk.String(serverURL),
		}),
	}
}

func oauthSettingsSchema(t *testing.T, r *OAuthApplicationSettingsResource) resource.SchemaResponse {
	t.Helper()
	resp := resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp
}

// nullOAuthSettingsModel is a configuration that sets nothing.
func nullOAuthSettingsModel() OAuthApplicationSettingsResourceModel {
	return OAuthApplicationSettingsResourceModel{
		ID:                                  types.StringNull(),
		DynamicOAuthClientRegistration:      types.BoolNull(),
		DynamicClientAllowedScopes:          types.SetNull(types.StringType),
		DefaultScopes:                       types.SetNull(types.StringType),
		OAuthJWTAccessTokens:                types.BoolNull(),
		AudClaimEnabled:                     types.BoolNull(),
		AudClaimRefreshBackfillEnabled:      types.BoolNull(),
		PKCERequired:                        types.BoolNull(),
		ClientIDMetadataDocumentsAdvertised: types.BoolNull(),
		ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients: types.BoolNull(),
		ClientIDMetadataDocumentsBlockImplicitlyAllowedClients: types.BoolNull(),
	}
}

func oauthSettingsConfig(t *testing.T, s resource.SchemaResponse, model OAuthApplicationSettingsResourceModel) tfsdk.Config {
	t.Helper()
	plan := tfsdk.Plan{Schema: s.Schema}
	if diags := plan.Set(context.Background(), &model); diags.HasError() {
		t.Fatalf("building config: %v", diags)
	}
	return tfsdk.Config{Schema: s.Schema, Raw: plan.Raw}
}

func stringSet(t *testing.T, values ...string) types.Set {
	t.Helper()
	set, diags := types.SetValueFrom(context.Background(), types.StringType, values)
	if diags.HasError() {
		t.Fatalf("building set: %v", diags)
	}
	return set
}

// Create sends the configured attributes and nothing else, so settings the
// configuration leaves out keep whatever value the instance has.
func TestOAuthApplicationSettingsCreateSendsOnlyConfiguredAttributes(t *testing.T) {
	server, requests := newOAuthSettingsTestServer(t)
	r := newOAuthSettingsTestResource(server.URL)
	s := oauthSettingsSchema(t, r)
	ctx := context.Background()

	config := nullOAuthSettingsModel()
	config.PKCERequired = types.BoolValue(true)
	config.DefaultScopes = stringSet(t, "leve:read")

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(ctx, resource.CreateRequest{Config: oauthSettingsConfig(t, s, config)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", resp.Diagnostics)
	}

	if len(*requests) != 1 {
		t.Fatalf("expected one request, got %v", *requests)
	}
	got := (*requests)[0]
	if got.method != http.MethodPatch || got.path != oauthApplicationSettingsPath {
		t.Fatalf("expected PATCH %s, got %s %s", oauthApplicationSettingsPath, got.method, got.path)
	}
	want := map[string]any{"pkce_required": true, "default_scopes": []any{"leve:read"}}
	if !reflect.DeepEqual(got.body, want) {
		t.Fatalf("PATCH body = %v, want %v", got.body, want)
	}

	var state OAuthApplicationSettingsResourceModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	if state.ID.ValueString() != oauthApplicationSettingsID {
		t.Errorf("id = %q", state.ID.ValueString())
	}
	// Unset attributes come back from the API response.
	if !state.DynamicOAuthClientRegistration.ValueBool() || !state.OAuthJWTAccessTokens.ValueBool() {
		t.Errorf("unset attributes not filled from the response: %+v", state)
	}
	if !state.DynamicClientAllowedScopes.IsNull() {
		t.Errorf("null allowed scopes should stay null, got %v", state.DynamicClientAllowedScopes)
	}
	if !state.DefaultScopes.Equal(stringSet(t, "leve:read")) {
		t.Errorf("default_scopes = %v", state.DefaultScopes)
	}
}

// Update builds its request from the configuration too: an attribute removed
// from the configuration keeps its prior state value in the plan, and must not
// be sent back to Clerk.
func TestOAuthApplicationSettingsUpdateSendsOnlyConfiguredAttributes(t *testing.T) {
	server, requests := newOAuthSettingsTestServer(t)
	r := newOAuthSettingsTestResource(server.URL)
	s := oauthSettingsSchema(t, r)
	ctx := context.Background()

	config := nullOAuthSettingsModel()
	config.DynamicOAuthClientRegistration = types.BoolValue(true)

	plan := config
	plan.ID = types.StringValue(oauthApplicationSettingsID)
	plan.PKCERequired = types.BoolValue(true) // from prior state
	plan.DefaultScopes = stringSet(t, "leve:read")
	planValue := tfsdk.Plan{Schema: s.Schema}
	if diags := planValue.Set(ctx, &plan); diags.HasError() {
		t.Fatalf("building plan: %v", diags)
	}

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Update(ctx, resource.UpdateRequest{Config: oauthSettingsConfig(t, s, config), Plan: planValue}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update failed: %v", resp.Diagnostics)
	}

	want := map[string]any{"dynamic_oauth_client_registration": true}
	if len(*requests) != 1 || !reflect.DeepEqual((*requests)[0].body, want) {
		t.Fatalf("expected one PATCH with body %v, got %v", want, *requests)
	}
}

// Read must never write: a refresh that patched the instance would change it
// on every plan.
func TestOAuthApplicationSettingsReadIsGetOnly(t *testing.T) {
	server, requests := newOAuthSettingsTestServer(t)
	r := newOAuthSettingsTestResource(server.URL)
	s := oauthSettingsSchema(t, r)
	ctx := context.Background()

	prior := nullOAuthSettingsModel()
	prior.ID = types.StringValue(oauthApplicationSettingsID)
	prior.PKCERequired = types.BoolValue(false)
	prior.DynamicClientAllowedScopes = stringSet(t, "profile")
	state := tfsdk.State{Schema: s.Schema}
	if diags := state.Set(ctx, &prior); diags.HasError() {
		t.Fatalf("setting state: %v", diags)
	}

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", resp.Diagnostics)
	}
	if len(*requests) != 1 || (*requests)[0].method != http.MethodGet || (*requests)[0].path != oauthApplicationSettingsPath {
		t.Fatalf("expected exactly one GET %s, got %v", oauthApplicationSettingsPath, *requests)
	}

	var got OAuthApplicationSettingsResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	// Drift made outside Terraform shows up in state.
	if !got.PKCERequired.ValueBool() {
		t.Errorf("pkce_required drift not detected")
	}
	if !got.DynamicClientAllowedScopes.IsNull() {
		t.Errorf("allowed scopes cleared outside Terraform should read as null, got %v", got.DynamicClientAllowedScopes)
	}
}

// Delete leaves the instance alone.
func TestOAuthApplicationSettingsDeleteMakesNoRequest(t *testing.T) {
	server, requests := newOAuthSettingsTestServer(t)
	r := newOAuthSettingsTestResource(server.URL)
	r.Delete(context.Background(), resource.DeleteRequest{}, &resource.DeleteResponse{})
	if len(*requests) != 0 {
		t.Fatalf("Delete sent requests: %v", *requests)
	}
}

func TestOAuthApplicationSettingsRejectsEmptyScopeSets(t *testing.T) {
	r := &OAuthApplicationSettingsResource{}
	s := oauthSettingsSchema(t, r)
	ctx := context.Background()

	for _, tc := range []struct {
		name  string
		model func() OAuthApplicationSettingsResourceModel
		fails bool
	}{
		{"empty default_scopes", func() OAuthApplicationSettingsResourceModel {
			m := nullOAuthSettingsModel()
			m.DefaultScopes = types.SetValueMust(types.StringType, []attr.Value{})
			return m
		}, true},
		{"empty dynamic_client_allowed_scopes", func() OAuthApplicationSettingsResourceModel {
			m := nullOAuthSettingsModel()
			m.DynamicClientAllowedScopes = types.SetValueMust(types.StringType, []attr.Value{})
			return m
		}, true},
		{"unset scopes", nullOAuthSettingsModel, false},
		{"non-empty scopes", func() OAuthApplicationSettingsResourceModel {
			m := nullOAuthSettingsModel()
			m.DefaultScopes = stringSet(t, "profile")
			m.DynamicClientAllowedScopes = stringSet(t, "profile", "email")
			return m
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: oauthSettingsConfig(t, s, tc.model())}, resp)
			if resp.Diagnostics.HasError() != tc.fails {
				t.Fatalf("HasError = %v, want %v: %v", resp.Diagnostics.HasError(), tc.fails, resp.Diagnostics)
			}
		})
	}
}

func TestOAuthApplicationSettingsImportSetsFixedID(t *testing.T) {
	r := &OAuthApplicationSettingsResource{}
	s := oauthSettingsSchema(t, r)
	ctx := context.Background()

	state := tfsdk.State{Schema: s.Schema}
	if diags := state.Set(ctx, nullOAuthSettingsModel()); diags.HasError() {
		t.Fatalf("setting state: %v", diags)
	}
	resp := &resource.ImportStateResponse{State: state}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "anything"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("ImportState failed: %v", resp.Diagnostics)
	}
	var got OAuthApplicationSettingsResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	if got.ID.ValueString() != oauthApplicationSettingsID {
		t.Fatalf("id = %q", got.ID.ValueString())
	}
}
