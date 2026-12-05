package searchnotes

import (
	"io"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

type searchDelegate struct {
	keys  *delegateKeyMap
	theme theme.Theme
}

func newDelegate(keys *delegateKeyMap, t theme.Theme) *searchDelegate {
	return &searchDelegate{
		keys:  keys,
		theme: t,
	}
}

func (d *searchDelegate) Height() int  { return 2 }
func (d *searchDelegate) Spacing() int { return 1 }

func (d *searchDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd {
	selected, ok := m.SelectedItem().(item)
	if !ok {
		return nil
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, d.keys.choose):
			return relayChooseCmd(selected.full)
		}
	}

	return nil
}

func (d *searchDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	it, ok := listItem.(item)
	if !ok {
		return
	}
	selected := index == m.Index()
	d.theme.RenderNoteListRow(w, m.Width(), it.full, selected)
}

type delegateKeyMap struct {
	choose key.Binding
	search key.Binding
}

func (d delegateKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{
		d.choose,
		d.search,
	}
}

func (d delegateKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{
			d.choose,
			d.search,
		},
	}
}

func newDelegateKeyMap() *delegateKeyMap {
	return &delegateKeyMap{
		choose: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "view"),
		),
		search: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "search"),
		),
	}
}
