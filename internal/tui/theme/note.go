package theme

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"
	"github.com/yagnikpt/flashback/internal/models"
)

var ignoredMetadataKeys = map[string]bool{
	"image_main": true,
}

// ParseTags parses a metadata tags value into a slice of tag strings.
func ParseTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err == nil {
		return cleanTags(tags)
	}
	jsonValue := strings.ReplaceAll(raw, `'`, `"`)
	if err := json.Unmarshal([]byte(jsonValue), &tags); err == nil {
		return cleanTags(tags)
	}
	parts := strings.Split(raw, ",")
	return cleanTags(parts)
}

func cleanTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// FormatTimestamp returns relative and local formatted timestamps for a note.
func FormatTimestamp(raw string) (relative string, exact string) {
	if raw == "" {
		return "", ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04:05", raw)
		if err != nil {
			return raw, ""
		}
	}
	return humanize.Time(t), t.Local().Format("Jan 02, 2006 · 15:04")
}

// IsLinkNote returns true if the note represents a URL/link.
func IsLinkNote(note models.FlashbackWithMetadata) bool {
	return note.Type == "link" || note.Type == "url" ||
		strings.HasPrefix(note.Content, "http://") ||
		strings.HasPrefix(note.Content, "https://")
}

// RenderTagChips renders wrapped #tag labels using terminal theme tokens.
func (t Theme) RenderTagChips(tags []string, maxWidth int) string {
	if len(tags) == 0 {
		return ""
	}
	tagStyle := lipgloss.NewStyle().Foreground(t.Link)

	maxW := max(maxWidth, 16)
	var lines []string
	var currentLine string

	for _, tag := range tags {
		chip := tagStyle.Render("#" + tag)
		if currentLine == "" {
			currentLine = chip
			continue
		}
		candidate := currentLine + "  " + chip
		if lipgloss.Width(candidate) > maxW {
			lines = append(lines, currentLine)
			currentLine = chip
		} else {
			currentLine = candidate
		}
	}
	if currentLine != "" {
		lines = append(lines, currentLine)
	}
	return strings.Join(lines, "\n")
}

// RenderNoteDetail formats a note with structured sections, tags, and callouts.
func (t Theme) RenderNoteDetail(note models.FlashbackWithMetadata, width int) string {
	w := max(width, 28)
	muted := t.MutedStyle()
	var b strings.Builder

	// Top metadata row: badge + relative time + ID
	badge := t.TypeBadge(note.Type, note.Content)
	relTime, exactTime := FormatTimestamp(note.CreatedAt)

	timeStr := ""
	if relTime != "" {
		timeText := relTime
		if exactTime != "" && w >= 54 {
			timeText += " (" + exactTime + ")"
		}
		timeStr = muted.Render("  " + timeText)
	}

	leftMeta := badge + timeStr
	idStr := muted.Render("ID " + note.ID)
	gap := w - lipgloss.Width(leftMeta) - lipgloss.Width(idStr)
	if gap >= 2 {
		b.WriteString(leftMeta + strings.Repeat(" ", gap) + idStr)
	} else {
		b.WriteString(leftMeta)
		if note.ID != "" {
			b.WriteString("\n" + idStr)
		}
	}

	b.WriteString("\n\n")

	// Primary Content
	contentStyle := lipgloss.NewStyle().Foreground(t.Text).Bold(true)
	if IsLinkNote(note) {
		contentStyle = lipgloss.NewStyle().Foreground(t.Link).Underline(true)
	}
	wrappedContent := lipgloss.Wrap(strings.TrimSpace(note.Content), w, " ")
	b.WriteString(contentStyle.Render(wrappedContent))

	// TL;DR Callout
	if tldr := strings.TrimSpace(note.Metadata["tldr"]); tldr != "" {
		b.WriteString("\n\n")
		label := lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("TL;DR")
		callout := lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(t.Accent).
			PaddingLeft(1).
			Foreground(t.Text).
			Render(label + "\n" + lipgloss.Wrap(tldr, max(w-3, 18), " "))
		b.WriteString(callout)
	}

	// Description
	if desc := strings.TrimSpace(note.Metadata["description"]); desc != "" {
		b.WriteString("\n\n")
		label := muted.Bold(true).Render("DESCRIPTION")
		body := lipgloss.NewStyle().Foreground(t.Text).Render(lipgloss.Wrap(desc, w, " "))
		b.WriteString(label + "\n" + body)
	}

	// Tags
	if tags := ParseTags(note.Metadata["tags"]); len(tags) > 0 {
		b.WriteString("\n\n")
		label := muted.Bold(true).Render("TAGS")
		b.WriteString(label + "\n" + t.RenderTagChips(tags, w))
	}

	// Remaining metadata keys (sorted for deterministic display)
	var extraKeys []string
	for k, v := range note.Metadata {
		if ignoredMetadataKeys[k] || k == "tldr" || k == "description" || k == "tags" || strings.TrimSpace(v) == "" {
			continue
		}
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	if len(extraKeys) > 0 {
		b.WriteString("\n\n")
		b.WriteString(muted.Bold(true).Render("METADATA"))
		for _, k := range extraKeys {
			val := strings.TrimSpace(note.Metadata[k])
			keyLabel := muted.Bold(true).Render(k + ": ")
			if k == "image" {
				avail := max(w-lipgloss.Width(k)-2, 16)
				val = Truncate(val, avail)
				b.WriteString("\n" + keyLabel + muted.Render(val))
				continue
			}
			wrappedVal := lipgloss.Wrap(val, max(w-len(k)-2, 16), " ")
			b.WriteString("\n" + keyLabel + lipgloss.NewStyle().Foreground(t.Text).Render(wrappedVal))
		}
	}

	return b.String()
}

// RenderNoteListRow draws a compact two-line row for a note inside a list.
func (t Theme) RenderNoteListRow(w io.Writer, width int, note models.FlashbackWithMetadata, selected bool) {
	innerW := max(width, 16)
	muted := t.MutedStyle()

	indicator := "  "
	titleStyle := lipgloss.NewStyle().Foreground(t.Text)
	if selected {
		indicator = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("┃ ")
		titleStyle = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	}

	contentW := max(innerW-2, 10)
	title := Truncate(note.Content, contentW)
	line1 := indicator + titleStyle.Render(title)

	var kindText string
	if IsLinkNote(note) {
		kindText = lipgloss.NewStyle().Foreground(t.Link).Render("LINK")
	} else {
		kindText = lipgloss.NewStyle().Foreground(t.Accent).Render("NOTE")
	}

	relTime, _ := FormatTimestamp(note.CreatedAt)
	metaParts := []string{kindText}
	if relTime != "" {
		metaParts = append(metaParts, muted.Render(relTime))
	}

	tags := ParseTags(note.Metadata["tags"])
	if len(tags) > 0 {
		tagPreview := "#" + tags[0]
		if len(tags) > 1 {
			tagPreview += fmt.Sprintf(" +%d", len(tags)-1)
		}
		metaParts = append(metaParts, muted.Render(tagPreview))
	}

	metaLine := strings.Join(metaParts, muted.Render(" · "))
	if lipgloss.Width(metaLine) > contentW {
		metaLine = kindText
		if relTime != "" {
			metaLine += muted.Render(" · ") +
				muted.Render(Truncate(relTime, max(contentW-7, 6)))
		}
	}

	line2 := indicator + metaLine
	fmt.Fprintf(w, "%s\n%s", line1, line2)
}
