package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Judamaro/devtooltui-golang/internal/tui/palette"
)

// Overlays stack: closing the top one uncovers the one below, which gets
// the keys again.
func TestOverlayStack(t *testing.T) {
	a := newApp(t, 100, 30)
	send(a, keyCtrl('p'))
	a.openHelp()
	if len(a.overlays) != 2 || !isOpen[*helpOverlay](a) {
		t.Fatalf("overlays = %d, help on top = %v", len(a.overlays), isOpen[*helpOverlay](a))
	}
	press(a, "x") // closes the help only
	if len(a.overlays) != 1 || !isOpen[*palette.Model](a) {
		t.Fatalf("after a key: overlays = %d, palette on top = %v", len(a.overlays), isOpen[*palette.Model](a))
	}
	send(a, keyEsc())
	if len(a.overlays) != 0 {
		t.Errorf("Esc left %d overlays open", len(a.overlays))
	}
}

// Every shortcut can be read at any usual size, scrolling if needed.
func TestHelpShowsEveryShortcut(t *testing.T) {
	for _, size := range [][2]int{{40, 12}, {80, 24}, {100, 30}, {120, 30}, {160, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := newApp(t, size[0], size[1])
			a.openHelp()
			seen := ""
			for range 60 {
				view := ansi.Strip(a.View().Content)
				if n := strings.Count(view, "\n") + 1; n != size[1] || lipgloss.Width(view) > size[0] {
					t.Fatalf("the view is %dx%d", lipgloss.Width(view), n)
				}
				seen += view
				if !strings.Contains(view, "scroll (") {
					break
				}
				press(a, "down")
			}
			if !isOpen[*helpOverlay](a) {
				t.Fatal("scrolling closed the help")
			}
			for _, g := range a.keys.helpGroups() {
				for _, b := range g.keys {
					if !strings.Contains(seen, b.Help().Desc) {
						t.Errorf("%s: %q is missing", g.title, b.Help().Desc)
					}
				}
			}
			if size[0] >= 80 && strings.Contains(seen, "scroll (") {
				t.Error("it should fit without scrolling")
			}
			press(a, "x")
			if isOpen[*helpOverlay](a) {
				t.Error("another key did not close the help")
			}
		})
	}
}

// Every rebindable action is in the help.
func TestHelpGroupsCoverActions(t *testing.T) {
	k := DefaultKeyMap()
	in := map[string]bool{}
	for _, g := range k.helpGroups() {
		for _, b := range g.keys {
			in[b.Help().Desc+b.Help().Key] = true
		}
	}
	for name, b := range k.actions() {
		if !in[b.Help().Desc+b.Help().Key] {
			t.Errorf("%s is not in the help", name)
		}
	}
}

// The help key is visible from the first screen, however narrow.
func TestHelpHintAtEveryWidth(t *testing.T) {
	for w := 40; w <= 140; w += 5 {
		a := newApp(t, w, 24)
		if v := strings.TrimRight(ansi.Strip(a.View().Content), " "); !strings.HasSuffix(v, " help") {
			t.Errorf("%d columns: no help hint in %q", w, v[strings.LastIndex(v, "\n")+1:])
		}
	}
}

func TestHintsFollowTheFocus(t *testing.T) {
	a := newApp(t, 130, 30)
	bar := func() string { v := ansi.Strip(a.View().Content); return v[strings.LastIndex(v, "\n")+1:] }
	for _, tt := range []struct {
		key          string
		want, reject string
	}{
		{"", "/ filter", "f1"},
		{"tab", "←/→ change", "f1"},
		{"tab", "f1 help", "? help"}, // the input takes "?" as text
		{"tab", "ctrl+s save output", "f1"},
	} {
		if tt.key != "" {
			press(a, tt.key)
		}
		if got := bar(); !strings.Contains(got, tt.want) || strings.Contains(got, tt.reject) || !strings.HasSuffix(got, " help") {
			t.Errorf("focus %d: %q, want %q and not %q", a.focus, got, tt.want, tt.reject)
		}
	}
	press(a, "shift+tab")
	send(a, tea.KeyPressMsg{Code: tea.KeyF1})
	if !isOpen[*helpOverlay](a) || a.workspace().ActiveValue() != "" {
		t.Error("f1 did not open the help while typing")
	}
}
