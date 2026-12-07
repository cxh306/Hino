package cli

import "testing"

func TestParseArtifactConfig(t *testing.T) {
	for _, tt := range []struct {
		name    string
		args    []string
		wantErr bool
	}{{"disabled", nil, false}, {"enabled", []string{"--artifact-root", "/tmp/hino-artifacts", "--max-tool-result-runes", "512"}, false}, {"no limit", []string{"--artifact-root", "/tmp/hino-artifacts"}, true}, {"small limit", []string{"--artifact-root", "/tmp/hino-artifacts", "--max-tool-result-runes", "511"}, true}, {"blank root", []string{"--artifact-root", " ", "--max-tool-result-runes", "512"}, true}} {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"--model", "test-model"}, tt.args...)
			args = append(args, "diagnose")
			cfg, err := ParseConfig(args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("config=%+v err=%v", cfg, err)
			}
			if tt.name == "enabled" && (cfg.ArtifactRoot != "/tmp/hino-artifacts" || cfg.MaxToolResultRunes != 512) {
				t.Fatal("incorrect flags")
			}
		})
	}
}
