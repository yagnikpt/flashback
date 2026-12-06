package config

import (
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	DefaultModel               = "gemini-3.8-flash"
	DefaultEmbeddingModel      = "gemini-embedding-2"
	DefaultSimilarityThreshold = 0.35
	DefaultSearchLimit         = 20
	DefaultAutoSync            = true
)

type Config struct {
	ShowHelp            bool    `toml:"show_help"`
	APIKey              string  `toml:"api_key"`
	Model               string  `toml:"model"`
	EmbeddingModel      string  `toml:"embedding_model"`
	SimilarityThreshold float64 `toml:"similarity_threshold"`
	SearchLimit         int     `toml:"search_limit"`
	TursoURL            string  `toml:"turso_url"`
	TursoAuthToken      string  `toml:"turso_auth_token"`
	AutoSync            bool    `toml:"auto_sync"`
}

func DefaultConfig() Config {
	return Config{
		ShowHelp:            true,
		APIKey:              "",
		Model:               DefaultModel,
		EmbeddingModel:      DefaultEmbeddingModel,
		SimilarityThreshold: DefaultSimilarityThreshold,
		SearchLimit:         DefaultSearchLimit,
		AutoSync:            DefaultAutoSync,
	}
}

// EffectiveTursoConfig returns the Turso database URL and auth token, giving
// precedence to TURSO_DATABASE_URL and TURSO_AUTH_TOKEN environment variables.
func (c Config) EffectiveTursoConfig() (url string, authToken string) {
	url = strings.TrimSpace(c.TursoURL)
	if envURL := strings.TrimSpace(os.Getenv("TURSO_DATABASE_URL")); envURL != "" {
		url = envURL
	}
	authToken = strings.TrimSpace(c.TursoAuthToken)
	if envToken := strings.TrimSpace(os.Getenv("TURSO_AUTH_TOKEN")); envToken != "" {
		authToken = envToken
	}
	return url, authToken
}

// SyncEnabled reports whether a Turso remote URL is configured.
func (c Config) SyncEnabled() bool {
	url, _ := c.EffectiveTursoConfig()
	return url != ""
}

func LoadConfig(filePath string) (Config, error) {
	cfg := DefaultConfig()

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		if err := SaveConfig(filePath, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}

	_, err := toml.DecodeFile(filePath, &cfg)
	if err != nil {
		return Config{}, err
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.EmbeddingModel == "" {
		cfg.EmbeddingModel = DefaultEmbeddingModel
	}
	if cfg.SimilarityThreshold <= 0 {
		cfg.SimilarityThreshold = DefaultSimilarityThreshold
	}
	if cfg.SearchLimit <= 0 {
		cfg.SearchLimit = DefaultSearchLimit
	}
	return cfg, nil
}

func SaveConfig(filePath string, cfg Config) error {
	f, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	encoder := toml.NewEncoder(f)
	return encoder.Encode(cfg)
}
