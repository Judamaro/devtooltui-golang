package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Judamaro/devtooltui-golang/internal/cli"
	"github.com/Judamaro/devtooltui-golang/internal/update"
)

type fakeUpdater struct {
	st              update.Status
	checkErr, apply error
	applied         bool
}

func (f *fakeUpdater) Check(context.Context) (update.Status, error) { return f.st, f.checkErr }
func (f *fakeUpdater) Apply(_ context.Context, _ update.Status, log func(string)) error {
	f.applied = true
	log("Downloading")
	return f.apply
}

func TestUpdate(t *testing.T) {
	release := update.Status{Current: "1.4.1", Latest: "1.5.0", Available: true, Method: update.Release}
	current := update.Status{Current: "1.5.0", Latest: "1.5.0", Method: update.Release}
	managed := update.Status{Current: "1.4.1", Latest: "1.5.0", Available: true, Method: update.Homebrew, Command: "brew upgrade"}
	dev := update.Status{Current: "dev", Latest: "1.5.0", Method: update.Dev}
	tests := []struct {
		name           string
		args           string
		up             fakeUpdater
		code           int
		applied        bool
		stdout, stderr string
	}{
		{"updates", "update", fakeUpdater{st: release}, cli.ExitOK, true, "Updated 1.4.1 → 1.5.0\n", "Downloading"},
		{"check", "update --check", fakeUpdater{st: release}, cli.ExitOK, false, "  devtooltui update\n", ""},
		{"up to date", "update", fakeUpdater{st: current}, cli.ExitOK, false, "devtooltui 1.5.0 is up to date\n", ""},
		{"managed", "update", fakeUpdater{st: managed}, cli.ExitOK, false, "  brew upgrade\n", ""},
		{"dev", "update", fakeUpdater{st: dev}, cli.ExitUsage, false, "", "development build"},
		{"dev check", "update --check", fakeUpdater{st: dev}, cli.ExitOK, false, "latest release is 1.5.0", ""},
		{"no network", "update", fakeUpdater{checkErr: errors.New("offline")}, cli.ExitInternal, false, "", "offline"},
		{"apply fails", "update", fakeUpdater{st: release, apply: errors.New("bad sum")}, cli.ExitInternal, true, "", "bad sum"},
		{"json", "update --json", fakeUpdater{st: release}, cli.ExitOK, true, `"updated": true`, "Downloading"},
		{"json managed", "update --json", fakeUpdater{st: managed}, cli.ExitOK, false, `"command": "brew upgrade"`, ""},
		{"arguments", "update 1.4.0", fakeUpdater{st: release}, cli.ExitUsage, false, "", "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, out, errb := deps(t, "")
			d.Updater = &tt.up
			if code := cli.Execute(strings.Fields(tt.args), d); code != tt.code {
				t.Errorf("code = %d, want %d", code, tt.code)
			}
			if tt.up.applied != tt.applied {
				t.Errorf("applied = %v", tt.up.applied)
			}
			if !strings.Contains(out.String(), tt.stdout) || (tt.stdout == "") != (out.Len() == 0) {
				t.Errorf("stdout = %q, want %q", out, tt.stdout)
			}
			if !strings.Contains(errb.String(), tt.stderr) || (tt.stderr == "") != (errb.Len() == 0) {
				t.Errorf("stderr = %q, want %q", errb, tt.stderr)
			}
		})
	}
}

func TestUpdateUnavailable(t *testing.T) {
	d, _, errb := deps(t, "")
	if code := cli.Execute([]string{"update"}, d); code != cli.ExitInternal || !strings.Contains(errb.String(), "not available") {
		t.Errorf("code = %d, stderr = %q", code, errb)
	}
}
