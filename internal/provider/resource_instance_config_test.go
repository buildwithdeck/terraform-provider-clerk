package provider

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccInstanceConfigResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckPlatform(t)
			if testAccEphemeralAppID == "" {
				t.Fatal("testAccEphemeralAppID must be set for instance config tests")
			}
			if testAccEphemeralInstanceID == "" {
				t.Fatal("testAccEphemeralInstanceID must be set for instance config tests")
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with a simple config
			{
				Config: testAccInstanceConfigConfig(`{"auth_password":{"min_length":10}}`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("config"),
						knownvalue.NotNull(),
					),
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("config_version"),
						knownvalue.NotNull(),
					),
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("id"),
						knownvalue.NotNull(),
					),
				},
			},
			// Update with modified config
			{
				Config: testAccInstanceConfigConfig(`{"auth_password":{"min_length":12}}`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("config"),
						knownvalue.NotNull(),
					),
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("config_version"),
						knownvalue.NotNull(),
					),
				},
			},
			// Import: state gets the live config without secret keys
			{
				ResourceName:  "clerk_instance_config.test",
				ImportState:   true,
				ImportStateId: testAccEphemeralAppID + "/" + testAccEphemeralInstanceID,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 imported state, got %d", len(states))
					}
					var cfg map[string]interface{}
					if err := json.Unmarshal([]byte(states[0].Attributes["config"]), &cfg); err != nil {
						return fmt.Errorf("imported config is not valid JSON: %w", err)
					}
					if _, ok := cfg["auth_password"]; !ok {
						return fmt.Errorf("imported config has no auth_password key")
					}
					for key := range cfg {
						if isSecretConfigKey(key) {
							return fmt.Errorf("imported config has secret key %q", key)
						}
					}
					return nil
				},
			},
		},
	})
}

// TestAccInstanceConfigResource_importBlock imports the config with an
// import block, then checks that a second plan is empty.
func TestAccInstanceConfigResource_importBlock(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckPlatform(t)
			if testAccEphemeralAppID == "" || testAccEphemeralInstanceID == "" {
				t.Fatal("testAccEphemeralAppID and testAccEphemeralInstanceID must be set for instance config tests")
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Set a known value first
			{
				Config: testAccInstanceConfigConfig(`{"auth_password":{"min_length":11}}`),
			},
			// Remove it from state without changing Clerk
			{
				Config: `removed {
  from = clerk_instance_config.test
  lifecycle {
    destroy = false
  }
}`,
			},
			// Import it again with the same value: no change in Clerk, and
			// the narrowed state gives an empty plan afterwards
			{
				Config: fmt.Sprintf(`import {
  to = clerk_instance_config.test
  id = "%[1]s/%[2]s"
}
`, testAccEphemeralAppID, testAccEphemeralInstanceID) + testAccInstanceConfigConfig(`{"auth_password":{"min_length":11}}`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"clerk_instance_config.test",
						tfjsonpath.New("config"),
						knownvalue.StringExact(`{"auth_password":{"min_length":11}}`),
					),
				},
			},
		},
	})
}

func testAccInstanceConfigConfig(configJSON string) string {
	return fmt.Sprintf(`
resource "clerk_instance_config" "test" {
  application_id = %[1]q
  instance_id    = %[2]q
  config         = %[3]q
}
`, testAccEphemeralAppID, testAccEphemeralInstanceID, configJSON)
}
