package app

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"

	"github.com/lithammer/shortuuid/v4"
	"github.com/yagnikpt/flashback/internal/config"
	"github.com/yagnikpt/flashback/internal/models"
	turso "turso.tech/database/tursogo"
)

type pragmaConnector struct {
	driver driver.Driver
	dsn    string
}

func (c pragmaConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.driver.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	if execer, ok := conn.(driver.ExecerContext); ok {
		if _, err := execer.ExecContext(ctx, "PRAGMA foreign_keys = ON", nil); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func (c pragmaConnector) Driver() driver.Driver {
	return c.driver
}

// OpenDB opens a Turso database and enables PRAGMA foreign_keys = ON on every connection.
func OpenDB(dsn string) (*sql.DB, error) {
	baseDB, err := sql.Open("turso", dsn)
	if err != nil {
		return nil, err
	}
	drv := baseDB.Driver()
	_ = baseDB.Close()

	db := sql.OpenDB(pragmaConnector{driver: drv, dsn: dsn})
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// OpenSyncDB opens a Turso synced database using TursoSyncDbConfig and returns
// both the sync engine handle and a pooled *sql.DB connection.
func OpenSyncDB(ctx context.Context, cfg turso.TursoSyncDbConfig) (*turso.TursoSyncDb, *sql.DB, error) {
	if cfg.ClientName == "" {
		cfg.ClientName = "flashback"
	}

	syncDB, err := turso.NewTursoSyncDb(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}

	db, err := syncDB.Connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, nil, err
	}

	return syncDB, db, nil
}

func (app *App) InsertNote(ctx context.Context, content, dataType string, metadata map[string]string, embeddings []float32) error {
	id := shortuuid.New()
	conn, err := app.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return err
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	insertQuery := `INSERT INTO flashbacks (id, content, type) VALUES (?, ?, ?)`
	_, err = tx.Exec(insertQuery, id, content, dataType)
	if err != nil {
		return err
	}

	insertMetadataQuery := `INSERT INTO metadata (flashback_id, key, value) VALUES (?, ?, ?)`
	for key, value := range metadata {
		_, err := tx.Exec(insertMetadataQuery, id, key, value)
		if err != nil {
			return err
		}
	}

	embeddingsData, err := json.Marshal(embeddings)
	if err != nil {
		return err
	}
	insertEmbeddingQuery := `INSERT INTO embeddings (flashback_id, vector) VALUES (?, vector32(?))`
	_, err = tx.Exec(insertEmbeddingQuery, id, string(embeddingsData))
	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	return nil
}

func (app *App) similarityThreshold() float64 {
	if app.Config.SimilarityThreshold > 0 {
		return app.Config.SimilarityThreshold
	}
	return config.DefaultSimilarityThreshold
}

func (app *App) searchLimit() int {
	if app.Config.SearchLimit > 0 {
		return app.Config.SearchLimit
	}
	return config.DefaultSearchLimit
}

func (app *App) RetrieveNotesBySimilarity(ctx context.Context, vector []float32) ([]models.FlashbackWithMetadata, error) {
	if len(vector) == 0 {
		return []models.FlashbackWithMetadata{}, nil
	}
	embeddings, err := json.Marshal(vector)
	if err != nil {
		return nil, err
	}

	query := `
    WITH top_matches AS (
        SELECT f.id, f.content, f.type, f.created_at,
               vector_distance_cos(e.vector, vector32(?)) AS distance
        FROM flashbacks f
        JOIN embeddings e ON f.id = e.flashback_id
        WHERE vector_distance_cos(e.vector, vector32(?)) < ?
        ORDER BY distance ASC
        LIMIT ?
    )
    SELECT tm.id, tm.content, tm.type, tm.created_at, m.key, m.value
    FROM top_matches tm
    LEFT JOIN metadata m ON tm.id = m.flashback_id
    ORDER BY tm.distance ASC
    `

	rows, err := app.DB.QueryContext(ctx, query, string(embeddings), string(embeddings), app.similarityThreshold(), app.searchLimit())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	flashbacks := []models.FlashbackWithMetadata{}
	idIndex := make(map[string]int)
	for rows.Next() {
		var id, content, dataType, createdAt string
		var key, value sql.NullString
		if err := rows.Scan(&id, &content, &dataType, &createdAt, &key, &value); err != nil {
			return nil, err
		}

		idx, exists := idIndex[id]
		if !exists {
			idx = len(flashbacks)
			idIndex[id] = idx
			flashbacks = append(flashbacks, models.FlashbackWithMetadata{
				Flashback: models.Flashback{
					ID:        id,
					Content:   content,
					Type:      dataType,
					CreatedAt: createdAt,
				},
				Metadata: make(map[string]string),
			})
		}
		if key.Valid && key.String != "" {
			flashbacks[idx].Metadata[key.String] = value.String
		}
	}

	return flashbacks, nil
}

func (app *App) GetAllNotes(ctx context.Context) ([]models.FlashbackWithMetadata, error) {
	query := `
    SELECT f.id, f.content, f.type, f.created_at, m.key, m.value
    FROM flashbacks f
    LEFT JOIN metadata m ON f.id = m.flashback_id
    ORDER BY f.created_at DESC
    `

	rows, err := app.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	flashbacks := []models.FlashbackWithMetadata{}
	idIndex := make(map[string]int)
	for rows.Next() {
		var id, content, dataType, createdAt string
		var key, value sql.NullString
		if err := rows.Scan(&id, &content, &dataType, &createdAt, &key, &value); err != nil {
			return nil, err
		}

		idx, exists := idIndex[id]
		if !exists {
			idx = len(flashbacks)
			idIndex[id] = idx
			flashbacks = append(flashbacks, models.FlashbackWithMetadata{
				Flashback: models.Flashback{
					ID:        id,
					Content:   content,
					Type:      dataType,
					CreatedAt: createdAt,
				},
				Metadata: make(map[string]string),
			})
		}
		if key.Valid && key.String != "" {
			flashbacks[idx].Metadata[key.String] = value.String
		}
	}

	return flashbacks, nil
}

func (app *App) GetNoteByID(ctx context.Context, id string) (models.FlashbackWithMetadata, error) {
	query := `
    SELECT f.id, f.content, f.type, f.created_at, m.key, m.value
    FROM flashbacks f
    LEFT JOIN metadata m ON f.id = m.flashback_id
    WHERE f.id = ?
    `

	rows, err := app.DB.QueryContext(ctx, query, id)
	if err != nil {
		return models.FlashbackWithMetadata{}, err
	}
	defer rows.Close()

	var flashback models.FlashbackWithMetadata
	flashback.Metadata = make(map[string]string)
	found := false

	for rows.Next() {
		var key, value sql.NullString
		if err := rows.Scan(&flashback.ID, &flashback.Content, &flashback.Type, &flashback.CreatedAt, &key, &value); err != nil {
			return models.FlashbackWithMetadata{}, err
		}
		found = true
		if key.Valid && key.String != "" {
			flashback.Metadata[key.String] = value.String
		}
	}

	if !found {
		return models.FlashbackWithMetadata{}, sql.ErrNoRows
	}

	return flashback, nil
}

func (app *App) DeleteNoteByID(ctx context.Context, id string) error {
	conn, err := app.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return err
	}

	deleteQuery := `DELETE FROM flashbacks WHERE id = ?`
	_, err = conn.ExecContext(ctx, deleteQuery, id)
	if err != nil {
		return err
	}
	return nil
}
