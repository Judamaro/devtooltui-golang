// Package frame draws the boxes that group the TUI sections: a square
// border with the title inside its top edge, heavy when it has the focus.
//
//	┌Input──────┐
//	│  1 {"a":1}│
//	└───────────┘
package frame

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Styles are defined by tui/theme.go.
type Styles struct {
	Border, BorderFocused lipgloss.Style // the lines
	Title, TitleFocused   lipgloss.Style // the title in the top edge
}

// Box draws body inside a w×h box (border included). The title is cut with
// "…" when it does not fit; body lines are cut at w-2 columns (ANSI aware)
// and padded, and extra lines are dropped, so the box is always exactly
// w×h. Below 2×2 there is no room for a border and it returns body as is.
func Box(title, body string, w, h int, focused bool, s Styles) string {
	return BoxFooter(title, "", body, w, h, focused, s)
}

// BoxFooter is Box with footer inside the bottom edge, cut with "…" like the
// title. It brings its own style.
func BoxFooter(title, footer, body string, w, h int, focused bool, s Styles) string {
	if w < 2 || h < 2 {
		return body
	}
	border, titleStyle, line := s.Border, s.Title, lipgloss.NormalBorder()
	if focused { // heavy lines: the focus must also show without colours
		border, titleStyle, line = s.BorderFocused, s.TitleFocused, lipgloss.ThickBorder()
	}
	inner := w - 2

	top := border.Render(line.TopLeft)
	t := ansi.Truncate(title, inner, "…")
	if t != "" {
		top += titleStyle.Render(t)
	}
	top += border.Render(strings.Repeat(line.Top, inner-ansi.StringWidth(t)) + line.TopRight)

	lines := strings.Split(body, "\n")
	side := border.Render(line.Left)
	rows := make([]string, 0, h)
	rows = append(rows, top)
	for i := range h - 2 {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], inner, "")
		}
		if pad := inner - ansi.StringWidth(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		rows = append(rows, side+line+side)
	}
	f := ansi.Truncate(footer, inner, "…")
	rows = append(rows, border.Render(line.BottomLeft)+f+border.Render(strings.Repeat(line.Bottom, inner-ansi.StringWidth(f))+line.BottomRight))
	return strings.Join(rows, "\n")
}
