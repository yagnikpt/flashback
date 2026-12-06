package insertnote

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/components/spinner"
	"github.com/yagnikpt/flashback/internal/components/textarea"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

type Model struct {
	app          *app.App
	theme        theme.Theme
	textarea     textarea.Model
	spinner      spinner.Model
	width        int
	height       int
	showFeedback bool
	isError      bool
	feedbackMsg  string
	isLoading    bool
	statusChan   chan string
}

func (m *Model) ResetView() {
	m.showFeedback = false
	m.isError = false
	m.isLoading = false
	m.feedbackMsg = ""
	m.textarea.Focus()
	m.syncPromptColor()
}

// SetTheme updates the active color theme.
func (m *Model) SetTheme(t theme.Theme) {
	m.theme = t
	m.textarea.SetPromptColors(t.Accent, t.Border)
}

// IsCapturingInput reports whether the composer textarea is actively accepting typing.
func (m Model) IsCapturingInput() bool {
	return !m.isLoading && m.textarea.Focused()
}

func NewModel(app *app.App) Model {
	t := theme.DefaultTheme(true)
	ta := textarea.NewModel()
	ta.SetPlaceholder("Write a note or paste a URL...")
	ta.SetPrompt("┃ ")
	ta.SetPromptColors(t.Accent, t.Border)

	statusChan := make(chan string)
	s := spinner.NewModel(statusChan)
	s.SetDisplayText("Creating the note...")

	m := Model{
		app:          app,
		theme:        t,
		textarea:     ta,
		spinner:      s,
		width:        80,
		height:       24,
		showFeedback: false,
		feedbackMsg:  "",
		isLoading:    false,
		statusChan:   statusChan,
	}
	m.applyLayoutSizes()
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.textarea.Init(), m.spinner.Init(), getHeightCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case addNoteMsg:
		res := addNoteMsg(msg)
		if !res.success {
			m.isError = true
			m.feedbackMsg = res.err.Error()
		} else if res.syncErr != nil {
			m.isError = false
			m.feedbackMsg = "Note saved locally (sync offline)."
		} else {
			m.isError = false
			m.feedbackMsg = "Note saved."
		}
		m.isLoading = false
		m.showFeedback = true
		m.textarea.Focus()
		m.syncPromptColor()

	case heightMsg:
		if m.height == 0 {
			m.height = int(msg)
			m.applyLayoutSizes()
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.applyLayoutSizes()

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			if !m.isLoading {
				m.textarea.SetValue("")
				m.showFeedback = false
				m.isError = false
				m.feedbackMsg = ""
				m.syncPromptColor()
			}
			return m, nil
		case "enter":
			if m.isLoading {
				return m, nil
			}
			m.showFeedback = false
			m.isError = false
			noteContent := strings.TrimSpace(m.textarea.Value())
			if noteContent != "" {
				m.isLoading = true
				cmds = append(cmds, addNoteCmd(m, noteContent))
				m.textarea.SetValue("")
				m.syncPromptColor()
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

	newTextarea, cmd := m.textarea.Update(msg)
	m.textarea = newTextarea.(textarea.Model)
	m.syncPromptColor()
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

func (m *Model) syncPromptColor() {
	if strings.HasPrefix(strings.TrimSpace(m.textarea.Value()), "http") {
		m.textarea.SetPromptColors(m.theme.Link, m.theme.Border)
	} else {
		m.textarea.SetPromptColors(m.theme.Accent, m.theme.Border)
	}
}

func (m *Model) applyLayoutSizes() {
	innerW := m.contentWidth()
	m.textarea.SetWidth(innerW)

	editorH := clampInt(m.height-6, 4, 18)
	m.textarea.SetHeight(editorH)
	m.spinner.SetWidth(innerW)
}

func (m Model) contentWidth() int {
	w := max(m.width, 40)
	return min(w-4, 90)
}

func (m Model) View() tea.View {
	w := max(m.width, 40)
	h := max(m.height, 10)
	innerW := m.contentWidth()

	var editorSection string
	if m.isLoading {
		editorSection = strings.TrimRight(m.spinner.View().Content, "\n")
	} else {
		editorSection = m.textarea.View().Content
	}

	parts := []string{editorSection}

	if m.showFeedback {
		var status string
		if m.isError {
			status = lipgloss.NewStyle().Foreground(m.theme.Danger).Render("✕ " + m.feedbackMsg)
		} else {
			status = lipgloss.NewStyle().Foreground(m.theme.Success).Render("✓ " + m.feedbackMsg)
		}
		parts = append(parts, "", status)
	}

	content := lipgloss.NewStyle().Width(innerW).Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
	bodyH := max(h-1, 6)
	placed := lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Top, "\n"+content)

	footer := m.theme.HelpBar([]theme.HelpBinding{
		{Key: "enter", Desc: "save"},
		{Key: "shift+enter", Desc: "newline"},
		{Key: "esc", Desc: "clear"},
		{Key: "ctrl+c", Desc: "quit"},
	}, w)

	return tea.NewView(placed + "\n" + footer)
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
