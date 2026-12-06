package notelist

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/models"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

const splitMinWidth = 96

type Model struct {
	app             *app.App
	theme           theme.Theme
	delegate        *noteDelegate
	list            list.Model
	viewport        viewport.Model
	width           int
	height          int
	showingNote     bool
	detailFocused   bool
	activeNote      models.FlashbackWithMetadata
	previewNoteID   string
	confirmDelete   bool
	pendingDeleteID string
}

func (m *Model) ResetView() {
	m.activeNote = models.FlashbackWithMetadata{}
	m.showingNote = false
	m.detailFocused = false
	m.confirmDelete = false
	m.pendingDeleteID = ""
}

// SetTheme updates the active color theme on the model and its delegate.
func (m *Model) SetTheme(t theme.Theme) {
	m.theme = t
	if m.delegate != nil {
		m.delegate.theme = t
	}
	m.syncDetailViewport(true)
}

// IsCapturingInput reports whether typing is currently captured by filtering or delete confirmation.
func (m Model) IsCapturingInput() bool {
	return m.list.FilterState() == list.Filtering || m.confirmDelete
}

// IsViewingDetail reports whether a note detail pane or view is currently focused.
func (m Model) IsViewingDetail() bool {
	return m.showingNote || (m.isSplit() && m.detailFocused)
}

// RefreshCmd reloads notes from the database.
func (m Model) RefreshCmd() tea.Cmd {
	if m.app == nil {
		return nil
	}
	return getAllNotesCmd(m)
}

type item struct {
	note models.FlashbackWithMetadata
	desc string
}

func (i item) Title() string       { return i.note.Content }
func (i item) Description() string { return i.desc }
func (i item) FilterValue() string {
	return strings.TrimSpace(i.note.Content + " " + i.note.Metadata["tags"] + " " + i.note.Metadata["tldr"])
}

func NewModel(app *app.App) Model {
	t := theme.DefaultTheme(true)
	items := make([]list.Item, 0)
	d := newDelegate(newDelegateKeyMap(), t)
	l := list.New(items, d, 0, 0)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.DisableQuitKeybindings()
	l.Styles.NoItems = lipgloss.NewStyle().Transform(func(string) string { return "" })

	vp := viewport.New()
	vp.SoftWrap = true

	m := Model{
		app:         app,
		theme:       t,
		delegate:    d,
		list:        l,
		viewport:    vp,
		width:       80,
		height:      24,
		showingNote: false,
		activeNote:  models.FlashbackWithMetadata{},
	}
	m.applyLayoutSizes()
	return m
}

func (m Model) Init() tea.Cmd {
	if m.app == nil {
		return getDimensionsCmd()
	}
	return tea.Batch(getAllNotesCmd(m), getDimensionsCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case getAllNotesMsg:
		notes := []models.FlashbackWithMetadata(msg)
		items := make([]list.Item, len(notes))
		for i := range items {
			parsedTime, _ := time.Parse(time.RFC3339, notes[i].CreatedAt)
			items[i] = item{
				note: notes[i],
				desc: humanize.Time(parsedTime),
			}
		}
		m.list.SetItems(items)
		m.syncDetailViewport(true)

	case chosenNoteMsg:
		note := models.FlashbackWithMetadata(msg)
		if note.ID != "" {
			m.activeNote = note
		}
		if m.isSplit() {
			m.detailFocused = true
		} else {
			m.showingNote = true
		}
		m.syncDetailViewport(true)

	case relayChooseMsg:
		if it, ok := m.list.SelectedItem().(item); ok && it.note.ID == string(msg) {
			m.activeNote = it.note
			if m.isSplit() {
				m.detailFocused = true
			} else {
				m.showingNote = true
			}
			m.syncDetailViewport(true)
			return m, nil
		}
		return m, chooseNoteCmd(m, string(msg))

	case relayDeleteMsg:
		m.confirmDelete = true
		m.pendingDeleteID = string(msg)
		return m, nil

	case dimensionsMsg:
		if m.width == 0 || m.height == 0 {
			m.width = msg.width
			m.height = msg.height
			m.applyLayoutSizes()
			m.syncDetailViewport(false)
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.isSplit() && m.showingNote {
			m.showingNote = false
			m.detailFocused = true
		}
		m.applyLayoutSizes()
		m.syncDetailViewport(false)

	case tea.KeyPressMsg:
		if m.confirmDelete {
			switch msg.String() {
			case "y", "Y", "enter":
				index := m.list.Index()
				id := m.pendingDeleteID
				m.list.RemoveItem(index)
				m.confirmDelete = false
				m.pendingDeleteID = ""
				m.syncDetailViewport(true)
				return m, deleteNoteCmd(m, id)
			case "n", "N", "esc":
				m.confirmDelete = false
				m.pendingDeleteID = ""
				return m, nil
			}
			return m, nil
		}

		if m.showingNote || (m.isSplit() && m.detailFocused) {
			switch msg.String() {
			case "esc":
				m.showingNote = false
				m.detailFocused = false
				return m, nil
			case "q":
				return m, tea.Quit
			}
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		}

		if m.list.FilterState() != list.Filtering {
			switch msg.String() {
			case "q":
				return m, tea.Quit
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	m.syncDetailViewport(false)

	return m, cmd
}

func (m Model) isSplit() bool {
	return m.width >= splitMinWidth
}

func (m Model) paneDimensions() (leftW, rightW, paneH int) {
	w := max(m.width, 40)
	h := max(m.height, 10)
	// Reserve 1 line for footer so paneH + 1 == h (uses full viewport)
	paneH = max(h-1, 6)
	if m.isSplit() {
		leftW = clampInt(w*38/100, 32, 48)
		// 1 left pad + leftW + 3 (" │ ") + rightW + 1 right pad = w
		rightW = max(w-leftW-5, 28)
		return leftW, rightW, paneH
	}
	return max(w-2, 28), max(w-2, 28), paneH
}

func (m *Model) applyLayoutSizes() {
	leftW, rightW, paneH := m.paneDimensions()
	m.list.SetSize(max(leftW, 20), paneH)
	m.viewport.SetWidth(max(rightW, 20))
	m.viewport.SetHeight(max(paneH-1, 4))
}

func (m *Model) syncDetailViewport(force bool) {
	var target models.FlashbackWithMetadata
	if m.showingNote && m.activeNote.ID != "" {
		target = m.activeNote
	} else if it, ok := m.list.SelectedItem().(item); ok {
		target = it.note
	}

	if target.ID == "" {
		if force || m.previewNoteID != "" {
			m.previewNoteID = ""
			m.viewport.SetContent("")
		}
		return
	}

	_, rightW, _ := m.paneDimensions()
	detailInnerW := max(rightW, 20)
	changed := target.ID != m.previewNoteID
	if force || changed {
		m.previewNoteID = target.ID
		m.viewport.SetContent(m.theme.RenderNoteDetail(target, detailInnerW))
		if changed {
			m.viewport.GotoTop()
		}
	}
}

func (m Model) View() tea.View {
	leftW, rightW, paneH := m.paneDimensions()
	outerPad := lipgloss.NewStyle().Padding(0, 1)

	var body string
	if m.isSplit() {
		leftPane := m.renderListPane(leftW, paneH, !m.detailFocused)
		sep := m.theme.VerticalDivider(paneH)
		rightPane := m.renderDetailPane(rightW, paneH, m.detailFocused)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, sep, rightPane)
	} else if m.showingNote {
		body = m.renderDetailPane(rightW, paneH, true)
	} else {
		body = m.renderListPane(leftW, paneH, true)
	}

	footer := m.renderFooter()
	return tea.NewView(outerPad.Render(body) + "\n" + footer)
}

func (m Model) renderListPane(width, height int, _ bool) string {
	total := len(m.list.Items())
	visible := len(m.list.VisibleItems())

	var content string
	if total == 0 {
		emptyMsg := m.theme.MutedStyle().Render("No notes yet")
		content = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, emptyMsg)
	} else if visible == 0 && m.list.FilterState() != list.Filtering {
		emptyMsg := m.theme.MutedStyle().Render("No matching notes")
		content = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, emptyMsg)
	} else {
		content = lipgloss.NewStyle().Width(width).Height(height).Render(m.list.View())
	}

	return content
}

func (m Model) renderDetailPane(width, height int, _ bool) string {
	innerH := max(height-1, 4)

	var content string
	if m.previewNoteID == "" {
		empty := m.theme.MutedStyle().Render("No note selected")
		content = lipgloss.Place(width, innerH, lipgloss.Center, lipgloss.Center, empty)
	} else {
		content = m.viewport.View()
	}

	return lipgloss.NewStyle().Width(width).Height(height).Render(
		lipgloss.JoinVertical(lipgloss.Left, "", content),
	)
}

func (m Model) renderFooter() string {
	if m.confirmDelete {
		prompt := lipgloss.NewStyle().
			Foreground(m.theme.Danger).
			Bold(true).
			Render("Delete note?")
		hint := m.theme.HelpBar([]theme.HelpBinding{
			{Key: "y", Desc: "confirm"},
			{Key: "n / esc", Desc: "cancel"},
		}, max(m.width-lipgloss.Width(prompt)-4, 20))
		return lipgloss.NewStyle().Padding(0, 1).Render(prompt + "  " + strings.TrimSpace(hint))
	}

	if m.showingNote || (m.isSplit() && m.detailFocused) {
		return m.theme.HelpBar([]theme.HelpBinding{
			{Key: "↑/↓", Desc: "scroll"},
			{Key: "esc", Desc: "back"},
			{Key: "q", Desc: "quit"},
		}, m.width)
	}

	if m.list.FilterState() == list.Filtering {
		return m.theme.HelpBar([]theme.HelpBinding{
			{Key: "enter", Desc: "apply"},
			{Key: "esc", Desc: "cancel"},
		}, m.width)
	}

	bindings := []theme.HelpBinding{
		{Key: "↑/↓", Desc: "navigate"},
		{Key: "enter", Desc: "details"},
		{Key: "d", Desc: "delete"},
		{Key: "/", Desc: "filter"},
	}
	if m.app != nil && m.app.SyncEnabled() {
		bindings = append(bindings, theme.HelpBinding{Key: "S", Desc: "sync"})
	}
	bindings = append(bindings, theme.HelpBinding{Key: "q", Desc: "quit"})
	if !m.isSplit() {
		bindings[1].Desc = "view"
	}
	return m.theme.HelpBar(bindings, m.width)
}

func clampInt(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}
