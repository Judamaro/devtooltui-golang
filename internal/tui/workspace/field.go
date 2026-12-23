package workspace

import (
	"math"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/Judamaro/devtooltui-golang/internal/tool"
)

// field is one tool input: an editable textarea or, in large input mode
// (ADR 0002), a read-only viewport.
type field struct {
	spec      tool.InputSpec
	ta        textarea.Model
	large     bool
	largeText string
	largeView viewport.Model
	width     int // inside the box
	gutter    int // columns of the line numbers, from fit
}

func newField(spec tool.InputSpec, styles textarea.Styles) *field {
	ta := textarea.New()
	ta.Placeholder = "Type or paste here…"
	ta.Prompt = "" // the box border shows the focus
	ta.CharLimit = 0
	ta.MaxHeight = 0
	ta.MaxWidth = 0
	ta.SetStyles(styles)
	return &field{spec: spec, ta: ta, largeView: viewport.New()}
}

func (f *field) value() string {
	if f.large {
		return f.largeText
	}
	return f.ta.Value()
}

func (f *field) setSize(w, h int) {
	f.width = w
	f.fit()
	f.ta.SetHeight(max(h, 1))
	f.largeView.SetWidth(w)
	f.largeView.SetHeight(max(h, 1))
}

// digits is the width of the last line's number.
func (f *field) digits() int { return len(strconv.Itoa(max(f.ta.LineCount(), 1))) }

// withDigits returns ta with line numbers as wide as the last one. The
// textarea takes their width from MaxHeight, which is 0 (no limit) here:
// from line 10 on, it would push the text to the right. MaxHeight also
// limits the lines and the height, so it is only set to measure and draw.
func (f *field) withDigits() textarea.Model {
	ta := f.ta
	ta.MaxHeight = int(math.Pow10(f.digits())) - 1
	return ta
}

// fit wraps the text to what the line numbers leave free. Call it when the
// size, the number of lines or ShowLineNumbers change; it reports whether
// the line numbers take another width.
func (f *field) fit() bool {
	gutter := 0
	if f.ta.ShowLineNumbers {
		gutter = f.digits() + 2 // a space on each side
	}
	changed := gutter != f.gutter
	f.gutter = gutter
	ta := f.withDigits()
	ta.SetWidth(f.width)
	ta.MaxHeight = 0
	f.ta = ta
	return changed
}

func (f *field) setLarge(s string) {
	f.large = true
	f.largeText = s
	f.largeView.SetContent(s)
	f.ta.Reset()
}

// setValue replaces the content without going through the textarea (which
// ignores messages when unfocused).
func (f *field) setValue(s string, lim Limits) {
	f.clear()
	if exceeds(s, lim) {
		f.setLarge(s)
		return
	}
	f.ta.SetValue(s)
	f.ta.ShowLineNumbers = len(s) <= lim.LineNumbersMaxBytes
	f.fit()
}

func (f *field) clear() {
	f.large = false
	f.largeText = ""
	f.largeView.SetContent("")
	f.ta.Reset()
	f.ta.ShowLineNumbers = true
	f.fit()
}

func (f *field) view() string {
	if f.large {
		return f.largeView.View()
	}
	ta := f.withDigits()
	return ta.View()
}

// update handles a message and reports whether the value changed and whether
// it must run right away (a paste that switches to large mode).
func (f *field) update(msg tea.Msg, lim Limits) (changed, now bool, cmd tea.Cmd) {
	if f.large {
		if p, ok := msg.(tea.PasteMsg); ok {
			f.setLarge(f.largeText + p.Content)
			return true, true, nil
		}
		f.largeView, cmd = f.largeView.Update(msg)
		return false, false, cmd
	}
	before := f.ta.Value()
	if p, ok := msg.(tea.PasteMsg); ok && exceeds(before+p.Content, lim) {
		// Appended at the end: the textarea would truncate or freeze.
		f.setLarge(before + p.Content)
		return true, true, nil
	}
	f.ta, cmd = f.ta.Update(msg)
	after := f.ta.Value()
	if after == before {
		return false, false, cmd
	}
	if exceeds(after, lim) {
		f.setLarge(after)
		return true, true, cmd
	}
	f.ta.ShowLineNumbers = len(after) <= lim.LineNumbersMaxBytes
	if f.fit() {
		f.ta, _ = f.ta.Update(nil) // lines may wrap elsewhere: keep the cursor in view
	}
	return true, false, cmd
}

// rejects reports whether msg is typing that a large (read-only) input
// drops; the keys that scroll its viewport are not.
func (f *field) rejects(msg tea.Msg) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if !f.large || !ok {
		return false
	}
	km := f.largeView.KeyMap
	if key.Matches(k, km.PageDown, km.PageUp, km.HalfPageDown, km.HalfPageUp, km.Down, km.Up, km.Left, km.Right) {
		return false
	}
	return k.Text != "" || k.Code == tea.KeyEnter || k.Code == tea.KeyBackspace || k.Code == tea.KeyDelete
}

func exceeds(s string, lim Limits) bool {
	return len(s) > lim.MaxBytes || strings.Count(s, "\n")+1 > lim.MaxLines
}

// clickAt puts the cursor where the input was clicked: row and col are
// inside the box. The textarea has no mouse support, so it walks there from
// the start. Every move scrolls to the cursor, so it goes first to the last
// visible row, which leaves the view where it was, and then up to the
// clicked one. Past the text it stops at the end of the line or at the last
// line. A large (read-only) input ignores it.
func (f *field) clickAt(row, col int) {
	if f.large {
		return
	}
	first := f.ta.ScrollYOffset()
	target := first + max(row, 0)
	f.ta.MoveToBegin()
	at := 0 // the cursor's visual row
	for at < max(target, first+f.ta.Height()-1) && f.moves(f.ta.CursorDown) {
		at++
	}
	for range at - target {
		f.ta.CursorUp()
	}
	f.ta.SetCursorColumn(f.ta.LineInfo().StartColumn + max(col-f.gutter, 0))
}

// moves runs step and reports whether the cursor changed its visual row.
func (f *field) moves(step func()) bool {
	line, off := f.ta.Line(), f.ta.LineInfo().RowOffset
	step()
	return f.ta.Line() != line || f.ta.LineInfo().RowOffset != off
}

// wheel scrolls a large input's viewport, or moves the textarea's cursor
// three lines, which scrolls it too.
func (f *field) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	if f.large {
		var cmd tea.Cmd
		f.largeView, cmd = f.largeView.Update(msg)
		return cmd
	}
	for range 3 {
		switch msg.Mouse().Button {
		case tea.MouseWheelUp:
			f.ta.CursorUp()
		case tea.MouseWheelDown:
			f.ta.CursorDown()
		}
	}
	return nil
}
