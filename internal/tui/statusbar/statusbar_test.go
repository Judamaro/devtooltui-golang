package statusbar_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Judamaro/devtooltui-golang/internal/tool"
	"github.com/Judamaro/devtooltui-golang/internal/tui/statusbar"
)

var styles = statusbar.Styles{}

func TestText(t *testing.T) {
	tests := []struct {
		name string
		st   statusbar.Status
		want string
	}{
		{"ok with meta", statusbar.Status{Elapsed: 1200 * time.Microsecond, Meta: []tool.KV{{Key: "Output", Value: "8 B"}}}, "✓ 1.2 ms · Output: 8 B"},
		{"running beats error", statusbar.Status{Running: true, Err: errors.New("x")}, "⋯ running"},
		{"input error", statusbar.Status{Err: &tool.InputError{Line: 3, Col: 7, Msg: "extra comma"}}, "✗ 3:7: extra comma"},
		{"waiting for f5", statusbar.Status{Stale: true}, "● press f5 to run"},
		{"large input", statusbar.Status{LargeBytes: 40000, LargeLines: 2, Elapsed: 5 * time.Microsecond},
			"⚠ 39.1 KB · 2 lines · read-only (f5 run, ctrl+e edit) · ✓ 5 µs"},
		{"ready", statusbar.Status{Ready: "ready · paste text", Elapsed: time.Second}, "ready · paste text"},
		{"error beats ready", statusbar.Status{Ready: "ready", Err: errors.New("x")}, "✗ x"},
		{"flash goes first", statusbar.Status{Flash: "saved x", Note: "no colour", Err: errors.New("bad")}, "saved x · ✗ bad · no colour"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(statusbar.Text(tt.st, styles)); got != tt.want {
				t.Errorf("Text() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestView(t *testing.T) {
	hints := []string{"tab focus • ctrl+p palette • ? help", "tab focus • ? help", "? help"}
	short := statusbar.Status{Elapsed: time.Microsecond}
	long := statusbar.Status{Err: &tool.InputError{Line: 1, Col: 2, Msg: strings.Repeat("largo ", 30)}}
	flash := statusbar.Status{Flash: "saved /home/someone/projects/output.json (12 B)"}
	tests := []struct {
		name  string
		st    statusbar.Status
		width int
		left  string
		right string // "" = no hints
	}{
		{"all fit", short, 60, "✓ 1 µs", hints[0]},
		{"shorter", short, 40, "✓ 1 µs", hints[1]},
		{"only help", short, 20, "✓ 1 µs", hints[2]},
		{"none", short, 10, "✓ 1 µs", ""},
		{"the status wins", long, 100, "✗ 1:2:", ""},
		{"the flash is not cut", flash, 60, flash.Flash, ""},
		{"same hints for a longer run", statusbar.Status{Elapsed: 999 * time.Millisecond}, 40, "✓ 999.0 ms", hints[1]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(statusbar.View(tt.st, hints, tt.width, styles))
			if w := ansi.StringWidth(got); w != tt.width {
				t.Errorf("width = %d, want %d: %q", w, tt.width, got)
			}
			if !strings.HasPrefix(got, tt.left) {
				t.Errorf("the status is not on the left: %q", got)
			}
			if cut := strings.HasSuffix(got, "…"); cut != (tt.name == "the status wins") {
				t.Errorf("a cut status must end in …, and only then: %q", got)
			}
			if !strings.HasSuffix(got, tt.right) || (tt.right == "") != !strings.Contains(got, "help") {
				t.Errorf("hints = %q, want %q", got, tt.right)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0 µs"}, {999 * time.Microsecond, "999 µs"}, {1500 * time.Microsecond, "1.5 ms"}, {2500 * time.Millisecond, "2.50 s"},
	}
	for _, tt := range tests {
		if got := statusbar.FormatDuration(tt.d); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestHumanBytes(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "0 B"}, {1023, "1023 B"}, {1024, "1.0 KB"}, {1536, "1.5 KB"}, {1 << 20, "1.0 MB"},
	}
	for _, tt := range tests {
		if got := statusbar.HumanBytes(tt.n); got != tt.want {
			t.Errorf("HumanBytes(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}
