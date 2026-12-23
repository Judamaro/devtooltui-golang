package tui

import (
	"image/color"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"

	"github.com/Judamaro/devtooltui-golang/internal/render"
	"github.com/Judamaro/devtooltui-golang/internal/tui/frame"
	"github.com/Judamaro/devtooltui-golang/internal/tui/palette"
	"github.com/Judamaro/devtooltui-golang/internal/tui/sidebar"
	"github.com/Judamaro/devtooltui-golang/internal/tui/statusbar"
	"github.com/Judamaro/devtooltui-golang/internal/tui/workspace"
	"github.com/Judamaro/devtooltui-golang/internal/tui/workspace/options"
)

// Theme gathers every TUI style. No other file defines colours or inline
// styles (the colour swatch of render.Swatch is data, not theme).
type Theme struct {
	Dark      bool
	Frame     frame.Styles // the boxes: Tools here, the rest in the workspace
	Palette   palette.Styles
	Status    statusbar.Styles
	Sidebar   sidebar.Styles
	Workspace workspace.Styles
	Help      help.Styles
}

// colors are the ANSI colours a theme is built from.
type colors struct {
	accent, muted, err, ok, warn, cursor color.Color
	chroma                               *chroma.Style
	diff                                 render.DiffStyles
}

// darkChroma colours JSON, YAML and XML with ANSI colour names, which the
// terminal16 formatter maps to the terminal's palette.
var darkChroma = chroma.MustNewStyle("devtooltui-dark", chroma.StyleEntries{
	chroma.NameTag:         "#ansiblue",      // JSON/YAML keys, XML tags
	chroma.NameAttribute:   "#ansiturquoise", // XML attributes
	chroma.LiteralString:   "#ansigreen",
	chroma.LiteralNumber:   "#ansiyellow",
	chroma.KeywordConstant: "#ansifuchsia", // true, false, null
	chroma.Comment:         "#ansidarkgray",
	chroma.CommentPreproc:  "#ansidarkgray",
	chroma.Punctuation:     "#ansilightgray",
	chroma.NameBuiltin:     "#ansifuchsia",
})

// lightChroma uses the normal (not bright) colours, readable on white.
var lightChroma = chroma.MustNewStyle("devtooltui-light", chroma.StyleEntries{
	chroma.NameTag:         "#ansidarkblue",
	chroma.NameAttribute:   "#ansiteal",
	chroma.LiteralString:   "#ansidarkgreen",
	chroma.LiteralNumber:   "#ansibrown",
	chroma.KeywordConstant: "#ansipurple",
	chroma.Comment:         "#ansidarkgray",
	chroma.CommentPreproc:  "#ansidarkgray",
	chroma.Punctuation:     "#ansidarkgray",
	chroma.NameBuiltin:     "#ansipurple",
})

func paletteFor(dark bool) colors {
	fg := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	if dark {
		return colors{
			accent: lipgloss.Color("12"), muted: lipgloss.Color("8"), err: lipgloss.Color("9"),
			ok: lipgloss.Color("10"), warn: lipgloss.Color("11"), cursor: lipgloss.Color("7"), chroma: darkChroma,
			diff: render.DiffStyles{Insert: fg("10"), Delete: fg("9"), Change: fg("11"), Hunk: fg("12")},
		}
	}
	return colors{
		accent: lipgloss.Color("4"), muted: lipgloss.Color("8"), err: lipgloss.Color("1"),
		ok: lipgloss.Color("2"), warn: lipgloss.Color("3"), cursor: lipgloss.Color("8"), chroma: lightChroma,
		diff: render.DiffStyles{Insert: fg("2"), Delete: fg("1"), Change: fg("3"), Hunk: fg("4")},
	}
}

// helpStyles colour the shortcut hints (the statusbar and the ? overlay)
// with the theme's ANSI colours: bubbles' defaults are dim 24-bit greys
// that are hard to read on many backgrounds. Keys in the accent, the
// descriptions in the terminal's own text colour.
func helpStyles(accent, muted color.Color) help.Styles {
	key := lipgloss.NewStyle().Foreground(accent).Bold(true)
	desc := lipgloss.NewStyle()
	sep := lipgloss.NewStyle().Foreground(muted)
	return help.Styles{
		ShortKey: key, ShortDesc: desc, ShortSeparator: sep,
		FullKey: key, FullDesc: desc, FullSeparator: sep,
		Ellipsis: sep,
	}
}

// inputStyles are the one-line fields (palette, prompts, text options).
// bubbles' defaults use greys that vanish on a white background.
func inputStyles(c colors) textinput.Styles {
	state := textinput.StyleState{
		Placeholder: lipgloss.NewStyle().Foreground(c.muted),
		Suggestion:  lipgloss.NewStyle().Foreground(c.muted),
		Prompt:      lipgloss.NewStyle().Foreground(c.accent),
	}
	s := textinput.DefaultStyles(true)
	s.Focused, s.Blurred, s.Cursor.Color = state, state, c.cursor
	return s
}

// textareaStyles are the inputs: the text in the terminal's own colour,
// focused or not (the box shows the focus), and muted line numbers.
func textareaStyles(dark bool, c colors) textarea.Styles {
	muted := lipgloss.NewStyle().Foreground(c.muted)
	s := textarea.DefaultStyles(dark)
	for _, st := range []*textarea.StyleState{&s.Focused, &s.Blurred} {
		st.Prompt, st.Text, st.Placeholder = lipgloss.NewStyle(), lipgloss.NewStyle(), muted
		st.LineNumber, st.CursorLineNumber = muted, muted
	}
	s.Blurred.CursorLine = lipgloss.NewStyle()
	s.Cursor.Color = c.cursor
	return s
}

// frameStyles: muted lines, accent and bold title when the box has focus.
func frameStyles(accent, muted color.Color) frame.Styles {
	return frame.Styles{
		Border:        lipgloss.NewStyle().Foreground(muted),
		BorderFocused: lipgloss.NewStyle().Foreground(accent),
		Title:         lipgloss.NewStyle().Bold(true),
		TitleFocused:  lipgloss.NewStyle().Foreground(accent).Bold(true),
	}
}

// RenderStyles are the dark output colours; the CLI uses them.
func RenderStyles() render.Styles { return RenderStylesFor(true) }

// RenderStylesFor returns the output colours of the dark or light theme.
func RenderStylesFor(dark bool) render.Styles {
	c := paletteFor(dark)
	md := styles.DarkStyleConfig
	if !dark {
		md = styles.LightStyleConfig
	}
	return render.Styles{Chroma: c.chroma, Match: lipgloss.NewStyle().Reverse(true), Diff: c.diff, Markdown: &md}
}

// DarkTheme uses only the 16 ANSI colours.
func DarkTheme() Theme { return ThemeFor(true) }

// LightTheme is for terminals with a light background.
func LightTheme() Theme { return ThemeFor(false) }

// ThemeFor builds the dark or light theme.
func ThemeFor(dark bool) Theme {
	c := paletteFor(dark)
	accent, muted, errC, ok, warn := c.accent, c.muted, c.err, c.ok, c.warn
	return Theme{
		Dark:  dark,
		Frame: frameStyles(accent, muted),
		Palette: palette.Styles{
			Box:      lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(accent).Padding(0, 1),
			Title:    lipgloss.NewStyle().Bold(true).Foreground(accent),
			Item:     lipgloss.NewStyle(),
			Selected: lipgloss.NewStyle().Bold(true).Foreground(accent),
			Detail:   lipgloss.NewStyle().Foreground(muted),
			Warning:  lipgloss.NewStyle().Foreground(warn),
			Input:    inputStyles(c),
		},
		Status: statusbar.Styles{
			OK:      lipgloss.NewStyle().Foreground(ok),
			Error:   lipgloss.NewStyle().Foreground(errC),
			Warning: lipgloss.NewStyle().Foreground(warn),
			Running: lipgloss.NewStyle().Foreground(muted),
			Ready:   lipgloss.NewStyle(),
			Help:    lipgloss.NewStyle(), // the hints bring their own colours
		},
		Sidebar: sidebar.Styles{
			Category:        lipgloss.NewStyle().Bold(true),
			Item:            lipgloss.NewStyle(),
			Selected:        lipgloss.NewStyle().Foreground(accent).Bold(true),
			SelectedBlurred: lipgloss.NewStyle().Foreground(accent),
			Filter:          lipgloss.NewStyle().Foreground(accent),
			More:            lipgloss.NewStyle().Foreground(muted),
		},
		Workspace: workspace.Styles{
			Title:       lipgloss.NewStyle().Bold(true).Foreground(accent),
			Description: lipgloss.NewStyle().Foreground(muted),
			Options: options.Styles{
				Label:   lipgloss.NewStyle().Foreground(muted),
				Value:   lipgloss.NewStyle(),
				Focused: lipgloss.NewStyle().Foreground(accent).Bold(true),
				Invalid: lipgloss.NewStyle().Foreground(errC),
				Input:   inputStyles(c),
			},
			Gutter:      lipgloss.NewStyle().Foreground(muted),
			Frame:       frameStyles(accent, muted),
			OutputStale: lipgloss.NewStyle().Faint(true),
			ErrorText:   lipgloss.NewStyle().Foreground(errC),
			ErrorMark:   lipgloss.NewStyle().Foreground(errC).Underline(true).Bold(true),
			Render:      RenderStylesFor(dark),
			Textarea:    textareaStyles(dark, c),
		},
		Help: helpStyles(accent, muted),
	}
}
