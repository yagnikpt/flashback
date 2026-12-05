package apikeyinput

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

type Model struct {
	theme  theme.Theme
	input  textinput.Model
	Output string
}

func NewModel() Model {
	t := theme.DefaultTheme(true)
	input := textinput.New()
	input.SetWidth(50)
	input.Placeholder = "Enter your Gemini API key"
	input.EchoMode = textinput.EchoPassword
	input.Prompt = "┃ "
	input.Focus()

	return Model{
		theme:  t,
		input:  input,
		Output: "",
	}
}

func (m Model) Init() tea.Cmd {
	return textinput.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "enter":
			if strings.TrimSpace(m.input.Value()) != "" {
				m.Output = strings.TrimSpace(m.input.Value())
				return m, tea.Quit
			}
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)

	return m, cmd
}

func (m Model) View() tea.View {
	title := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("flashback")
	link := lipgloss.NewStyle().Foreground(m.theme.Link).Underline(true).Render("https://aistudio.google.com/api-keys")
	hint := m.theme.MutedStyle().Render("enter save  •  esc cancel")

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		m.theme.Divider(56),
		"",
		m.input.View(),
		"",
		m.theme.MutedStyle().Render("Get a key: ")+link,
		hint,
	)

	return tea.NewView("\n" + lipgloss.NewStyle().Padding(0, 2).Render(content) + "\n")
}
