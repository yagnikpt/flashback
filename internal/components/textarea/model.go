package textarea

import (
	"image/color"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	defaultHeight    = 5
	defaultCharLimit = 0
)

type (
	errMsg error
)

type Model struct {
	textarea     textarea.Model
	err          errMsg
	OutputChan   chan string
	managedWidth bool
}

func (m Model) Init() tea.Cmd {
	if m.managedWidth {
		return textarea.Blink
	}
	return tea.Batch(textarea.Blink, setWidthCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case setWidthMsg:
		if !m.managedWidth {
			width := int(msg)
			m.textarea.SetWidth(max(width-2, 20))
		}

	case tea.WindowSizeMsg:
		if !m.managedWidth {
			m.textarea.SetWidth(max(msg.Width-2, 20))
		}

	case errMsg:
		m.err = msg
		return m, nil
	}

	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	return m, cmd
}

func (m Model) View() tea.View {
	return tea.NewView(m.textarea.View())
}

func (m Model) Value() string {
	return m.textarea.Value()
}

func (m *Model) SetValue(value string) {
	m.textarea.SetValue(value)
}

func (m *Model) Blur() {
	m.textarea.Blur()
}

func (m *Model) Focus() {
	m.textarea.Focus()
}

func (m *Model) SetPlaceholder(str string) {
	m.textarea.Placeholder = str
}

func (m *Model) SetHeight(height int) {
	m.textarea.SetHeight(height)
}

func (m *Model) SetWidth(width int) {
	m.managedWidth = true
	m.textarea.SetWidth(max(width, 16))
}

func (m *Model) SetPrompt(prompt string) {
	m.textarea.Prompt = prompt
}

// SetSinglePrompt displays prompt on the first line only and pads subsequent lines with spaces.
func (m *Model) SetSinglePrompt(prompt string) {
	w := lipgloss.Width(prompt)
	m.textarea.SetPromptFunc(w, func(info textarea.PromptInfo) string {
		if info.LineNumber == 0 {
			return prompt
		}
		return ""
	})
}

func (m *Model) SetPromptColors(focused, blurred color.Color) {
	styles := m.textarea.Styles()
	styles.Focused.Prompt = lipgloss.NewStyle().Foreground(focused)
	styles.Blurred.Prompt = lipgloss.NewStyle().Foreground(blurred)
	styles.Focused.CursorLine = lipgloss.NewStyle()
	m.textarea.SetStyles(styles)
}

func (m Model) Focused() bool {
	return m.textarea.Focused()
}

func NewModel() Model {
	model := textarea.New()
	model.KeyMap.InsertNewline = key.NewBinding(
		key.WithKeys("shift+enter"),
		key.WithHelp("shift+enter", "newline"),
	)
	model.Placeholder = "Enter the note..."

	model.Focus()

	model.Prompt = "┃ "
	model.CharLimit = defaultCharLimit

	styles := model.Styles()
	styles.Focused.Prompt = lipgloss.NewStyle().Foreground(lipgloss.Blue)
	styles.Blurred.Prompt = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	styles.Focused.CursorLine = lipgloss.NewStyle()
	model.SetStyles(styles)

	model.SetHeight(defaultHeight)

	model.ShowLineNumbers = false

	return Model{
		textarea:   model,
		err:        nil,
		OutputChan: make(chan string),
	}
}
