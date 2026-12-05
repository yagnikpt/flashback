package searchnotes

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/yagnikpt/flashback/internal/models"
)

func TestSearchInputHasSingleIcon(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m = updated.(Model)

	view := m.View().Content
	if count := strings.Count(view, "⌕"); count != 1 {
		t.Fatalf("expected exactly 1 search icon, got %d:\n%s", count, view)
	}
	if gotH := lipgloss.Height(view); gotH != 32 {
		t.Fatalf("expected full viewport height 32, got %d", gotH)
	}
}

func TestSearchResultsSplitPreviewAndBounds(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m = updated.(Model)

	updated, _ = m.Update(searchResultsMsg{
		notes: []models.FlashbackWithMetadata{
			{
				Flashback: models.Flashback{
					ID:        "note-1",
					Content:   "https://docs.turso.tech/guides/vector-search",
					Type:      "link",
					CreatedAt: "2026-12-05T12:00:00Z",
				},
				Metadata: map[string]string{
					"tags": `["Turso", "Vector Search"]`,
					"tldr": "Native vector search in Turso.",
				},
			},
		},
	})
	m = updated.(Model)
	view := m.View().Content

	for _, want := range []string{"LINK", "Turso", "Native vector search in Turso."} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in search results view, got:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Results") || strings.Contains(view, "Note Details") {
		t.Fatalf("expected redundant subtitles removed, got:\n%s", view)
	}
	if gotW := lipgloss.Width(view); gotW > 120 {
		t.Fatalf("width %d exceeds 120", gotW)
	}
	if gotH := lipgloss.Height(view); gotH != 32 {
		t.Fatalf("expected full viewport height 32, got %d", gotH)
	}
}
