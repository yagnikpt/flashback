package theme

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Theme holds terminal ANSI color tokens and dynamically computed contrast colors.
type Theme struct {
	Accent      color.Color
	AccentFg    color.Color
	AccentRGB   color.Color
	Link        color.Color
	LinkFg      color.Color
	LinkRGB     color.Color
	Success     color.Color
	Warning     color.Color
	Danger      color.Color
	Text        color.Color
	Border      color.Color
	BorderFocus color.Color
	TermBg      color.Color
	TermFg      color.Color
}

// DefaultTheme builds a theme using standard terminal ANSI color tokens.
func DefaultTheme(_ bool) Theme {
	return Theme{
		Accent:      lipgloss.Blue,
		Link:        lipgloss.Cyan,
		Success:     lipgloss.Green,
		Warning:     lipgloss.Yellow,
		Danger:      lipgloss.Red,
		Text:        lipgloss.NoColor{},
		Border:      lipgloss.BrightBlack,
		BorderFocus: lipgloss.Blue,
	}
}

// RecomputeContrast calculates high-contrast foregrounds for Accent and Link
// backgrounds from the terminal's reported RGB colors.
func (t *Theme) RecomputeContrast() {
	if t.AccentRGB != nil {
		t.AccentFg = BestContrastColor(t.AccentRGB, t.TermBg, t.TermFg)
	}
	if t.LinkRGB != nil {
		t.LinkFg = BestContrastColor(t.LinkRGB, t.TermBg, t.TermFg)
	}
}

// PillStyle renders a high-contrast filled pill using the computed foreground
// when available, or terminal reverse video (swapping bgToken and terminal bg) otherwise.
func (t Theme) PillStyle(bgToken, fgColor color.Color) lipgloss.Style {
	s := lipgloss.NewStyle().Bold(true).Padding(0, 1)
	if fgColor != nil {
		return s.Background(bgToken).Foreground(fgColor)
	}
	return s.Foreground(bgToken).Reverse(true)
}

// MutedStyle returns a secondary text style derived from the terminal foreground.
func (t Theme) MutedStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Text).Faint(true)
}

// TypeBadge renders a compact inline label indicating link or text note.
func (t Theme) TypeBadge(noteType string, content string) string {
	isLink := noteType == "link" || noteType == "url" ||
		strings.HasPrefix(content, "http://") || strings.HasPrefix(content, "https://")
	if isLink {
		return t.PillStyle(t.Link, t.LinkFg).Render("LINK")
	}
	return t.PillStyle(t.Accent, t.AccentFg).Render("NOTE")
}

// HelpBinding represents a single key-description pair in the footer help bar.
type HelpBinding struct {
	Key  string
	Desc string
}

// HelpBar renders a single-line keybinding footer aligned to width.
func (t Theme) HelpBar(bindings []HelpBinding, width int) string {
	keyStyle := lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	descStyle := t.MutedStyle()
	sepStyle := t.MutedStyle()

	parts := make([]string, 0, len(bindings))
	for _, b := range bindings {
		parts = append(parts, keyStyle.Render(b.Key)+" "+descStyle.Render(b.Desc))
	}

	sep := sepStyle.Render("  •  ")
	var line strings.Builder
	maxW := max(width-2, 20)
	for i, p := range parts {
		candidate := p
		if i > 0 {
			candidate = sep + p
		}
		if lipgloss.Width(line.String()+candidate) > maxW {
			break
		}
		line.WriteString(candidate)
	}

	return lipgloss.NewStyle().
		Padding(0, 1).
		Width(width).
		Render(line.String())
}

// Divider renders a subtle horizontal rule of the requested width.
func (t Theme) Divider(width int) string {
	if width <= 0 {
		return ""
	}
	return lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("─", width))
}

// AccentDivider renders a horizontal rule colored by focus state.
func (t Theme) AccentDivider(width int, focused bool) string {
	if width <= 0 {
		return ""
	}
	c := t.Border
	if focused {
		c = t.BorderFocus
	}
	return lipgloss.NewStyle().Foreground(c).Render(strings.Repeat("─", width))
}

// VerticalDivider renders a 3-column hairline separator (" │ ") of the given height.
func (t Theme) VerticalDivider(height int) string {
	if height <= 0 {
		return ""
	}
	col := " " + lipgloss.NewStyle().Foreground(t.Border).Render("│") + " "
	lines := make([]string, height)
	for i := range lines {
		lines[i] = col
	}
	return strings.Join(lines, "\n")
}

// Truncate trims text to fit within maxWidth cells, appending "…" if truncated.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)+"…") > maxWidth {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}
