package provider

import (
	"encoding/json"
	"reflect"
	"testing"
)

func mustJSON(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	return m
}

func TestWithoutSecretKeys(t *testing.T) {
	live := mustJSON(t, `{
		"auth_password": {"min_length": 8},
		"connection_oauth_google": {"client_id": "id", "client_secret": "secret"},
		"connections_oauth_custom": {"acme": {"client_secret": "secret"}},
		"session": {"lifetime": 604800}
	}`)
	got := withoutSecretKeys(live)
	want := mustJSON(t, `{"auth_password": {"min_length": 8}, "session": {"lifetime": 604800}}`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("withoutSecretKeys() = %v, want %v", got, want)
	}
	if _, ok := live["connection_oauth_google"]; !ok {
		t.Fatal("withoutSecretKeys() changed its input")
	}
}

func TestConfigMatchesLive(t *testing.T) {
	live := mustJSON(t, `{
		"auth_password": {"min_length": 8, "max_length": 72},
		"organization_settings": {"domains_enrollment_modes": ["automatic_invitation", "manual_invitation"]},
		"session": {"lifetime": 604800}
	}`)
	tests := []struct {
		name    string
		planned string
		want    bool
	}{
		{"subset matches", `{"auth_password": {"min_length": 8}}`, true},
		{"nested and list match", `{"organization_settings": {"domains_enrollment_modes": ["automatic_invitation", "manual_invitation"]}, "session": {"lifetime": 604800}}`, true},
		{"value differs", `{"auth_password": {"min_length": 10}}`, false},
		{"list order differs", `{"organization_settings": {"domains_enrollment_modes": ["manual_invitation", "automatic_invitation"]}}`, false},
		{"key missing in live", `{"auth_passkey": {"enabled": true}}`, false},
		{"null in plan, key missing in live", `{"auth_password": {"min_zxcvbn_strength": null}}`, false},
		{"map in plan, scalar in live", `{"session": {"lifetime": {"seconds": 1}}}`, false},
		{"empty plan", `{}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := configMatchesLive(mustJSON(t, tt.planned), live); got != tt.want {
				t.Fatalf("configMatchesLive() = %v, want %v", got, tt.want)
			}
		})
	}
}
