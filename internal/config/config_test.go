package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigCreatesDefaults(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if !cfg.ShowHelp {
		t.Errorf("expected ShowHelp true, got false")
	}
	if cfg.Model != DefaultModel {
		t.Errorf("expected Model %q, got %q", DefaultModel, cfg.Model)
	}
	if cfg.EmbeddingModel != DefaultEmbeddingModel {
		t.Errorf("expected EmbeddingModel %q, got %q", DefaultEmbeddingModel, cfg.EmbeddingModel)
	}
	if cfg.SimilarityThreshold != DefaultSimilarityThreshold {
		t.Errorf("expected SimilarityThreshold %v, got %v", DefaultSimilarityThreshold, cfg.SimilarityThreshold)
	}
	if cfg.SearchLimit != DefaultSearchLimit {
		t.Errorf("expected SearchLimit %d, got %d", DefaultSearchLimit, cfg.SearchLimit)
	}
}

func TestLoadConfigBackfillsMissingModels(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	legacyTOML := "show_help = false\napi_key = \"test-key\"\n"
	if err := os.WriteFile(cfgPath, []byte(legacyTOML), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.ShowHelp {
		t.Errorf("expected ShowHelp false, got true")
	}
	if cfg.APIKey != "test-key" {
		t.Errorf("expected APIKey %q, got %q", "test-key", cfg.APIKey)
	}
	if cfg.Model != DefaultModel {
		t.Errorf("expected Model %q, got %q", DefaultModel, cfg.Model)
	}
	if cfg.EmbeddingModel != DefaultEmbeddingModel {
		t.Errorf("expected EmbeddingModel %q, got %q", DefaultEmbeddingModel, cfg.EmbeddingModel)
	}
	if cfg.SimilarityThreshold != DefaultSimilarityThreshold {
		t.Errorf("expected SimilarityThreshold %v, got %v", DefaultSimilarityThreshold, cfg.SimilarityThreshold)
	}
	if cfg.SearchLimit != DefaultSearchLimit {
		t.Errorf("expected SearchLimit %d, got %d", DefaultSearchLimit, cfg.SearchLimit)
	}
}

func TestLoadConfigPreservesCustomModels(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	customTOML := "show_help = true\napi_key = \"k\"\nmodel = \"custom-gen\"\nembedding_model = \"custom-embed\"\nsimilarity_threshold = 0.28\nsearch_limit = 10\n"
	if err := os.WriteFile(cfgPath, []byte(customTOML), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Model != "custom-gen" {
		t.Errorf("expected Model %q, got %q", "custom-gen", cfg.Model)
	}
	if cfg.EmbeddingModel != "custom-embed" {
		t.Errorf("expected EmbeddingModel %q, got %q", "custom-embed", cfg.EmbeddingModel)
	}
	if cfg.SimilarityThreshold != 0.28 {
		t.Errorf("expected SimilarityThreshold 0.28, got %v", cfg.SimilarityThreshold)
	}
	if cfg.SearchLimit != 10 {
		t.Errorf("expected SearchLimit 10, got %d", cfg.SearchLimit)
	}
}

func TestConfigTursoEnvOverridesAndAutoSyncDefault(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	tomlContent := "show_help = false\napi_key = \"k\"\nturso_url = \"turso://from-config.turso.io\"\nturso_auth_token = \"tok-config\"\n"
	if err := os.WriteFile(cfgPath, []byte(tomlContent), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if !cfg.AutoSync {
		t.Errorf("expected AutoSync true by default when omitted")
	}

	url, tok := cfg.EffectiveTursoConfig()
	if url != "turso://from-config.turso.io" || tok != "tok-config" {
		t.Fatalf("unexpected config turso settings: url=%q tok=%q", url, tok)
	}
	if !cfg.SyncEnabled() {
		t.Errorf("expected SyncEnabled true")
	}

	t.Setenv("TURSO_DATABASE_URL", "libsql://from-env.turso.io")
	t.Setenv("TURSO_AUTH_TOKEN", "tok-env")

	url, tok = cfg.EffectiveTursoConfig()
	if url != "libsql://from-env.turso.io" || tok != "tok-env" {
		t.Fatalf("expected env vars to override config, got url=%q tok=%q", url, tok)
	}
}

func TestConfigAutoSyncDisabledPersisted(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	tomlContent := "api_key = \"k\"\nauto_sync = false\n"
	if err := os.WriteFile(cfgPath, []byte(tomlContent), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.AutoSync {
		t.Errorf("expected AutoSync false when explicitly disabled")
	}
}
