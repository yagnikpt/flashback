package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yagnikpt/flashback/internal/config"
	"github.com/yagnikpt/flashback/internal/migration"
	"google.golang.org/genai"
)

func TestOpenDBEnablesForeignKeysAndCascadeDelete(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "flashback.db")
	db, err := OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB failed: %v", err)
	}
	defer db.Close()

	if err := migration.Migrate(db); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	var fkEnabled int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fkEnabled); err != nil {
		t.Fatalf("PRAGMA foreign_keys query failed: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("expected PRAGMA foreign_keys = 1, got %d", fkEnabled)
	}

	a := &App{DB: db, Config: config.DefaultConfig()}
	ctx := context.Background()

	vec := make([]float32, 768)
	vec[0] = 0.5
	vec[1] = 0.5
	if err := a.InsertNote(ctx, "cascade test", "text", map[string]string{"tldr": "test"}, vec); err != nil {
		t.Fatalf("InsertNote failed: %v", err)
	}

	notes, err := a.RetrieveNotesBySimilarity(ctx, vec)
	if err != nil {
		t.Fatalf("RetrieveNotesBySimilarity failed: %v", err)
	}
	if len(notes) != 1 {
		t.Fatalf("expected 1 note, got %d", len(notes))
	}

	if err := a.DeleteNoteByID(ctx, notes[0].ID); err != nil {
		t.Fatalf("DeleteNoteByID failed: %v", err)
	}

	var embCount, metaCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM embeddings").Scan(&embCount); err != nil {
		t.Fatalf("count embeddings failed: %v", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM metadata").Scan(&metaCount); err != nil {
		t.Fatalf("count metadata failed: %v", err)
	}
	if embCount != 0 || metaCount != 0 {
		t.Fatalf("expected cascade delete to remove embeddings and metadata, got embeddings=%d metadata=%d", embCount, metaCount)
	}
}

func TestNewAppUsesV1APIVersion(t *testing.T) {
	t.Setenv("GOOGLE_GENAI_API_VERSION", "v1beta")
	a := NewApp(nil, config.Config{APIKey: "test-key"})
	if got := a.Gemini.ClientConfig().HTTPOptions.APIVersion; got != "v1" {
		t.Fatalf("expected APIVersion %q, got %q", "v1", got)
	}
}

func TestGenerateEmbeddingUsesConfiguredModelAndTextTaskInstruction(t *testing.T) {
	var capturedPath string
	var capturedBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		bodyBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bodyBytes, &capturedBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"embeddings":[{"values":[0.1,0.2]}]}`))
	}))
	defer srv.Close()

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: "test-key",
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    srv.URL,
			APIVersion: "v1",
		},
	})
	if err != nil {
		t.Fatalf("genai.NewClient failed: %v", err)
	}

	a := &App{
		Gemini: client,
		Config: config.Config{
			Model:          "custom-gen-model",
			EmbeddingModel: "custom-embed-model",
		},
	}

	vals, err := a.GenerateEmbeddingForNote(context.Background(), "hello world", "RETRIEVAL_QUERY")
	if err != nil {
		t.Fatalf("GenerateEmbeddingForNote failed: %v", err)
	}
	if len(vals) != 2 {
		t.Fatalf("expected 2 embedding values, got %d", len(vals))
	}
	if !strings.HasPrefix(capturedPath, "/v1/models/custom-embed-model:") {
		t.Errorf("expected /v1/models/custom-embed-model:* path, got %q", capturedPath)
	}

	reqs, ok := capturedBody["requests"].([]any)
	if !ok || len(reqs) != 1 {
		t.Fatalf("expected 1 request in payload, got %#v", capturedBody["requests"])
	}
	reqObj := reqs[0].(map[string]any)
	if _, hasTaskType := reqObj["taskType"]; hasTaskType {
		t.Errorf("did not expect taskType field in payload, got %v", reqObj["taskType"])
	}
	contentObj := reqObj["content"].(map[string]any)
	parts := contentObj["parts"].([]any)
	text := parts[0].(map[string]any)["text"].(string)
	if text != "task: search result | query: hello world" {
		t.Errorf("unexpected embedding prompt text: %q", text)
	}

	if _, err := a.GenerateEmbeddingForNote(context.Background(), "doc body", "RETRIEVAL_DOCUMENT"); err != nil {
		t.Fatalf("GenerateEmbeddingForNote document failed: %v", err)
	}
	reqs = capturedBody["requests"].([]any)
	text = reqs[0].(map[string]any)["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
	if text != "title: none | text: doc body" {
		t.Errorf("unexpected document embedding prompt text: %q", text)
	}
}

func TestGenerateMetadataForWebNoteNonAPIErrorDoesNotPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	// Point GenAI client to a closed server to trigger a non-APIError transport error.
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedSrv.Close()

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: "test-key",
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    closedSrv.URL,
			APIVersion: "v1",
		},
	})
	if err != nil {
		t.Fatalf("genai.NewClient failed: %v", err)
	}

	a := &App{
		Gemini: client,
		Config: config.DefaultConfig(),
	}

	_, err = a.GenerateMetadataForWebNote(context.Background(), "example content")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		t.Fatalf("expected non-APIError transport error, got APIError: %+v", apiErr)
	}

	// Verify GenerateMetadataForImage HTTP status failure returns non-panicking error through GenerateMetadataForWebNote.
	genSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"text":"{\"image\":%q,\"image_main\":\"true\",\"tldr\":\"ok\"}"}]}}]}`, srv.URL+"/missing.jpg")
		_, _ = w.Write([]byte(resp))
	}))
	defer genSrv.Close()

	client2, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: "test-key",
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    genSrv.URL,
			APIVersion: "v1",
		},
	})
	if err != nil {
		t.Fatalf("genai.NewClient failed: %v", err)
	}
	a.Gemini = client2

	_, err = a.GenerateMetadataForWebNote(context.Background(), "example content")
	if err == nil {
		t.Fatal("expected error when image fetch returns 404, got nil")
	}
}
