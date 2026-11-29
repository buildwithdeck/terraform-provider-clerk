package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Uses built-in scope keys only, so the test does not depend on custom scopes
// in the instance's scope catalog. The refresh between steps exercises the
// live GET. The settings are left as the last step set them: destroying the
// resource does not change the instance.
func TestAccOAuthApplicationSettingsResource(t *testing.T) {
	const name = "clerk_oauth_application_settings.test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOAuthApplicationSettingsConfig(true, `"profile"`),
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
				Config: testAccOAuthApplicationSettingsConfig(false, `"profile", "email"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("pkce_required"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("default_scopes"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("profile"), knownvalue.StringExact("email")})),
				},
			},
		},
	})
}

func testAccOAuthApplicationSettingsConfig(pkceRequired bool, defaultScopes string) string {
	return fmt.Sprintf(`
resource "clerk_oauth_application_settings" "test" {
  dynamic_oauth_client_registration = true
  dynamic_client_allowed_scopes     = ["profile", "email"]
  default_scopes                    = [%s]
  pkce_required                     = %t
}
`, defaultScopes, pkceRequired)
}
