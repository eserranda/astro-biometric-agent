package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig_Defaults(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	rawJSON := `{
		"astro_api_url": "https://api.example.com/",
		"internal_api_key": "test-key",
		"company_uuid": "comp-1",
		"branch_uuid": "branch-1",
		"devices": [
			{
				"uuid": "dev-default-active",
				"name": "Lobby",
				"ip_address": "192.168.1.201"
			},
			{
				"uuid": "dev-explicit-inactive",
				"name": "Gudang",
				"ip_address": "192.168.1.202",
				"active": false
			}
		]
	}`

	if err := os.WriteFile(cfgPath, []byte(rawJSON), 0600); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("expected Load to succeed, got: %v", err)
	}

	if cfg.AstroAPIURL != "https://api.example.com" {
		t.Errorf("expected trailing slash trimmed, got %q", cfg.AstroAPIURL)
	}
	if cfg.LookbackDays != 1 {
		t.Errorf("expected default LookbackDays=1, got %d", cfg.LookbackDays)
	}
	if !cfg.Devices[0].Active {
		t.Errorf("expected device[0].Active to default to true when omitted in JSON")
	}
	if cfg.Devices[1].Active {
		t.Errorf("expected device[1].Active to remain false when explicitly set")
	}
	if cfg.Devices[0].Port != 4370 {
		t.Errorf("expected default Port=4370, got %d", cfg.Devices[0].Port)
	}
}

