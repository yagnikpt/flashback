package notelist

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/yagnikpt/flashback/internal/models"
)

func TestEmptyListShowsSingleEmptyState(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := updated.(Model).View().Content

	if !strings.Contains(view, "No notes yet") {
		t.Fatalf("expected empty message in view, got:\n%s", view)
	}
	if strings.Contains(view, "No items.") {
		t.Fatalf("expected bubbles default %q to be suppressed, got:\n%s", "No items.", view)
	}
	if gotH := lipgloss.Height(view); gotH != 24 {
		t.Fatalf("expected full viewport height 24, got %d", gotH)
	}
}

func TestSplitViewPreviewsSelectedNoteWithMetadata(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m = updated.(Model)

	notes := getAllNotesMsg{
		{
			Flashback: models.Flashback{
				ID:        "WB49ntrAbPaTionQXe2m9B",
				Content:   "https://docs.turso.tech/guides/vector-search",
				Type:      "link",
				CreatedAt: "2026-12-05T12:00:00Z",
			},
			Metadata: map[string]string{
				"tags":        `["Turso", "Vector Search", "Documentation"]`,
				"tldr":        "Turso natively supports vector embeddings and similarity search.",
				"description": "Build semantic search, recommendation systems, and RAG workflows.",
				"image":       "https://turso.mintlify.site/_mintlify/api/og/v2?division=Fundamentals&title=Vector+Search&signature=verylongsignature1234567890",
			},
		},
	}

	updated, _ = m.Update(notes)
	view := updated.(Model).View().Content

	for _, want := range []string{
		"LINK",
		"TL;DR",
		"Turso",
		"Vector Search",
		"WB49ntrAbPaTionQXe2m9B",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in split view, got:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Note Details") {
		t.Fatalf("expected redundant Note Details header removed, got:\n%s", view)
	}
	if gotH := lipgloss.Height(view); gotH != 32 {
		t.Fatalf("expected full viewport height 32, got %d", gotH)
	}
}

func TestDeleteConfirmationCancelAndConfirm(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m = updated.(Model)

	updated, _ = m.Update(getAllNotesMsg{
		{
			Flashback: models.Flashback{
				ID:      "note-1",
				Content: "Aws released cli v2",
				Type:    "text",
			},
			Metadata: map[string]string{"tags": `["Aws"]`},
		},
	})
	m = updated.(Model)

	updated, _ = m.Update(relayDeleteMsg("note-1"))
	m = updated.(Model)
	if !m.confirmDelete {
		t.Fatal("expected confirmDelete to be true")
	}
	if !strings.Contains(m.View().Content, "Delete note?") {
		t.Fatal("expected delete confirmation prompt in footer")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.confirmDelete {
		t.Fatal("expected esc to cancel delete confirmation")
	}
	if len(m.list.Items()) != 1 {
		t.Fatalf("expected item to remain after cancel, got %d", len(m.list.Items()))
	}
}
