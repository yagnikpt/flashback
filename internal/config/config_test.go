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
}

func TestLoadConfigPreservesCustomModels(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	customTOML := "show_help = true\napi_key = \"k\"\nmodel = \"custom-gen\"\nembedding_model = \"custom-embed\"\n"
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
}
