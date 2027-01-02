package config

import (
	"slices"
	"strings"
	"testing"
)

// TestLoadOAuthCIMD pins the CIMD switch: off by default, and an accepting
// configuration without a usable host allowlist refuses to start.
func TestLoadOAuthCIMD(t *testing.T) {
	t.Run("off by default", func(t *testing.T) {
		t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", "platform.example.test")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if cfg.OAUTHCIMDAccept || cfg.OAUTHCIMDAllowedHosts != nil {
			t.Fatalf("CIMD on without OAUTH_CIMD_ACCEPT: accept=%v hosts=%v", cfg.OAUTHCIMDAccept, cfg.OAUTHCIMDAllowedHosts)
		}
	})
	t.Run("accept with hosts", func(t *testing.T) {
		t.Setenv("OAUTH_CIMD_ACCEPT", "true")
		t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", " Platform.Example.Test , .agents.example.test")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		want := []string{"platform.example.test", ".agents.example.test"}
		if !cfg.OAUTHCIMDAccept || !slices.Equal(cfg.OAUTHCIMDAllowedHosts, want) {
			t.Fatalf("accept=%v hosts=%v, want true %v", cfg.OAUTHCIMDAccept, cfg.OAUTHCIMDAllowedHosts, want)
		}
	})
	t.Run("advertise requires accept", func(t *testing.T) {
		t.Setenv("OAUTH_CIMD_ADVERTISE", "true")
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "OAUTH_CIMD_ADVERTISE=true requires OAUTH_CIMD_ACCEPT=true") {
			t.Fatalf("Load() = %v, want the advertise-without-accept refusal", err)
		}
	})
	t.Run("advertise with accept", func(t *testing.T) {
		t.Setenv("OAUTH_CIMD_ACCEPT", "true")
		t.Setenv("OAUTH_CIMD_ADVERTISE", "true")
		t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", "platform.example.test")
		cfg, err := Load()
		if err != nil || !cfg.OAUTHCIMDAdvertise {
			t.Fatalf("Load() = advertise %v, err %v; want true, nil", cfg != nil && cfg.OAUTHCIMDAdvertise, err)
		}
	})
	for name, hosts := range map[string]string{
		"accept without hosts": "",
		"empty entry":          "platform.example.test,,other.example.test",
		"IP literal":           "203.0.113.7",
		"URL instead of host":  "https://platform.example.test",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OAUTH_CIMD_ACCEPT", "true")
			t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", hosts)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "OAUTH_CIMD_ALLOWED_HOSTS") {
				t.Fatalf("Load() = %v, want an OAUTH_CIMD_ALLOWED_HOSTS refusal", err)
			}
		})
	}
}

// TestLoadOAuthCIMDRefusesURLShapedPreregisteredClient pins the startup guard:
// with CIMD on, a URL-shaped pre-registered client_id would be resolved as a
// metadata document and silently stop working, so Load refuses it.
func TestLoadOAuthCIMDRefusesURLShapedPreregisteredClient(t *testing.T) {
	const prereg = `[{"client_id":"https://platform.example.test/oauth-client","redirect_uris":["https://platform.example.test/cb"]}]`
	t.Setenv("OAUTH_PREREGISTERED_CLIENTS", prereg)
	t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", "platform.example.test")
	if _, err := Load(); err != nil {
		t.Fatalf("CIMD off: Load() = %v, want the URL-shaped client accepted", err)
	}
	t.Setenv("OAUTH_CIMD_ACCEPT", "true")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "OAUTH_PREREGISTERED_CLIENTS") {
		t.Fatalf("CIMD on: Load() = %v, want an OAUTH_PREREGISTERED_CLIENTS refusal", err)
	}
}

// TestLoadOAuthCIMDUnmappedPolicy pins OAUTH_CIMD_UNMAPPED_POLICY (#1414):
// default-scope by default, refuse on request, anything else refuses to start.
func TestLoadOAuthCIMDUnmappedPolicy(t *testing.T) {
	for _, tc := range []struct{ env, want string }{{"", "default-scope"}, {"default-scope", "default-scope"}, {"refuse", "refuse"}} {
		t.Run("value "+tc.env, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("OAUTH_CIMD_UNMAPPED_POLICY", tc.env)
			}
			cfg, err := Load()
			if err != nil || cfg.OAUTHCIMDUnmappedPolicy != tc.want {
				t.Fatalf("policy = %q, err %v; want %q", cfg.OAUTHCIMDUnmappedPolicy, err, tc.want)
			}
		})
	}
	t.Run("unknown value", func(t *testing.T) {
		t.Setenv("OAUTH_CIMD_UNMAPPED_POLICY", "allow")
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "OAUTH_CIMD_UNMAPPED_POLICY") {
			t.Fatalf("Load() = %v, want a refusal naming OAUTH_CIMD_UNMAPPED_POLICY", err)
		}
	})
}

// TestLoadAgentsPodiumPartnerURL: empty by default, accepts https on an
// AgentsPodium host, refuses to start on anything else.
func TestLoadAgentsPodiumPartnerURL(t *testing.T) {
	t.Run("default empty", func(t *testing.T) {
		cfg, err := Load()
		if err != nil || cfg.AgentsPodiumPartnerURL != "" {
			t.Fatalf("Load() = %q, %v; want empty, nil", cfg.AgentsPodiumPartnerURL, err)
		}
	})
	t.Run("valid", func(t *testing.T) {
		t.Setenv("AGENTSPODIUM_PARTNER_URL", "https://agentspodium.com/?ref=TESTREF")
		cfg, err := Load()
		if err != nil || cfg.AgentsPodiumPartnerURL != "https://agentspodium.com/?ref=TESTREF" {
			t.Fatalf("Load() = %q, %v", cfg.AgentsPodiumPartnerURL, err)
		}
	})
	for _, bad := range []string{"http://agentspodium.com/", "https://agentspodium.com.evil.example/", "https://evil.example/", "https://u:p@agentspodium.com/", "::"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			t.Setenv("AGENTSPODIUM_PARTNER_URL", bad)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AGENTSPODIUM_PARTNER_URL") {
				t.Fatalf("Load() = %v, want a refusal naming AGENTSPODIUM_PARTNER_URL", err)
			}
		})
	}
}

// OAUTH_CIMD_CATALOGUE_CLIENT_ID only has to be a CIMD URL: one the
// allowlist does not admit, or with CIMD off, warns and still starts.
func TestLoadOAuthCIMDCatalogueClientID(t *testing.T) {
	const id = "https://portal.example.test/oauth/client-metadata/00000000/1/tg/shared"
	for name, tc := range map[string]struct {
		accept, hosts, value string
		wantErr              bool
	}{
		"default empty":  {value: ""},
		"admitted":       {accept: "true", hosts: "portal.example.test", value: id},
		"not admitted":   {accept: "true", hosts: "platform.example.test", value: id},
		"cimd off":       {value: id},
		"not a CIMD URL": {value: "tgmcp_example", wantErr: true},
		"http":           {value: "http://portal.example.test/client.json", wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OAUTH_CIMD_ACCEPT", tc.accept)
			t.Setenv("OAUTH_CIMD_ALLOWED_HOSTS", tc.hosts)
			t.Setenv("OAUTH_CIMD_CATALOGUE_CLIENT_ID", tc.value)
			cfg, err := Load()
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "OAUTH_CIMD_CATALOGUE_CLIENT_ID") {
					t.Fatalf("Load() = %v, want a refusal naming the variable", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if cfg.OAUTHCIMDCatalogueClientID != tc.value {
				t.Fatalf("catalogue client = %q, want %q", cfg.OAUTHCIMDCatalogueClientID, tc.value)
			}
		})
	}
}
