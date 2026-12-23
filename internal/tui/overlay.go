package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Judamaro/devtooltui-golang/internal/tui/palette"
)

// overlay is a box drawn over the screen (ADR 0005): the help, the command
// palette, the save prompt. The App keeps them in a stack; the top one
// receives every key, click and message the App does not handle itself,
// and a click outside it (Contains false) closes it. Overlays close by
// answering palette.ClosedMsg, which pops the top. A new overlay only
// implements this interface: App.Update does not change.
type overlay interface {
	Init() tea.Cmd
	Update(msg tea.Msg) tea.Cmd
	SetSize(w, h int)
	Overlay(base string) string // base with the overlay composed over it
	Contains(x, y int) bool
	Click(x, y int) tea.Cmd // a click inside the overlay
}

var (
	_ overlay = (*palette.Model)(nil)
	_ overlay = (*palette.Prompt)(nil)
	_ overlay = (*helpOverlay)(nil)
)

// pushOverlay opens o over the others.
func (a *App) pushOverlay(o overlay) tea.Cmd {
	o.SetSize(a.width, a.height)
	a.overlays = append(a.overlays, o)
	return o.Init()
}

// popOverlay closes the top overlay. The text waiting for the detection
// picker goes with the palette.
func (a *App) popOverlay() {
	n := len(a.overlays)
	if n == 0 {
		return
	}
	if _, ok := a.overlays[n-1].(*palette.Model); ok {
		a.pendingText = ""
	}
	a.overlays[n-1] = nil
	a.overlays = a.overlays[:n-1]
}

// topOverlay returns the open overlay on top, or nil.
func (a *App) topOverlay() overlay {
	if n := len(a.overlays); n > 0 {
		return a.overlays[n-1]
	}
	return nil
}

// topAs returns the top overlay when it is a T.
func topAs[T overlay](a *App) (T, bool) {
	t, ok := a.topOverlay().(T)
	return t, ok
}

// helpOverlay is the full help (?): the shortcuts in titled groups, as many
// side by side as fit. When it is taller than the screen ↑/↓ and the wheel
// scroll it; any other key or a click closes it.
type helpOverlay struct {
	app           *App // the theme and keymap may change while it is open
	width, height int
	offset        int // first visible line
}

const (
	helpGap    = 2 // columns between groups
	helpChrome = 6 // border, title, blank lines and the closing hint
)

func (h *helpOverlay) Init() tea.Cmd          { return nil }
func (h *helpOverlay) Contains(_, _ int) bool { return false }
func (h *helpOverlay) Click(_, _ int) tea.Cmd { return nil }

func (h *helpOverlay) SetSize(w, ht int) {
	h.width, h.height = w, ht
	h.scroll(0)
}

// rows is how many lines of shortcuts fit on screen.
func (h *helpOverlay) rows() int { return max(h.height-helpChrome, 1) }

func (h *helpOverlay) scroll(delta int) {
	h.offset = max(min(h.offset+delta, len(h.lines())-h.rows()), 0)
}

func (h *helpOverlay) Update(msg tea.Msg) tea.Cmd {
	if w, ok := msg.(tea.MouseWheelMsg); ok {
		switch w.Button {
		case tea.MouseWheelUp:
			h.scroll(-1)
		case tea.MouseWheelDown:
			h.scroll(1)
		}
		return nil
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	if len(h.lines()) > h.rows() {
		switch k.Code {
		case tea.KeyUp:
			h.scroll(-1)
			return nil
		case tea.KeyDown:
			h.scroll(1)
			return nil
		case tea.KeyPgUp:
			h.scroll(-h.rows())
			return nil
		case tea.KeyPgDown:
			h.scroll(h.rows())
			return nil
		}
	}
	return func() tea.Msg { return palette.ClosedMsg{} }
}

// lines lays the groups out in the most columns that fit the screen.
func (h *helpOverlay) lines() []string {
	t := h.app.theme
	var blocks []string
	for _, g := range h.app.keys.helpGroups() {
		if b := helpBlock(g, t); b != "" {
			blocks = append(blocks, b)
		}
	}
	avail := h.width - 4 // border and padding
	for cols := len(blocks); ; cols-- {
		if body, ok := grid(blocks, cols, avail); ok || cols <= 1 {
			return strings.Split(body, "\n")
		}
	}
}

// helpBlock draws a group: its title and one "key  description" per line.
func helpBlock(g helpGroup, t Theme) string {
	w := 0
	for _, b := range g.keys {
		if b.Enabled() {
			w = max(w, lipgloss.Width(b.Help().Key))
		}
	}
	if w == 0 {
		return "" // every key is turned off
	}
	rows := []string{t.Sidebar.Category.Render(g.title)}
	for _, b := range g.keys {
		if b.Enabled() {
			k := b.Help().Key
			rows = append(rows, t.Help.FullKey.Render(k)+strings.Repeat(" ", w-lipgloss.Width(k)+2)+t.Help.FullDesc.Render(b.Help().Desc))
		}
	}
	return strings.Join(rows, "\n")
}

// grid places blocks in rows of cols, aligned by column, with a blank line
// between rows; ok is false when it is wider than width.
func grid(blocks []string, cols, width int) (body string, ok bool) {
	cols = max(cols, 1)
	widths := make([]int, cols)
	for i, b := range blocks {
		widths[i%cols] = max(widths[i%cols], lipgloss.Width(b))
	}
	total := helpGap * (cols - 1)
	for _, w := range widths {
		total += w
	}
	var rows []string
	for i := 0; i < len(blocks); i += cols {
		var cells []string
		for c, b := range blocks[i:min(i+cols, len(blocks))] {
			w := widths[c]
			if c < cols-1 {
				w += helpGap
			}
			cells = append(cells, lipgloss.NewStyle().Width(w).Render(b))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	}
	return strings.Join(rows, "\n\n"), total <= width
}

func (h *helpOverlay) Overlay(base string) string {
	t := h.app.theme
	lines, rows := h.lines(), h.rows()
	hint := "press any key to close"
	if len(lines) > rows {
		end := min(h.offset+rows, len(lines))
		hint = fmt.Sprintf("↑/↓ scroll (%d/%d) · other keys close", end, len(lines))
		lines = lines[h.offset:end]
	}
	inner := max(h.width-4, 1)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, inner, "…")
	}
	body := t.Palette.Title.Render("Shortcuts") + "\n\n" + strings.Join(lines, "\n") + "\n\n" +
		t.Palette.Detail.Render(ansi.Truncate(hint, inner, "…"))
	return palette.Place(base, t.Palette.Box.Render(body), h.width, h.height)
}
