package app

import (
	"context"
	"database/sql"

	"github.com/yagnikpt/flashback/internal/config"
	"google.golang.org/genai"
	turso "turso.tech/database/tursogo"
)

type App struct {
	DB      *sql.DB
	SyncDB  *turso.TursoSyncDb
	DataDir string
	DBPath  string
	Gemini  *genai.Client
	Config  config.Config
}

func NewApp(db *sql.DB, config config.Config) *App {
	return NewAppWithSync(db, nil, config)
}

func NewAppWithSync(db *sql.DB, syncDB *turso.TursoSyncDb, config config.Config) *App {
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: config.APIKey,
		HTTPOptions: genai.HTTPOptions{
			APIVersion: "v1",
		},
	})
	if err != nil {
		panic(err)
	}

	return &App{
		DB:     db,
		SyncDB: syncDB,
		Gemini: client,
		Config: config,
	}
}
