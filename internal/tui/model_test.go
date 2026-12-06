package tui

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/tui/theme"
	turso "turso.tech/database/tursogo"
)

func assertExactBounds(t *testing.T, label, rendered string, wantW, wantH int) {
	t.Helper()
	if gotW := lipgloss.Width(rendered); gotW > wantW {
		t.Fatalf("%s width %d exceeds terminal width %d\n%s", label, gotW, wantW, rendered)
	}
	if gotH := lipgloss.Height(rendered); gotH != wantH {
		t.Fatalf("%s height %d != terminal height %d\n%s", label, gotH, wantH, rendered)
	}
}

func TestTabAndNumericNavigation(t *testing.T) {
	m := NewModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m = updated.(Model)

	if m.active != screenListNotes {
		t.Fatalf("expected initial screenListNotes, got %v", m.active)
	}
	view := m.View().Content
	if !strings.Contains(view, "flashback") || !strings.Contains(view, "Manage Notes") {
		t.Fatalf("expected header brand and tabs in view, got:\n%s", view)
	}
	if strings.Contains(view, "tab · 1-3") {
		t.Fatalf("expected filler hint removed, got:\n%s", view)
	}

	// Numeric shortcut '3' jumps to Search Notes
	updated, _ = m.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	m = updated.(Model)
	if m.active != screenSearchNotes {
		t.Fatalf("expected screenSearchNotes after pressing 3, got %v", m.active)
	}

	// In Search Notes with focused input, pressing '1' must NOT switch tabs
	updated, _ = m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	m = updated.(Model)
	if m.active != screenSearchNotes {
		t.Fatalf("expected to remain on screenSearchNotes while typing '1', got %v", m.active)
	}

	// Tab switches back to Manage Notes
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if m.active != screenListNotes {
		t.Fatalf("expected tab to wrap to screenListNotes, got %v", m.active)
	}
}

func TestAllScreensFillExactTerminalHeight(t *testing.T) {
	sizes := []struct {
		name string
		w, h int
	}{
		{"wide", 120, 34},
		{"narrow", 80, 24},
	}

	for _, sz := range sizes {
		t.Run(sz.name, func(t *testing.T) {
			m := NewModel(nil)
			updated, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			m = updated.(Model)

			assertExactBounds(t, "Manage Notes", m.View().Content, sz.w, sz.h)

			updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			m = updated.(Model)
			assertExactBounds(t, "Add Note", m.View().Content, sz.w, sz.h)

			updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			m = updated.(Model)
			assertExactBounds(t, "Search Notes", m.View().Content, sz.w, sz.h)
		})
	}
}

func TestDynamicContrastUpdateFromOSCEvents(t *testing.T) {
	m := NewModel(nil)

	updated, _ := m.Update(tea.BackgroundColorMsg{Color: color.NRGBA{R: 0x1c, G: 0x1c, B: 0x1c, A: 255}})
	m = updated.(Model)
	updated, _ = m.Update(tea.ForegroundColorMsg{Color: color.NRGBA{R: 0xe5, G: 0xe5, B: 0xd8, A: 255}})
	m = updated.(Model)
	updated, _ = m.Update(uv.UnknownOscEvent("\x1b]4;4;rgb:8080/9f9f/b8b8\x07"))
	m = updated.(Model)

	if m.theme.AccentFg == nil {
		t.Fatal("expected AccentFg to be computed after OSC 4 + 10 + 11 events")
	}
	if ratio := theme.ContrastRatio(m.theme.AccentRGB, m.theme.AccentFg); ratio < 4.5 {
		t.Fatalf("expected computed contrast >= 4.5, got %.2f", ratio)
	}
}

func TestSyncBadgeRendersWithinBounds(t *testing.T) {
	a := &app.App{SyncDB: &turso.TursoSyncDb{}}
	m := NewModel(a)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m = updated.(Model)

	updated, _ = m.Update(syncResultMsg{pulled: false, err: nil})
	m = updated.(Model)

	view := m.View().Content
	if !strings.Contains(view, "synced") {
		t.Fatalf("expected synced badge in header, got:\n%s", view)
	}
	assertExactBounds(t, "Synced header", view, 120, 34)

	updated, _ = m.Update(syncResultMsg{err: contextErrForTest{}})
	m = updated.(Model)
	view = m.View().Content
	if !strings.Contains(view, "offline") {
		t.Fatalf("expected offline badge in header, got:\n%s", view)
	}
	assertExactBounds(t, "Offline header", view, 120, 34)
}

type contextErrForTest struct{}

func (contextErrForTest) Error() string { return "network unavailable" }
