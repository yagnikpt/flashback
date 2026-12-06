package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"
	apppkg "github.com/yagnikpt/flashback/internal/app"
)

const syncCommandTimeout = 30 * time.Second

func NewSyncCmd(app *apppkg.App) *cobra.Command {
	syncCmd := &cobra.Command{
		Use:   "sync",
		Short: "Synchronize notes with Turso Cloud",
		Long: `Pull remote changes and push local changes to your configured Turso database.

Configure Turso sync via config.toml (turso_url, turso_auth_token) or environment
variables (TURSO_DATABASE_URL, TURSO_AUTH_TOKEN).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			res, err := app.Sync(ctx)
			if err != nil {
				return err
			}

			switch {
			case res.PulledChanges && res.PushedOps > 0:
				fmt.Printf("Synced: pulled remote changes and pushed %d local operation(s).\n", res.PushedOps)
			case res.PulledChanges:
				fmt.Println("Synced: pulled remote changes.")
			case res.PushedOps > 0:
				fmt.Printf("Synced: pushed %d local operation(s).\n", res.PushedOps)
			default:
				fmt.Println("Already up to date.")
			}
			return nil
		},
	}

	syncCmd.AddCommand(newSyncPullCmd(app))
	syncCmd.AddCommand(newSyncPushCmd(app))
	syncCmd.AddCommand(newSyncStatusCmd(app))
	syncCmd.AddCommand(newSyncCheckpointCmd(app))
	syncCmd.AddCommand(newSyncImportCmd(app))

	return syncCmd
}

func newSyncPullCmd(app *apppkg.App) *cobra.Command {
	return &cobra.Command{
		Use:   "pull",
		Short: "Pull remote changes from Turso",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			pulled, err := app.Pull(ctx)
			if err != nil {
				return err
			}
			if pulled {
				fmt.Println("Pulled remote changes.")
			} else {
				fmt.Println("No remote changes.")
			}
			return nil
		},
	}
}

func newSyncPushCmd(app *apppkg.App) *cobra.Command {
	return &cobra.Command{
		Use:   "push",
		Short: "Push local changes to Turso",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			var pending int64
			if stats, err := app.SyncStats(ctx); err == nil {
				pending = stats.CdcOperations
			}

			if err := app.Push(ctx); err != nil {
				return err
			}
			if pending > 0 {
				fmt.Printf("Pushed %d local operation(s).\n", pending)
			} else {
				fmt.Println("No local changes to push.")
			}
			return nil
		},
	}
}

func newSyncStatusCmd(app *apppkg.App) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show Turso sync configuration and state",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			if !app.SyncEnabled() {
				fmt.Println("Sync: disabled")
				fmt.Println("Set turso_url in config.toml or TURSO_DATABASE_URL to enable Turso sync.")
				return nil
			}

			remoteURL, _ := app.Config.EffectiveTursoConfig()
			stats, err := app.SyncStats(ctx)
			if err != nil {
				return err
			}

			fmt.Println("Sync: enabled")
			fmt.Printf("Auto-sync: %v\n", app.Config.AutoSync)
			fmt.Printf("Remote URL: %s\n", remoteURL)
			if app.DBPath != "" {
				fmt.Printf("Local DB: %s\n", app.DBPath)
			}
			fmt.Printf("Pending local ops: %d\n", stats.CdcOperations)
			fmt.Printf("Main WAL size: %s\n", humanize.Bytes(uint64(max(stats.MainWalSize, 0))))
			fmt.Printf("Revert WAL size: %s\n", humanize.Bytes(uint64(max(stats.RevertWalSize, 0))))
			fmt.Printf("Last pull: %s\n", formatUnixTimestamp(stats.LastPullUnixTime))
			fmt.Printf("Last push: %s\n", formatUnixTimestamp(stats.LastPushUnixTime))
			fmt.Printf("Network sent: %s\n", humanize.Bytes(uint64(max(stats.NetworkSentBytes, 0))))
			fmt.Printf("Network received: %s\n", humanize.Bytes(uint64(max(stats.NetworkReceivedBytes, 0))))
			if stats.Revision != "" {
				fmt.Printf("Revision: %s\n", stats.Revision)
			}
			return nil
		},
	}
}

func newSyncCheckpointCmd(app *apppkg.App) *cobra.Command {
	return &cobra.Command{
		Use:   "checkpoint",
		Short: "Compact the local sync WAL",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			before, err := app.SyncStats(ctx)
			if err != nil {
				return err
			}
			if err := app.Checkpoint(ctx); err != nil {
				return err
			}
			after, err := app.SyncStats(ctx)
			if err != nil {
				fmt.Println("Checkpoint completed.")
				return nil
			}
			fmt.Printf("Checkpoint completed (WAL: %s -> %s).\n",
				humanize.Bytes(uint64(max(before.MainWalSize, 0))),
				humanize.Bytes(uint64(max(after.MainWalSize, 0))),
			)
			return nil
		},
	}
}

func newSyncImportCmd(app *apppkg.App) *cobra.Command {
	var fromPath string
	var noPush bool

	importCmd := &cobra.Command{
		Use:   "import",
		Short: "Import notes from a local non-synced flashback.db into the synced database",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncCommandTimeout)
			defer cancel()

			if !app.SyncEnabled() {
				return apppkg.ErrSyncNotConfigured
			}

			source := fromPath
			if source == "" {
				if app.DataDir == "" {
					return fmt.Errorf("local data directory is unknown; pass --from <path>")
				}
				source = filepath.Join(app.DataDir, apppkg.LocalDBFileName)
			}

			if _, err := os.Stat(source); err != nil {
				return fmt.Errorf("local database not found at %s: %w", source, err)
			}

			res, err := app.ImportFromLocalDB(ctx, source)
			if err != nil {
				return err
			}
			fmt.Printf("Imported %d note(s), skipped %d existing note(s).\n", res.Imported, res.Skipped)

			if res.Imported > 0 && !noPush {
				if err := app.Push(ctx); err != nil {
					return fmt.Errorf("notes imported locally, but push failed: %w", err)
				}
				fmt.Println("Pushed imported notes to Turso.")
			}
			return nil
		},
	}

	importCmd.Flags().StringVar(&fromPath, "from", "", "Path to local flashback.db file")
	importCmd.Flags().BoolVar(&noPush, "no-push", false, "Import locally without pushing to Turso")
	return importCmd
}

func formatUnixTimestamp(ts int64) string {
	if ts <= 0 {
		return "never"
	}
	return time.Unix(ts, 0).Local().Format(time.RFC3339)
}
