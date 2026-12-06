package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/yagnikpt/flashback/cmd"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/components/apikeyinput"
	"github.com/yagnikpt/flashback/internal/config"
	"github.com/yagnikpt/flashback/internal/migration"
	"github.com/yagnikpt/flashback/internal/utils"
	turso "turso.tech/database/tursogo"
)

func main() {
	dataDir, err := utils.GetLocalDataDir()
	if err != nil {
		fmt.Println("Error getting local data directory:", err)
		os.Exit(1)
	}

	configDir, err := utils.GetConfigDir()
	if err != nil {
		fmt.Println("Error getting local data directory:", err)
		os.Exit(1)
	}
	configFile := filepath.Join(configDir, "config.toml")
	cfg, err := config.LoadConfig(configFile)
	if err != nil {
		fmt.Println("Error loading config:", err)
		os.Exit(1)
	}

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	logFile := filepath.Join(dataDir, "debug.log")
	fLog, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	log.SetOutput(fLog)
	if err != nil {
		fmt.Println("fatal:", err)
		os.Exit(1)
	}
	defer fLog.Close()

	var (
		db     *sql.DB
		syncDB *turso.TursoSyncDb
		dbPath string
	)
	if cfg.SyncEnabled() {
		dbPath = filepath.Join(dataDir, app.SyncDBFileName)
		remoteURL, authToken := cfg.EffectiveTursoConfig()
		syncCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		syncDB, db, err = app.OpenSyncDB(syncCtx, turso.TursoSyncDbConfig{
			Path:       dbPath,
			RemoteUrl:  remoteURL,
			AuthToken:  authToken,
			ClientName: "flashback",
		})
		cancel()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening synced database: %v\n", err)
			log.Fatal(err)
		}
	} else {
		dbPath = filepath.Join(dataDir, app.LocalDBFileName)
		db, err = app.OpenDB(dbPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening database: %v\n", err)
			log.Fatal(err)
		}
	}
	defer db.Close()

	err = migration.Migrate(db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running migrations: %v\n", err)
		log.Fatal(err)
	}

	if syncDB != nil && cfg.AutoSync {
		if stats, statsErr := syncDB.Stats(context.Background()); statsErr == nil && stats.CdcOperations > 0 {
			pushCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			if pushErr := syncDB.Push(pushCtx); pushErr != nil {
				log.Printf("turso initial migration push failed (continuing offline): %v", pushErr)
			}
			cancel()
		}
	}

	if cfg.APIKey == "" {
		apikeyinput.Run(configFile, cfg)
		cfg, err = config.LoadConfig(configFile)
		if err != nil {
			fmt.Println("Error loading config:", err)
			os.Exit(1)
		}
		if cfg.APIKey == "" {
			fmt.Println("No API key set.")
			os.Exit(0)
		}
	}

	appInstance := app.NewAppWithSync(db, syncDB, cfg)
	appInstance.DataDir = dataDir
	appInstance.DBPath = dbPath
	cmd.Execute(appInstance)
}
