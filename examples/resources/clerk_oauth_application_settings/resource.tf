# Let MCP clients register themselves, and give a client that requests no
# scope read access only. Custom scope keys such as "notes:read" must already
# exist in the instance's scope catalog (OAuth applications > Scopes in the
# Clerk dashboard); Clerk rejects unknown keys.
resource "clerk_oauth_application_settings" "this" {
  dynamic_oauth_client_registration = true
  dynamic_client_allowed_scopes     = ["profile", "email", "notes:read", "notes:write"]
  default_scopes                    = ["notes:read"]
  pkce_required                     = true
}
