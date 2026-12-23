package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Judamaro/devtooltui-golang/internal/update"
)

// Updater is what "devtooltui update" needs; *update.Updater implements it.
type Updater interface {
	Check(ctx context.Context) (update.Status, error)
	Apply(ctx context.Context, st update.Status, log func(string)) error
}

type updateJSON struct {
	Current   string        `json:"current"`
	Latest    string        `json:"latest"`
	Available bool          `json:"update_available"`
	Updated   bool          `json:"updated"`
	Method    update.Method `json:"method"`
	Command   string        `json:"command,omitempty"`
}

func newUpdate(d Deps, g *globalFlags) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update devtooltui to the latest published release",
		Long: "Downloads the latest release from GitHub, verifies its SHA-256 checksum (and\n" +
			"its signature, when cosign is in the PATH) and replaces this binary.\n" +
			"When a package manager or go install put it here, nothing is changed and\n" +
			"the command that updates it is shown instead.",
		Example: "  devtooltui update --check   # only say whether there is a new version\n" +
			"  devtooltui update",
		GroupID: "general",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if d.Updater == nil {
				return &exitError{ExitInternal, errors.New("updates are not available in this build")}
			}
			st, err := d.Updater.Check(cmd.Context())
			if err != nil {
				return &exitError{ExitInternal, err}
			}
			if st.Method == update.Dev && !check {
				return &exitError{ExitUsage, update.ErrDevBuild}
			}
			updated := false
			if !check && st.Available && st.Method == update.Release {
				log := func(s string) { fmt.Fprintln(cmd.ErrOrStderr(), s) }
				if err := d.Updater.Apply(cmd.Context(), st, log); err != nil {
					return &exitError{ExitInternal, fmt.Errorf("update failed: %w", err)}
				}
				updated = true
			}
			out := cmd.OutOrStdout()
			if g.json {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				enc.SetEscapeHTML(false)
				return enc.Encode(updateJSON{st.Current, st.Latest, st.Available, updated, st.Method, st.Command})
			}
			switch {
			case updated:
				fmt.Fprintf(out, "Updated %s → %s\n", st.Current, st.Latest)
			case st.Method == update.Dev:
				fmt.Fprintf(out, "devtooltui %s is a development build; the latest release is %s\n", st.Current, st.Latest)
			case !st.Available:
				fmt.Fprintf(out, "devtooltui %s is up to date\n", st.Current)
			default:
				command := st.Command
				if command == "" {
					command = "devtooltui update"
				}
				fmt.Fprintf(out, "devtooltui %s is available (you have %s). To update, run:\n  %s\n", st.Latest, st.Current, command)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only check for a new version, without installing it")
	return cmd
}
