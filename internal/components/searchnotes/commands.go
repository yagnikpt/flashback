package searchnotes

import (
	"context"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/yagnikpt/flashback/internal/models"
	"golang.org/x/term"
)

type searchResultsMsg struct {
	notes []models.FlashbackWithMetadata
	err   error
}
type relayChooseMsg models.FlashbackWithMetadata
type dimensionsMsg struct {
	width  int
	height int
}

func searchNotesCmd(m Model, query string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		embeddings, err := m.app.GenerateEmbeddingForNote(ctx, query, "RETRIEVAL_QUERY")
		if err != nil {
			return searchResultsMsg{err: err}
		}
		flashbacks, err := m.app.RetrieveNotesBySimilarity(ctx, embeddings)
		if err != nil {
			return searchResultsMsg{err: err}
		}
		return searchResultsMsg{notes: flashbacks}
	}
}

func relayChooseCmd(note models.FlashbackWithMetadata) tea.Cmd {
	return func() tea.Msg {
		return relayChooseMsg(note)
	}
}

func getDimensionsCmd() tea.Cmd {
	return func() tea.Msg {
		width, height, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || width <= 0 || height <= 0 {
			return dimensionsMsg{width: 80, height: 24}
		}
		return dimensionsMsg{
			width:  width,
			height: height,
		}
	}
}
