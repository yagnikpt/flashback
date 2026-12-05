package insertnote

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestInsertNoteFeedbackAndBounds(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 22})
	m = updated.(Model)

	view := m.View().Content
	if strings.Contains(view, "LINK") {
		t.Fatalf("expected no popup badge in add note view, got:\n%s", view)
	}

	m.textarea.SetValue("https://docs.turso.tech/guides/vector-search")
	if strings.Contains(m.View().Content, "LINK") {
		t.Fatalf("expected no popup badge for URL input, got:\n%s", m.View().Content)
	}

	updated, _ = m.Update(addNoteMsg{success: true})
	m = updated.(Model)
	view = m.View().Content

	if !strings.Contains(view, "Note saved.") {
		t.Fatalf("expected success banner, got:\n%s", view)
	}
	if gotW := lipgloss.Width(view); gotW > 80 {
		t.Fatalf("width %d exceeds 80", gotW)
	}
	if gotH := lipgloss.Height(view); gotH != 22 {
		t.Fatalf("expected full viewport height 22, got %d\n%s", gotH, view)
	}
}
