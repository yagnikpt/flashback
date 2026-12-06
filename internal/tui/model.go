package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/components/insertnote"
	"github.com/yagnikpt/flashback/internal/components/notelist"
	"github.com/yagnikpt/flashback/internal/components/searchnotes"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

const headerHeight = 2

type syncState int

const (
	syncIdle syncState = iota
	syncSyncing
	syncSynced
	syncOffline
)

type syncResultMsg struct {
	pulled bool
	err    error
}

type Model struct {
	app         *app.App
	theme       theme.Theme
	active      Screen
	width       int
	height      int
	syncState   syncState
	notelist    notelist.Model
	insertnote  insertnote.Model
	searchnotes searchnotes.Model
}

type Screen int

const (
	screenListNotes Screen = iota
	screenInsertNote
	screenSearchNotes
)

func NewModel(app *app.App) Model {
	t := theme.DefaultTheme(true)
	initialSync := syncIdle
	if app != nil && app.AutoSyncEnabled() {
		initialSync = syncSyncing
	}
	return Model{
		app:         app,
		theme:       t,
		active:      screenListNotes,
		width:       80,
		height:      24,
		syncState:   initialSync,
		notelist:    notelist.NewModel(app),
		insertnote:  insertnote.NewModel(app),
		searchnotes: searchnotes.NewModel(app),
	}
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.notelist.Init(),
		tea.RequestBackgroundColor,
		tea.RequestForegroundColor,
		tea.Raw("\x1b]4;4;?\x07\x1b]4;6;?\x07"),
	}
	if m.app != nil && m.app.AutoSyncEnabled() {
		cmds = append(cmds, autoPullCmd(m.app))
	}
	return tea.Batch(cmds...)
}

func autoPullCmd(a *app.App) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		pulled, err := a.AutoPull(ctx)
		return syncResultMsg{pulled: pulled, err: err}
	}
}

func manualSyncCmd(a *app.App) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		res, err := a.Sync(ctx)
		return syncResultMsg{pulled: res.PulledChanges, err: err}
	}
}

func (m *Model) syncChildThemes() {
	m.notelist.SetTheme(m.theme)
	m.insertnote.SetTheme(m.theme)
	m.searchnotes.SetTheme(m.theme)
}

func (m Model) isActiveCapturingInput() bool {
	switch m.active {
	case screenListNotes:
		return m.notelist.IsCapturingInput()
	case screenInsertNote:
		return m.insertnote.IsCapturingInput()
	case screenSearchNotes:
		return m.searchnotes.IsCapturingInput()
	default:
		return false
	}
}

func (m *Model) switchScreen(target Screen) tea.Cmd {
	m.active = target
	switch m.active {
	case screenListNotes:
		m.notelist.ResetView()
		return m.notelist.Init()
	case screenInsertNote:
		m.insertnote.ResetView()
		return m.insertnote.Init()
	case screenSearchNotes:
		m.searchnotes.ResetView()
		return m.searchnotes.Init()
	}
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.theme.TermBg = msg.Color
		m.theme.RecomputeContrast()
		m.syncChildThemes()
		return m, nil

	case tea.ForegroundColorMsg:
		m.theme.TermFg = msg.Color
		m.theme.RecomputeContrast()
		m.syncChildThemes()
		return m, nil

	case uv.UnknownOscEvent:
		if idx, col, ok := theme.ParseOSC4Reply(string(msg)); ok {
			switch idx {
			case 4:
				m.theme.AccentRGB = col
			case 6:
				m.theme.LinkRGB = col
			}
			m.theme.RecomputeContrast()
			m.syncChildThemes()
			return m, nil
		}

	case syncResultMsg:
		if msg.err != nil {
			m.syncState = syncOffline
			return m, nil
		}
		m.syncState = syncSynced
		if msg.pulled {
			return m, m.notelist.RefreshCmd()
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		childMsg := tea.WindowSizeMsg{
			Width:  msg.Width,
			Height: max(msg.Height-headerHeight, 10),
		}
		newNL, c1 := m.notelist.Update(childMsg)
		m.notelist = newNL.(notelist.Model)
		newIN, c2 := m.insertnote.Update(childMsg)
		m.insertnote = newIN.(insertnote.Model)
		newSN, c3 := m.searchnotes.Update(childMsg)
		m.searchnotes = newSN.(searchnotes.Model)
		return m, tea.Batch(c1, c2, c3)

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "tab":
			return m, m.switchScreen((m.active + 1) % 3)
		case "shift+tab":
			return m, m.switchScreen(((m.active-1)%3 + 3) % 3)
		case "1":
			if !m.isActiveCapturingInput() {
				return m, m.switchScreen(screenListNotes)
			}
		case "2":
			if !m.isActiveCapturingInput() {
				return m, m.switchScreen(screenInsertNote)
			}
		case "3":
			if !m.isActiveCapturingInput() {
				return m, m.switchScreen(screenSearchNotes)
			}
		case "S":
			if m.app != nil && m.app.SyncEnabled() && m.active == screenListNotes && !m.isActiveCapturingInput() && !m.notelist.IsViewingDetail() {
				m.syncState = syncSyncing
				return m, manualSyncCmd(m.app)
			}
		}
	}

	switch m.active {
	case screenListNotes:
		newNotelist, cmd := m.notelist.Update(msg)
		m.notelist = newNotelist.(notelist.Model)
		cmds = append(cmds, cmd)
	case screenInsertNote:
		newInsertnote, cmd := m.insertnote.Update(msg)
		m.insertnote = newInsertnote.(insertnote.Model)
		cmds = append(cmds, cmd)
	case screenSearchNotes:
		newSearchnotes, cmd := m.searchnotes.Update(msg)
		m.searchnotes = newSearchnotes.(searchnotes.Model)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m Model) renderHeader() string {
	w := max(m.width, 40)

	brand := lipgloss.NewStyle().
		Foreground(m.theme.Accent).
		Bold(true).
		Render("flashback")

	tabNames := []string{"Manage Notes", "Add Note", "Search Notes"}
	var tabs []string
	for i, label := range tabNames {
		if Screen(i) == m.active {
			tabs = append(tabs, m.theme.PillStyle(m.theme.Accent, m.theme.AccentFg).Render(label))
		} else {
			tabs = append(tabs, lipgloss.NewStyle().
				Foreground(m.theme.Text).
				Padding(0, 1).
				Render(label))
		}
	}

	headerRow := " " + brand + "  " + strings.Join(tabs, " ")
	if badge := m.renderSyncBadge(); badge != "" {
		pad := w - lipgloss.Width(headerRow) - lipgloss.Width(badge) - 1
		if pad >= 2 {
			headerRow += strings.Repeat(" ", pad) + badge
		}
	}
	divider := " " + m.theme.Divider(max(w-2, 20))
	return headerRow + "\n" + divider
}

func (m Model) renderSyncBadge() string {
	if m.app == nil || !m.app.SyncEnabled() {
		return ""
	}
	switch m.syncState {
	case syncSyncing:
		return lipgloss.NewStyle().Foreground(m.theme.Warning).Render("● syncing…")
	case syncSynced:
		return lipgloss.NewStyle().Foreground(m.theme.Success).Render("● synced")
	case syncOffline:
		return lipgloss.NewStyle().Foreground(m.theme.Warning).Render("○ offline")
	default:
		return m.theme.MutedStyle().Render("○ sync")
	}
}

func (m Model) View() tea.View {
	var body string
	switch m.active {
	case screenListNotes:
		body = m.notelist.View().Content
	case screenInsertNote:
		body = m.insertnote.View().Content
	case screenSearchNotes:
		body = m.searchnotes.View().Content
	}

	v := tea.NewView(m.renderHeader() + "\n" + body)
	v.AltScreen = true
	v.WindowTitle = "flashback"
	return v
}
