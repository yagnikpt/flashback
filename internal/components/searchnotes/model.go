package searchnotes

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/components/spinner"
	"github.com/yagnikpt/flashback/internal/components/textarea"
	"github.com/yagnikpt/flashback/internal/models"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

const splitMinWidth = 96

type Model struct {
	app           *app.App
	theme         theme.Theme
	delegate      *searchDelegate
	textarea      textarea.Model
	spinner       spinner.Model
	list          list.Model
	viewport      viewport.Model
	width         int
	height        int
	showFeedback  bool
	errorMsg      string
	isLoading     bool
	showingNote   bool
	detailFocused bool
	activeNote    models.FlashbackWithMetadata
	previewNoteID string
	lastQuery     string
}

type item struct {
	desc string
	full models.FlashbackWithMetadata
}

func (i item) Title() string       { return i.full.Content }
func (i item) Description() string { return i.desc }
func (i item) FilterValue() string { return i.full.Content }

func NewModel(app *app.App) Model {
	t := theme.DefaultTheme(true)
	ta := textarea.NewModel()
	ta.SetHeight(1)
	ta.SetPlaceholder("Search notes...")
	ta.SetSinglePrompt("⌕ ")
	ta.SetPromptColors(t.Accent, t.Border)

	s := spinner.NewModel(nil)
	s.SetDisplayText("Searching...")

	items := make([]list.Item, 0)
	d := newDelegate(newDelegateKeyMap(), t)
	l := list.New(items, d, 0, 0)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(false)
	l.DisableQuitKeybindings()
	l.Styles.NoItems = lipgloss.NewStyle().Transform(func(string) string { return "" })

	vp := viewport.New()
	vp.SoftWrap = true

	m := Model{
		app:          app,
		theme:        t,
		delegate:     d,
		textarea:     ta,
		spinner:      s,
		list:         l,
		viewport:     vp,
		width:        80,
		height:       24,
		showFeedback: false,
		isLoading:    false,
		showingNote:  false,
		activeNote:   models.FlashbackWithMetadata{},
	}
	m.applyLayoutSizes()
	return m
}

func (m *Model) ResetView() {
	m.showFeedback = false
	m.errorMsg = ""
	m.isLoading = false
	m.activeNote = models.FlashbackWithMetadata{}
	m.showingNote = false
	m.detailFocused = false
	m.previewNoteID = ""
	m.textarea.Focus()
}

// SetTheme updates the active color theme.
func (m *Model) SetTheme(t theme.Theme) {
	m.theme = t
	if m.delegate != nil {
		m.delegate.theme = t
	}
	m.textarea.SetPromptColors(t.Accent, t.Border)
	m.syncDetailViewport(true)
}

// IsCapturingInput reports whether the search input is actively focused for typing.
func (m Model) IsCapturingInput() bool {
	return !m.isLoading && m.textarea.Focused()
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.textarea.Init(), m.spinner.Init(), getDimensionsCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case searchResultsMsg:
		m.isLoading = false
		if msg.err != nil {
			m.errorMsg = msg.err.Error()
			m.showFeedback = false
			m.textarea.Focus()
			break
		}
		m.errorMsg = ""
		notes := msg.notes
		items := make([]list.Item, len(notes))
		for i := range items {
			parsedTime, _ := time.Parse(time.RFC3339, notes[i].CreatedAt)
			items[i] = item{
				full: notes[i],
				desc: humanize.Time(parsedTime),
			}
		}
		m.list.SetItems(items)
		m.showFeedback = true
		m.detailFocused = false
		m.showingNote = false
		if len(notes) > 0 {
			m.textarea.Blur()
		} else {
			m.textarea.Focus()
		}
		m.syncDetailViewport(true)

	case relayChooseMsg:
		note := models.FlashbackWithMetadata(msg)
		m.activeNote = note
		if m.isSplit() {
			m.detailFocused = true
		} else {
			m.showingNote = true
		}
		m.syncDetailViewport(true)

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
		if m.showingNote || (m.isSplit() && m.detailFocused) {
			switch msg.String() {
			case "esc":
				m.showingNote = false
				m.detailFocused = false
				return m, nil
			case "q":
				return m, tea.Quit
			}
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "esc":
			if !m.textarea.Focused() {
				m.textarea.Focus()
				return m, nil
			}
			if m.showFeedback || m.errorMsg != "" {
				m.showFeedback = false
				m.errorMsg = ""
				m.textarea.SetValue("")
				return m, nil
			}
		case "/":
			if !m.textarea.Focused() {
				m.textarea.Focus()
				return m, nil
			}
		case "q":
			if !m.textarea.Focused() {
				return m, tea.Quit
			}
		case "enter":
			if m.isLoading {
				return m, nil
			}
			query := strings.TrimSpace(m.textarea.Value())
			if m.textarea.Focused() && query != "" {
				m.lastQuery = query
				m.showFeedback = false
				m.errorMsg = ""
				m.isLoading = true
				cmds = append(cmds, searchNotesCmd(m, query))
				cmds = append(cmds, m.spinner.Init())
				return m, tea.Batch(cmds...)
			}
		}
	}

	if m.isLoading {
		newSpinner, cmd := m.spinner.Update(msg)
		m.spinner = newSpinner.(spinner.Model)
		cmds = append(cmds, cmd)
		return m, tea.Batch(cmds...)
	}

	if m.textarea.Focused() {
		newTextarea, cmd := m.textarea.Update(msg)
		m.textarea = newTextarea.(textarea.Model)
		cmds = append(cmds, cmd)
	} else if m.showFeedback {
		m.list, cmd = m.list.Update(msg)
		cmds = append(cmds, cmd)
		m.syncDetailViewport(false)
	}

	return m, tea.Batch(cmds...)
}

func (m Model) isSplit() bool {
	return m.width >= splitMinWidth
}

func (m Model) layoutDimensions() (searchW, leftW, rightW, bodyH int) {
	w := max(m.width, 40)
	h := max(m.height, 12)
	searchW = max(w-2, 28)
	// Search bar = 1 input + 1 divider + 1 blank line = 3 lines; footer = 1 line; bodyH + 4 == h
	bodyH = max(h-4, 6)

	if m.isSplit() {
		leftW = clampInt(w*38/100, 32, 48)
		rightW = max(w-leftW-5, 28)
	} else {
		leftW = searchW
		rightW = searchW
	}
	return searchW, leftW, rightW, bodyH
}

func (m *Model) applyLayoutSizes() {
	searchW, leftW, rightW, bodyH := m.layoutDimensions()
	m.textarea.SetWidth(max(searchW, 20))
	m.spinner.SetWidth(max(searchW-4, 24))

	m.list.SetSize(max(leftW, 20), max(bodyH, 4))
	m.viewport.SetWidth(max(rightW, 20))
	m.viewport.SetHeight(max(bodyH, 4))
}

func (m *Model) syncDetailViewport(force bool) {
	var target models.FlashbackWithMetadata
	if m.showingNote && m.activeNote.ID != "" {
		target = m.activeNote
	} else if it, ok := m.list.SelectedItem().(item); ok {
		target = it.full
	}

	if target.ID == "" {
		if force || m.previewNoteID != "" {
			m.previewNoteID = ""
			m.viewport.SetContent("")
		}
		return
	}

	_, _, rightW, _ := m.layoutDimensions()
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
	w := max(m.width, 40)
	searchW, leftW, rightW, bodyH := m.layoutDimensions()
	outerPad := lipgloss.NewStyle().Padding(0, 1)

	searchInput := lipgloss.NewStyle().Width(searchW).Height(1).Render(m.textarea.View().Content)
	searchRule := m.theme.AccentDivider(searchW, m.textarea.Focused())

	var body string
	switch {
	case m.isLoading:
		loading := strings.TrimRight(m.spinner.View().Content, "\n")
		body = lipgloss.Place(searchW, bodyH, lipgloss.Center, lipgloss.Center, loading)

	case m.errorMsg != "":
		errText := lipgloss.NewStyle().Foreground(m.theme.Danger).Render("✕ " + m.errorMsg)
		body = lipgloss.Place(searchW, bodyH, lipgloss.Center, lipgloss.Center, errText)

	case !m.showFeedback:
		hint := m.theme.MutedStyle().Render("Type a query and press enter")
		body = lipgloss.Place(searchW, bodyH, lipgloss.Center, lipgloss.Center, hint)

	case len(m.list.Items()) == 0:
		msg := m.theme.MutedStyle().Render(
			fmt.Sprintf("No matches for %q", theme.Truncate(m.lastQuery, 36)),
		)
		body = lipgloss.Place(searchW, bodyH, lipgloss.Center, lipgloss.Center, msg)

	case m.isSplit():
		leftPane := m.renderResultsPane(leftW, bodyH, !m.textarea.Focused() && !m.detailFocused)
		sep := m.theme.VerticalDivider(bodyH)
		rightPane := m.renderDetailPane(rightW, bodyH, m.detailFocused)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, sep, rightPane)

	case m.showingNote:
		body = m.renderDetailPane(rightW, bodyH, true)

	default:
		body = m.renderResultsPane(leftW, bodyH, !m.textarea.Focused())
	}

	content := outerPad.Render(lipgloss.JoinVertical(lipgloss.Left, searchInput, searchRule, "", body))
	return tea.NewView(content + "\n" + m.renderFooter(w))
}

func (m Model) renderResultsPane(width, height int, _ bool) string {
	return lipgloss.NewStyle().Width(width).Height(height).Render(m.list.View())
}

func (m Model) renderDetailPane(width, height int, _ bool) string {
	var content string
	if m.previewNoteID == "" {
		empty := m.theme.MutedStyle().Render("No note selected")
		content = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, empty)
	} else {
		content = m.viewport.View()
	}

	return lipgloss.NewStyle().Width(width).Height(height).Render(content)
}

func (m Model) renderFooter(width int) string {
	if m.showingNote || (m.isSplit() && m.detailFocused) {
		return m.theme.HelpBar([]theme.HelpBinding{
			{Key: "↑/↓", Desc: "scroll"},
			{Key: "esc", Desc: "back"},
			{Key: "q", Desc: "quit"},
		}, width)
	}

	if m.textarea.Focused() {
		return m.theme.HelpBar([]theme.HelpBinding{
			{Key: "enter", Desc: "search"},
			{Key: "esc", Desc: "clear"},
			{Key: "ctrl+c", Desc: "quit"},
		}, width)
	}

	bindings := []theme.HelpBinding{
		{Key: "↑/↓", Desc: "navigate"},
		{Key: "enter", Desc: "details"},
		{Key: "/ or esc", Desc: "search"},
		{Key: "q", Desc: "quit"},
	}
	if !m.isSplit() {
		bindings[1].Desc = "view"
	}
	return m.theme.HelpBar(bindings, width)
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
