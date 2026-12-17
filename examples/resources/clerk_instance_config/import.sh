# The import stores the live config without the connection_* and
# connections_* keys, which can hold OAuth client secrets. The first plan after
# the import shows an update that reduces the config in state to the keys in
# your configuration. If the live values already match, the apply sends no
# request to Clerk.
terraform import clerk_instance_config.example <application_id>/<instance_id>
