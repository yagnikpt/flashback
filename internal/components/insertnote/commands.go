package insertnote

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/yagnikpt/flashback/internal/app"
	"github.com/yagnikpt/flashback/internal/contentloaders"
	"golang.org/x/term"
)

type heightMsg int
type addNoteMsg struct {
	success bool
	err     error
	syncErr error
}

func addNoteCmd(m Model, content string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()

		var metadata map[string]string
		var noteType string
		if strings.HasPrefix(content, "http") {
			m.statusChan <- "Fetching webpage content..."
			noteType = "link"
			pageContent, err := contentloaders.GetWebPage(ctx, content)
			if err != nil {
				return addNoteMsg{
					success: false,
					err:     err,
				}
			}
			pageContentWithUrl := fmt.Sprintf("URL: %s\n\n%s", content, pageContent)
			m.statusChan <- "Generating metadata for webpage..."
			metadata, err = m.app.GenerateMetadataForWebNote(ctx, pageContentWithUrl)
			if err != nil {
				return addNoteMsg{
					success: false,
					err:     err,
				}
			}
		} else {
			m.statusChan <- "Generating metadata for note..."
			_metadata, err := m.app.GenerateMetadataForSimpleNote(ctx, content)
			if err != nil {
				return addNoteMsg{
					success: false,
					err:     err,
				}
			}
			metadata = _metadata
			noteType = "text"
		}
		m.statusChan <- "Saving the note..."
		finalContent := app.BuildEmbeddingDocument(content, metadata)
		embeddings, err := m.app.GenerateEmbeddingForNote(ctx, finalContent, "RETRIEVAL_DOCUMENT")
		if err != nil {
			return addNoteMsg{
				success: false,
				err:     err,
			}
		}
		err = m.app.InsertNote(ctx, content, noteType, metadata, embeddings)
		if err != nil {
			return addNoteMsg{
				success: false,
				err:     err,
			}
		}
		var syncErr error
		if m.app.AutoSyncEnabled() {
			m.statusChan <- "Syncing to Turso..."
			syncErr = m.app.AutoPush(ctx)
		}
		return addNoteMsg{
			success: true,
			err:     nil,
			syncErr: syncErr,
		}
	}
}

func getHeightCmd() tea.Cmd {
	return func() tea.Msg {
		_, height, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || height <= 0 {
			return heightMsg(24)
		}
		return heightMsg(height)
	}
}
