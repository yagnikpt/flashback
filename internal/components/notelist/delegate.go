package notelist

import (
	"io"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/yagnikpt/flashback/internal/tui/theme"
)

type noteDelegate struct {
	keys  *delegateKeyMap
	theme theme.Theme
}

func newDelegate(keys *delegateKeyMap, t theme.Theme) *noteDelegate {
	return &noteDelegate{
		keys:  keys,
		theme: t,
	}
}

func (d *noteDelegate) Height() int  { return 2 }
func (d *noteDelegate) Spacing() int { return 1 }

func (d *noteDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd {
	selected, ok := m.SelectedItem().(item)
	if !ok {
		return nil
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, d.keys.choose):
			return relayChooseCmd(selected.note.ID)
		case key.Matches(msg, d.keys.remove):
			return relayDeleteCmd(selected.note.ID)
		}
	}
	return nil
}

func (d *noteDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	it, ok := listItem.(item)
	if !ok {
		return
	}
	selected := index == m.Index()
	d.theme.RenderNoteListRow(w, m.Width(), it.note, selected)
}

type delegateKeyMap struct {
	choose key.Binding
	remove key.Binding
}

func (d delegateKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{
		d.choose,
		d.remove,
	}
}

func (d delegateKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{
			d.choose,
			d.remove,
		},
	}
}

func newDelegateKeyMap() *delegateKeyMap {
	return &delegateKeyMap{
		choose: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "view"),
		),
		remove: key.NewBinding(
			key.WithKeys("d", "backspace"),
			key.WithHelp("d", "delete"),
		),
	}
}
