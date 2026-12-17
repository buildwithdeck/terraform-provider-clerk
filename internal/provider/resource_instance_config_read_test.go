package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func readInstanceConfig(t *testing.T, apiResponse string) InstanceConfigResourceModel {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(apiResponse))
	}))
	defer server.Close()

	r := &InstanceConfigResource{
		client: &PlatformClient{BaseURL: server.URL, APIKey: "ak_test_x", HTTPClient: server.Client()},
	}

	ctx := context.Background()
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)

	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(ctx, &InstanceConfigResourceModel{
		ID:            types.StringValue("app_x/ins_x"),
		ApplicationID: types.StringValue("app_x"),
		InstanceID:    types.StringValue("ins_x"),
		Config:        types.StringValue(`{"session_settings":{"multi_session_enabled":false}}`),
		ConfigVersion: types.StringValue("v1_old"),
	})
	if diags.HasError() {
		t.Fatalf("setting state: %v", diags)
	}

	readResp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Read(ctx, resource.ReadRequest{State: state}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", readResp.Diagnostics)
	}

	var got InstanceConfigResourceModel
	if diags := readResp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("reading result state: %v", diags)
	}
	return got
}

// A change to an unmanaged key must not show up as drift.
func TestInstanceConfigReadKeepsVersionWhenManagedKeysUnchanged(t *testing.T) {
	got := readInstanceConfig(t, `{
		"config_version": "v1_new",
		"session_settings": {"multi_session_enabled": false, "native_maximum_lifetime": null},
		"connection_oauth_new_provider": {"enabled": false}
	}`)

	if got.ConfigVersion.ValueString() != "v1_old" {
		t.Fatalf("config_version changed on Read: %s", got.ConfigVersion.ValueString())
	}
	if got.Config.ValueString() != `{"session_settings":{"multi_session_enabled":false}}` {
		t.Fatalf("config changed on Read: %s", got.Config.ValueString())
	}
}

func TestInstanceConfigReadUpdatesVersionWhenManagedKeyChanged(t *testing.T) {
	got := readInstanceConfig(t, `{
		"config_version": "v1_new",
		"session_settings": {"multi_session_enabled": true}
	}`)

	if got.ConfigVersion.ValueString() != "v1_new" {
		t.Fatalf("expected config_version v1_new, got %s", got.ConfigVersion.ValueString())
	}
	if got.Config.ValueString() != `{"session_settings":{"multi_session_enabled":true}}` {
		t.Fatalf("expected the managed change in config, got %s", got.Config.ValueString())
	}
}
