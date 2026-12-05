package notelist

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEmptyListShowsSingleNoItemsText(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := updated.(Model).View().Content

	if !strings.Contains(view, "No items") {
		t.Fatalf("expected status bar empty message %q in view, got:\n%s", "No items", view)
	}
	if strings.Contains(view, "No items.") {
		t.Fatalf("expected duplicate empty message %q to be suppressed, got:\n%s", "No items.", view)
	}
}
