package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Uses built-in scope keys only, so the test does not depend on custom scopes
// in the instance's scope catalog. The refresh between steps exercises the
// live GET. Destroying the resource does not change the instance, so the
// test restores the settings it found, which matters when it runs against a
// static CLERK_API_KEY instead of the ephemeral app.
func TestAccOAuthApplicationSettingsResource(t *testing.T) {
	const name = "clerk_oauth_application_settings.test"
	if os.Getenv("TF_ACC") != "" {
		restoreOAuthApplicationSettingsAfterTest(t)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOAuthApplicationSettingsConfig(true, `"profile", "email"`, `"profile"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("dynamic_oauth_client_registration"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("pkce_required"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("default_scopes"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("profile")})),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("oauth_jwt_access_tokens"), knownvalue.NotNull()),
				},
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateId:     "oauth_application_settings",
				ImportStateVerify: true,
			},
			{
				Config: testAccOAuthApplicationSettingsConfig(false, `"profile", "email"`, `"profile", "email"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("pkce_required"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("default_scopes"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("profile"), knownvalue.StringExact("email")})),
				},
			},
			// Empty sets reset both lists (Clerk defaults, no ceiling) and stay empty in state.
			{
				Config: testAccOAuthApplicationSettingsConfig(false, "", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("default_scopes"), knownvalue.SetExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("dynamic_client_allowed_scopes"), knownvalue.SetExact([]knownvalue.Check{})),
				},
			},
		},
	})
}

func testAccOAuthApplicationSettingsConfig(pkceRequired bool, allowedScopes, defaultScopes string) string {
	return fmt.Sprintf(`
resource "clerk_oauth_application_settings" "test" {
  dynamic_oauth_client_registration = true
  dynamic_client_allowed_scopes     = [%s]
  default_scopes                    = [%s]
  pkce_required                     = %t
}
`, allowedScopes, defaultScopes, pkceRequired)
}

func restoreOAuthApplicationSettingsAfterTest(t *testing.T) {
	t.Helper()
	backend := clerk.NewBackend(&clerk.BackendConfig{Key: clerk.String(os.Getenv("CLERK_API_KEY"))})
	original := &oauthApplicationSettings{}
	if err := backend.Call(context.Background(), clerk.NewAPIRequest(http.MethodGet, oauthApplicationSettingsPath), original); err != nil {
		t.Fatalf("reading OAuth application settings before the test: %v", err)
	}
	t.Cleanup(func() {
		scopes := func(values []string) json.RawMessage {
			raw, _ := json.Marshal(values) // nil marshals to null, which resets the list
			return raw
		}
		params := &updateOAuthApplicationSettingsParams{
			DynamicOAuthClientRegistration:      clerk.Bool(original.DynamicOAuthClientRegistration),
			DynamicClientAllowedScopes:          scopes(original.DynamicClientAllowedScopes),
			DefaultScopes:                       scopes(original.DefaultScopes),
			OAuthJWTAccessTokens:                clerk.Bool(original.OAuthJWTAccessTokens),
			AudClaimEnabled:                     clerk.Bool(original.AudClaimEnabled),
			AudClaimRefreshBackfillEnabled:      clerk.Bool(original.AudClaimRefreshBackfillEnabled),
			PKCERequired:                        clerk.Bool(original.PKCERequired),
			ClientIDMetadataDocumentsAdvertised: clerk.Bool(original.ClientIDMetadataDocumentsAdvertised),
			ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients: clerk.Bool(original.ClientIDMetadataDocumentsOnlyAllowPreRegisteredClients),
			ClientIDMetadataDocumentsBlockImplicitlyAllowedClients: clerk.Bool(original.ClientIDMetadataDocumentsBlockImplicitlyAllowedClients),
		}
		req := clerk.NewAPIRequest(http.MethodPatch, oauthApplicationSettingsPath)
		req.SetParams(params)
		if err := backend.Call(context.Background(), req, &oauthApplicationSettings{}); err != nil {
			t.Errorf("restoring OAuth application settings after the test: %v", err)
		}
	})
}
