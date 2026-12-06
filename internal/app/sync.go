package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	turso "turso.tech/database/tursogo"
)

const (
	LocalDBFileName        = "flashback.db"
	SyncDBFileName         = "flashback-sync.db"
	autoSyncTimeout        = 4 * time.Second
	autoCheckpointWalBytes = 4 * 1024 * 1024
)

var ErrSyncNotConfigured = errors.New("turso sync is not configured (set turso_url in config.toml or TURSO_DATABASE_URL)")

// SyncResult describes the outcome of a full sync cycle (pull followed by push).
type SyncResult struct {
	PulledChanges bool
	PushedOps     int64
}

// ImportResult summarizes notes copied from a local database into the synced database.
type ImportResult struct {
	Imported int
	Skipped  int
}

// SyncEnabled reports whether the application is backed by a Turso synced database.
func (app *App) SyncEnabled() bool {
	return app != nil && app.SyncDB != nil
}

// AutoSyncEnabled reports whether automatic sync is active.
func (app *App) AutoSyncEnabled() bool {
	return app.SyncEnabled() && app.Config.AutoSync
}

// Pull fetches and applies remote changes locally.
func (app *App) Pull(ctx context.Context) (bool, error) {
	if !app.SyncEnabled() {
		return false, ErrSyncNotConfigured
	}
	return app.SyncDB.Pull(ctx)
}

// Push uploads local changes to the remote Turso database and compacts the WAL if large.
func (app *App) Push(ctx context.Context) error {
	if !app.SyncEnabled() {
		return ErrSyncNotConfigured
	}
	if err := app.SyncDB.Push(ctx); err != nil {
		return err
	}
	app.maybeCheckpoint(ctx)
	return nil
}

// Sync pulls remote changes (rebasing local edits on top) and pushes local changes upstream.
func (app *App) Sync(ctx context.Context) (SyncResult, error) {
	if !app.SyncEnabled() {
		return SyncResult{}, ErrSyncNotConfigured
	}

	pulled, err := app.SyncDB.Pull(ctx)
	if err != nil {
		return SyncResult{}, fmt.Errorf("pull failed: %w", err)
	}

	var pendingOps int64
	if stats, err := app.SyncDB.Stats(ctx); err == nil {
		pendingOps = stats.CdcOperations
	}

	if err := app.SyncDB.Push(ctx); err != nil {
		return SyncResult{PulledChanges: pulled}, fmt.Errorf("push failed: %w", err)
	}

	app.maybeCheckpoint(ctx)
	return SyncResult{
		PulledChanges: pulled,
		PushedOps:     pendingOps,
	}, nil
}

// AutoPull performs a best-effort pull with a short timeout when auto_sync is enabled.
func (app *App) AutoPull(ctx context.Context) (bool, error) {
	if !app.AutoSyncEnabled() {
		return false, nil
	}
	syncCtx, cancel := withBoundedTimeout(ctx, autoSyncTimeout)
	defer cancel()

	pulled, err := app.SyncDB.Pull(syncCtx)
	if err != nil {
		log.Printf("turso auto-pull failed (continuing offline): %v", err)
		return false, err
	}
	return pulled, nil
}

// AutoPush performs a best-effort push with a short timeout when auto_sync is enabled.
func (app *App) AutoPush(ctx context.Context) error {
	if !app.AutoSyncEnabled() {
		return nil
	}
	syncCtx, cancel := withBoundedTimeout(ctx, autoSyncTimeout)
	defer cancel()

	if err := app.SyncDB.Push(syncCtx); err != nil {
		log.Printf("turso auto-push failed (will retry on next sync): %v", err)
		return err
	}
	app.maybeCheckpoint(syncCtx)
	return nil
}

// SyncStats returns current sync statistics from the Turso sync engine.
func (app *App) SyncStats(ctx context.Context) (turso.TursoSyncDbStats, error) {
	if !app.SyncEnabled() {
		return turso.TursoSyncDbStats{}, ErrSyncNotConfigured
	}
	return app.SyncDB.Stats(ctx)
}

// Checkpoint compacts the local sync WAL into the main database file.
func (app *App) Checkpoint(ctx context.Context) error {
	if !app.SyncEnabled() {
		return ErrSyncNotConfigured
	}
	return app.SyncDB.Checkpoint(ctx)
}

// ImportFromLocalDB copies notes, metadata, and embeddings from a non-synced local
// database file into the synced database, skipping notes whose ID already exists.
func (app *App) ImportFromLocalDB(ctx context.Context, localDBPath string) (ImportResult, error) {
	if !app.SyncEnabled() {
		return ImportResult{}, ErrSyncNotConfigured
	}
	if _, err := os.Stat(localDBPath); err != nil {
		return ImportResult{}, fmt.Errorf("local database %q not accessible: %w", localDBPath, err)
	}

	srcDB, err := OpenDB(localDBPath)
	if err != nil {
		return ImportResult{}, fmt.Errorf("open local database: %w", err)
	}
	defer srcDB.Close()

	rows, err := srcDB.QueryContext(ctx, `SELECT id, content, type, created_at FROM flashbacks ORDER BY created_at ASC`)
	if err != nil {
		return ImportResult{}, fmt.Errorf("query local flashbacks: %w", err)
	}
	type localNote struct {
		id, content, noteType, createdAt string
	}
	var notes []localNote
	for rows.Next() {
		var n localNote
		if err := rows.Scan(&n.id, &n.content, &n.noteType, &n.createdAt); err != nil {
			rows.Close()
			return ImportResult{}, fmt.Errorf("scan local flashback: %w", err)
		}
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ImportResult{}, err
	}
	rows.Close()

	conn, err := app.DB.Conn(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return ImportResult{}, err
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer tx.Rollback()

	var result ImportResult
	for _, n := range notes {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM flashbacks WHERE id = ? LIMIT 1`, n.id).Scan(&exists)
		if err == nil {
			result.Skipped++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ImportResult{}, err
		}

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO flashbacks (id, content, type, created_at) VALUES (?, ?, ?, ?)`,
			n.id, n.content, n.noteType, n.createdAt,
		); err != nil {
			return ImportResult{}, fmt.Errorf("insert flashback %s: %w", n.id, err)
		}

		if err := copyNoteMetadata(ctx, srcDB, tx, n.id); err != nil {
			return ImportResult{}, fmt.Errorf("copy metadata for %s: %w", n.id, err)
		}
		if err := copyNoteEmbeddings(ctx, srcDB, tx, n.id); err != nil {
			return ImportResult{}, fmt.Errorf("copy embeddings for %s: %w", n.id, err)
		}

		result.Imported++
	}

	if err := tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

func copyNoteMetadata(ctx context.Context, srcDB *sql.DB, dstTx *sql.Tx, noteID string) error {
	rows, err := srcDB.QueryContext(ctx,
		`SELECT key, value, COALESCE(source, 'system'), created_at FROM metadata WHERE flashback_id = ?`,
		noteID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var key, source, createdAt string
		var value sql.NullString
		if err := rows.Scan(&key, &value, &source, &createdAt); err != nil {
			return err
		}
		if _, err := dstTx.ExecContext(ctx,
			`INSERT INTO metadata (flashback_id, key, value, source, created_at) VALUES (?, ?, ?, ?, ?)`,
			noteID, key, value, source, createdAt,
		); err != nil {
			return err
		}
	}
	return rows.Err()
}

func copyNoteEmbeddings(ctx context.Context, srcDB *sql.DB, dstTx *sql.Tx, noteID string) error {
	rows, err := srcDB.QueryContext(ctx,
		`SELECT vector FROM embeddings WHERE flashback_id = ?`,
		noteID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var vec []byte
		if err := rows.Scan(&vec); err != nil {
			return err
		}
		if _, err := dstTx.ExecContext(ctx,
			`INSERT INTO embeddings (flashback_id, vector) VALUES (?, ?)`,
			noteID, vec,
		); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (app *App) maybeCheckpoint(ctx context.Context) {
	stats, err := app.SyncDB.Stats(ctx)
	if err != nil || stats.MainWalSize < autoCheckpointWalBytes {
		return
	}
	if err := app.SyncDB.Checkpoint(ctx); err != nil {
		log.Printf("turso checkpoint failed: %v", err)
	}
}

func withBoundedTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}
