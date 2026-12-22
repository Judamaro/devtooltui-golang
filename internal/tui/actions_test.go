package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Judamaro/devtooltui-golang/internal/testutil"
	"github.com/Judamaro/devtooltui-golang/internal/tools"
	"github.com/Judamaro/devtooltui-golang/internal/tools/encoders"
	"github.com/Judamaro/devtooltui-golang/internal/tools/formatters"
	"github.com/Judamaro/devtooltui-golang/internal/tui/palette"
)

func TestUseOutput(t *testing.T) {
	a := newApp(t, 100, 30) // base64
	press(a, "tab", "tab", "hola")
	send(a, keyCtrl('r'))
	ws := a.workspace()
	if ws.ActiveValue() != "aG9sYQ==" || ws.Output() != "YUc5c1lRPT0=" {
		t.Errorf("input = %q, output = %q", ws.ActiveValue(), ws.Output())
	}
	if a.flash != "output used as input · ctrl+z undo" {
		t.Errorf("flash = %q", a.flash)
	}
}

func TestEditorDone(t *testing.T) {
	a := newApp(t, 100, 30)
	path := filepath.Join(t.TempDir(), "edit.txt")
	if err := os.WriteFile(path, []byte("from the editor\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	send(a, editorDoneMsg{path: path})
	ws := a.workspace()
	if ws.ActiveValue() != "from the editor" || a.focus != focusInput {
		t.Errorf("input = %q, focus = %d", ws.ActiveValue(), a.focus)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the temporary file was not removed")
	}
}

func TestEditorCommand(t *testing.T) {
	tests := []struct {
		visual, editor string
		want           []string
	}{
		{"code --wait", "nano", []string{"code", "--wait", "/tmp/x"}},
		{"", "nano", []string{"nano", "/tmp/x"}},
	}
	for _, tt := range tests {
		t.Setenv("VISUAL", tt.visual)
		t.Setenv("EDITOR", tt.editor)
		if got := editorCommand("/tmp/x").Args; strings.Join(got, " ") != strings.Join(tt.want, " ") {
			t.Errorf("Args = %v, want %v", got, tt.want)
		}
	}
}

func TestEditInputStartsEditor(t *testing.T) {
	a := newApp(t, 100, 30)
	if cmd := a.editInput(); cmd == nil {
		t.Error("ctrl+e did not start the editor")
	}
}

func TestSaveOutput(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	press(a, "tab", "tab", "[1]")
	send(a, keyCtrl('s'))
	if !isOpen[*palette.Prompt](a) || !strings.Contains(ansi.Strip(a.View().Content), "output.json") {
		t.Fatal("ctrl+s did not open the prompt with output.json")
	}
	path := filepath.Join(t.TempDir(), "out.json")
	send(a, keyCtrl('u')) // clears the suggested value
	press(a, path)
	send(a, keyEnter())
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "[\n  1\n]\n" {
		t.Fatalf("file = %q, %v", data, err)
	}
	if isOpen[*palette.Prompt](a) || !strings.HasPrefix(a.flash, "saved ") {
		t.Errorf("prompt open = %v, flash = %q", isOpen[*palette.Prompt](a), a.flash)
	}
}

func TestHelpOverlay(t *testing.T) {
	a := newApp(t, 100, 30)
	press(a, "?")
	if !isOpen[*helpOverlay](a) || !strings.Contains(ansi.Strip(a.View().Content), "Shortcuts") {
		t.Fatal("? did not show the help")
	}
	press(a, "x")
	if isOpen[*helpOverlay](a) {
		t.Error("a key did not close the help")
	}
	press(a, "tab", "tab", "?") // inside the input, "?" is text
	if isOpen[*helpOverlay](a) || a.workspace().ActiveValue() != "?" {
		t.Errorf("in the input '?' opened the help or was not typed")
	}
}

func TestSidebarFilterInApp(t *testing.T) {
	a := newAppWith(t, 100, 30, tools.All()...)
	press(a, "/", "b64q")
	if a.active != "base64" {
		t.Errorf("active = %q, want base64", a.active)
	}
	press(a, "x") // "q" was typed into the filter: the app is still alive
	if _, cmd := a.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd != nil && isQuit(cmd()) {
		t.Error("q quit while filtering")
	}
}

func TestSaveExport(t *testing.T) {
	a := newAppWith(t, 100, 30, encoders.QR{})
	press(a, "tab", "tab", "hola")
	sendSlow(a, keyCtrl('s'))
	if !isOpen[*palette.Prompt](a) || !strings.Contains(ansi.Strip(a.View().Content), "output.png") {
		t.Fatal("ctrl+s did not suggest output.png")
	}
	dir := t.TempDir()
	png := filepath.Join(dir, "code.PNG")
	send(a, keyCtrl('u'))
	press(a, png)
	send(a, keyEnter())
	data, err := os.ReadFile(png)
	if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("code.PNG = %d bytes, %v; want a PNG", len(data), err)
	}

	// Another extension saves the text art.
	txt := filepath.Join(dir, "code.txt")
	sendSlow(a, keyCtrl('s'))
	send(a, keyCtrl('u'))
	press(a, txt)
	send(a, keyEnter())
	data, err = os.ReadFile(txt)
	if err != nil || !strings.Contains(string(data), "▀") {
		t.Fatalf("code.txt = %q, %v; want the text art", data, err)
	}
}

// TestUpdateDoesNoIO: saving and exporting happen in Cmds, never inside
// Update (ADR 0005). Update returns the Cmd; only running it writes.
func TestUpdateDoesNoIO(t *testing.T) {
	a := newAppWith(t, 100, 30, encoders.QR{})
	press(a, "tab", "tab", "hola")

	// Ctrl+S on an exporting tool: Update only returns the export Cmd.
	_, cmd := a.Update(keyCtrl('s'))
	if isOpen[*palette.Prompt](a) || cmd == nil {
		t.Fatal("the prompt must wait for the export, which runs in a Cmd")
	}
	send(a, cmd()) // the export, waited for however long it takes
	if !isOpen[*palette.Prompt](a) || a.exportExt != ".png" {
		t.Fatalf("after the export: prompt = %v, ext = %q", isOpen[*palette.Prompt](a), a.exportExt)
	}

	path := filepath.Join(t.TempDir(), "code.png")
	_, cmd = a.Update(palette.PromptDoneMsg{ID: "save", Value: path})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("Update wrote the file itself")
	}
	testutil.RunCmds(cmd, func(m tea.Msg) tea.Cmd { _, c := a.Update(m); return c })
	if data, err := os.ReadFile(path); err != nil || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("after the Cmd: %d bytes, %v", len(data), err)
	}
	if !strings.HasPrefix(a.flash, "saved ") {
		t.Errorf("flash = %q", a.flash)
	}
}

// An output that belongs to an earlier input is never copied, saved or used.
func TestOutdatedOutputIsBlocked(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	clip := &fakeClip{data: "untouched"}
	a.opts.Clipboard = clip
	press(a, "tab", "tab", "[1]", "x")
	if a.workspace().Err() == nil || a.workspace().Output() == "" {
		t.Fatal("want an error over a previous output")
	}
	for key, want := range map[rune]string{'y': "not copied: ", 's': "not saved: ", 'r': "not used: "} {
		send(a, keyCtrl(key))
		if !strings.HasPrefix(a.flash, want) || !strings.Contains(a.flash, "fix the error") {
			t.Errorf("ctrl+%c: flash = %q", key, a.flash)
		}
	}
	if clip.data != "untouched" || isOpen[*palette.Prompt](a) || a.workspace().ActiveValue() != "[1]x" {
		t.Error("an outdated output was used")
	}
	send(a, tea.KeyPressMsg{Code: tea.KeyBackspace})
	send(a, keyCtrl('y'))
	if clip.data != "[\n  1\n]" {
		t.Errorf("after fixing the input: clipboard = %q", clip.data)
	}
}

func TestSaveAsksBeforeReplacing(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	press(a, "tab", "tab", "[1]")
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	send(a, keyCtrl('s'))
	send(a, keyCtrl('u'))
	send(a, tea.PasteMsg{Content: path})
	send(a, keyEnter())
	if read() != "precious" || !strings.Contains(ansi.Strip(a.View().Content), "enter again to replace") {
		t.Fatalf("file = %q; want it untouched and a question", read())
	}
	// Changing the path takes the confirmation back.
	press(a, "x")
	send(a, tea.KeyPressMsg{Code: tea.KeyBackspace})
	send(a, keyEnter())
	if read() != "precious" {
		t.Fatal("an edited path kept the confirmation")
	}
	send(a, keyEnter())
	if read() != "[\n  1\n]\n" || isOpen[*palette.Prompt](a) || !strings.HasPrefix(a.flash, "replaced ") {
		t.Errorf("file = %q, flash = %q", read(), a.flash)
	}
}

func TestSaveErrorKeepsThePrompt(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	press(a, "tab", "tab", "[1]")
	send(a, keyCtrl('s'))
	send(a, keyCtrl('u'))
	send(a, tea.PasteMsg{Content: t.TempDir()})
	send(a, keyEnter())
	if !isOpen[*palette.Prompt](a) || !strings.Contains(ansi.Strip(a.View().Content), "not saved: ") {
		t.Error("a failed save must keep the prompt open and say why")
	}
}

func TestUndoInput(t *testing.T) {
	a := newApp(t, 100, 30)
	press(a, "tab", "tab")
	send(a, keyCtrl('z'))
	if a.flash != "nothing to undo" {
		t.Errorf("flash = %q", a.flash)
	}
	press(a, "hola")
	ws := a.workspace()
	send(a, keyCtrl('l'))
	if ws.ActiveValue() != "" || a.flash != "input cleared · ctrl+z undo" {
		t.Fatalf("input = %q, flash = %q", ws.ActiveValue(), a.flash)
	}
	send(a, keyCtrl('l')) // clearing an empty input keeps the undo
	send(a, keyCtrl('z'))
	if ws.ActiveValue() != "hola" || ws.Output() != "aG9sYQ==" {
		t.Errorf("after undo: input = %q, output = %q", ws.ActiveValue(), ws.Output())
	}
	send(a, keyCtrl('r'))
	send(a, keyCtrl('z'))
	if ws.ActiveValue() != "hola" {
		t.Errorf("undo of output → input = %q", ws.ActiveValue())
	}
	send(a, keyCtrl('z')) // the undo itself can be undone
	if ws.ActiveValue() != "aG9sYQ==" {
		t.Errorf("second undo = %q", ws.ActiveValue())
	}
}

func TestTypingInLargeInput(t *testing.T) {
	a := newApp(t, 100, 30)
	press(a, "tab", "tab")
	send(a, tea.PasteMsg{Content: strings.Repeat("a", 40<<10)})
	press(a, "x")
	if !strings.Contains(a.flash, "read-only") || !strings.Contains(a.flash, "ctrl+e") {
		t.Errorf("flash = %q", a.flash)
	}
	press(a, "down") // scrolling is not typing
	if a.flash != "" {
		t.Errorf("scrolling flashed %q", a.flash)
	}
}

// The previous output is dimmed whole: no colour survives to reset it.
func TestOutdatedOutputIsDimmed(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	press(a, "tab", "tab", `{"a":1}`, "x")
	want := a.theme.Workspace.OutputStale.Render(`  "a": 1`)
	if want = strings.TrimSuffix(want, "\x1b[m"); !strings.Contains(a.View().Content, want) {
		t.Errorf("the previous output is not dimmed evenly: want %q", want)
	}
}

func TestScrollPosition(t *testing.T) {
	a := newAppWith(t, 100, 30, formatters.JSONFormat{})
	press(a, "tab", "tab", "[1]")
	if strings.Contains(plainView(a), "lines 1–") {
		t.Error("a short output shows a position")
	}
	send(a, keyCtrl('l'))
	send(a, tea.PasteMsg{Content: "[" + strings.Repeat("1,", 50) + "1]"}) // 53 lines
	if v := plainView(a); !strings.Contains(v, "lines 1–") || !strings.Contains(v, " of 53") {
		t.Errorf("no position:\n%s", v)
	}
	press(a, "tab", "down")
	if v := plainView(a); !strings.Contains(v, "lines 2–") {
		t.Errorf("the position did not move:\n%s", v)
	}
}

// Without colours the focused box still differs from the others.
func TestFocusShowsWithoutColour(t *testing.T) {
	a := newApp(t, 100, 30)
	for _, title := range []string{"Tools", "Base64", "Input", "Output"} {
		if v := plainView(a); !strings.Contains(v, "┏"+title) || strings.Count(v, "┏") != 1 {
			t.Errorf("%s is not the only box with a heavy border:\n%s", title, v)
		}
		press(a, "tab")
	}
}
