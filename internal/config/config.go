package config

import (
	"os"

	"github.com/BurntSushi/toml"
)

const (
	DefaultModel               = "gemini-3.8-flash"
	DefaultEmbeddingModel      = "gemini-embedding-2"
	DefaultSimilarityThreshold = 0.35
	DefaultSearchLimit         = 20
)

type Config struct {
	ShowHelp            bool    `toml:"show_help"`
	APIKey              string  `toml:"api_key"`
	Model               string  `toml:"model"`
	EmbeddingModel      string  `toml:"embedding_model"`
	SimilarityThreshold float64 `toml:"similarity_threshold"`
	SearchLimit         int     `toml:"search_limit"`
}

func DefaultConfig() Config {
	return Config{
		ShowHelp:            true,
		APIKey:              "",
		Model:               DefaultModel,
		EmbeddingModel:      DefaultEmbeddingModel,
		SimilarityThreshold: DefaultSimilarityThreshold,
		SearchLimit:         DefaultSearchLimit,
	}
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
