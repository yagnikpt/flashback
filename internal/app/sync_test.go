package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/yagnikpt/flashback/internal/config"
	"github.com/yagnikpt/flashback/internal/migration"
	turso "turso.tech/database/tursogo"
)

func newOfflineTestSyncApp(t *testing.T) *App {
	t.Helper()

	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedSrv.Close()

	bootstrap := false
	dir := t.TempDir()
	dbPath := filepath.Join(dir, SyncDBFileName)

	ctx := context.Background()
	syncDB, db, err := OpenSyncDB(ctx, turso.TursoSyncDbConfig{
		Path:             dbPath,
		RemoteUrl:        closedSrv.URL,
		AuthToken:        "test-token",
		BootstrapIfEmpty: &bootstrap,
	})
	if err != nil {
		t.Fatalf("OpenSyncDB failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := migration.Migrate(db); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.TursoURL = closedSrv.URL
	cfg.TursoAuthToken = "test-token"
	cfg.AutoSync = true

	return &App{
		DB:      db,
		SyncDB:  syncDB,
		DataDir: dir,
		DBPath:  dbPath,
		Config:  cfg,
	}
}

func TestSyncDisabledReturnsErrSyncNotConfigured(t *testing.T) {
	ctx := context.Background()
	a := &App{Config: config.DefaultConfig()}

	if a.SyncEnabled() {
		t.Fatal("expected SyncEnabled false")
	}
	if a.AutoSyncEnabled() {
		t.Fatal("expected AutoSyncEnabled false")
	}

	if _, err := a.Pull(ctx); !errors.Is(err, ErrSyncNotConfigured) {
		t.Fatalf("expected ErrSyncNotConfigured from Pull, got %v", err)
	}
	if err := a.Push(ctx); !errors.Is(err, ErrSyncNotConfigured) {
		t.Fatalf("expected ErrSyncNotConfigured from Push, got %v", err)
	}
	if _, err := a.Sync(ctx); !errors.Is(err, ErrSyncNotConfigured) {
		t.Fatalf("expected ErrSyncNotConfigured from Sync, got %v", err)
	}
	if _, err := a.SyncStats(ctx); !errors.Is(err, ErrSyncNotConfigured) {
		t.Fatalf("expected ErrSyncNotConfigured from SyncStats, got %v", err)
	}
	if err := a.Checkpoint(ctx); !errors.Is(err, ErrSyncNotConfigured) {
		t.Fatalf("expected ErrSyncNotConfigured from Checkpoint, got %v", err)
	}

	// AutoPull and AutoPush should be safe no-ops when sync is disabled.
	pulled, err := a.AutoPull(ctx)
	if err != nil || pulled {
		t.Fatalf("expected AutoPull no-op, got pulled=%v err=%v", pulled, err)
	}
	if err := a.AutoPush(ctx); err != nil {
		t.Fatalf("expected AutoPush no-op, got %v", err)
	}
}

func TestOpenSyncDBSupportsForeignKeysStatsCheckpointAndOfflineFallback(t *testing.T) {
	ctx := context.Background()
	a := newOfflineTestSyncApp(t)

	vec := make([]float32, 768)
	vec[0] = 0.8
	vec[1] = 0.6

	if err := a.InsertNote(ctx, "sync note", "text", map[string]string{"tldr": "sync"}, vec); err != nil {
		t.Fatalf("InsertNote on sync DB failed: %v", err)
	}

	stats, err := a.SyncStats(ctx)
	if err != nil {
		t.Fatalf("SyncStats failed: %v", err)
	}
	if stats.CdcOperations == 0 {
		t.Fatalf("expected non-zero CdcOperations after local insert, got %d", stats.CdcOperations)
	}

	if err := a.Checkpoint(ctx); err != nil {
		t.Fatalf("Checkpoint failed: %v", err)
	}

	// Offline AutoPull / AutoPush should fail softly without blocking local operations.
	if _, err := a.AutoPull(ctx); err == nil {
		t.Fatal("expected AutoPull error when remote is unreachable")
	}
	if err := a.AutoPush(ctx); err == nil {
		t.Fatal("expected AutoPush error when remote is unreachable")
	}

	notes, err := a.RetrieveNotesBySimilarity(ctx, vec)
	if err != nil {
		t.Fatalf("RetrieveNotesBySimilarity failed: %v", err)
	}
	if len(notes) != 1 || notes[0].Content != "sync note" {
		t.Fatalf("unexpected notes after offline sync attempt: %+v", notes)
	}

	if err := a.DeleteNoteByID(ctx, notes[0].ID); err != nil {
		t.Fatalf("DeleteNoteByID failed: %v", err)
	}

	var embCount, metaCount int
	if err := a.DB.QueryRow("SELECT COUNT(*) FROM embeddings").Scan(&embCount); err != nil {
		t.Fatalf("count embeddings failed: %v", err)
	}
	if err := a.DB.QueryRow("SELECT COUNT(*) FROM metadata").Scan(&metaCount); err != nil {
		t.Fatalf("count metadata failed: %v", err)
	}
	if embCount != 0 || metaCount != 0 {
		t.Fatalf("expected cascade delete on sync DB, got embeddings=%d metadata=%d", embCount, metaCount)
	}
}

func TestImportFromLocalDBCopiesNotesMetadataAndEmbeddings(t *testing.T) {
	ctx := context.Background()
	syncApp := newOfflineTestSyncApp(t)

	localPath := filepath.Join(t.TempDir(), LocalDBFileName)
	localDB, err := OpenDB(localPath)
	if err != nil {
		t.Fatalf("OpenDB failed: %v", err)
	}
	defer localDB.Close()

	if err := migration.Migrate(localDB); err != nil {
		t.Fatalf("Migrate localDB failed: %v", err)
	}

	localApp := &App{DB: localDB, Config: config.DefaultConfig()}
	vec := make([]float32, 768)
	vec[0] = 1
	if err := localApp.InsertNote(ctx, "local note to import", "text", map[string]string{
		"tldr": "imported tldr",
		"tags": `["Sync","Turso"]`,
	}, vec); err != nil {
		t.Fatalf("local InsertNote failed: %v", err)
	}

	res, err := syncApp.ImportFromLocalDB(ctx, localPath)
	if err != nil {
		t.Fatalf("ImportFromLocalDB failed: %v", err)
	}
	if res.Imported != 1 || res.Skipped != 0 {
		t.Fatalf("expected Imported=1 Skipped=0, got %+v", res)
	}

	// Re-running import should skip existing notes by ID.
	res2, err := syncApp.ImportFromLocalDB(ctx, localPath)
	if err != nil {
		t.Fatalf("second ImportFromLocalDB failed: %v", err)
	}
	if res2.Imported != 0 || res2.Skipped != 1 {
		t.Fatalf("expected Imported=0 Skipped=1 on second run, got %+v", res2)
	}

	// Verify vector similarity search and metadata work on the imported note.
	matches, err := syncApp.RetrieveNotesBySimilarity(ctx, vec)
	if err != nil {
		t.Fatalf("RetrieveNotesBySimilarity on imported note failed: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(matches))
	}
	if matches[0].Content != "local note to import" || matches[0].Metadata["tldr"] != "imported tldr" {
		t.Fatalf("unexpected imported note: %+v", matches[0])
	}
}
