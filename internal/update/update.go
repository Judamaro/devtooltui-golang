// Package update finds the latest published release and replaces the running
// binary with it. It is the only built-in code that uses the network, and
// only when the user runs "devtooltui update" (ADR 0006).
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	// RepoURL is where the releases live.
	RepoURL = "https://github.com/Judamaro/devtooltui-golang"

	binary = "devtooltui"

	maxText    = 1 << 20   // checksums.txt and its signature
	maxArchive = 100 << 20 // a release archive
	maxBinary  = 300 << 20 // the binary inside it
)

// ErrDevBuild means the binary was built locally: there is no release to
// compare it with, and replacing it would lose the user's build.
var ErrDevBuild = errors.New("this is a development build; install a release to use update (" + RepoURL + "/releases)")

// Status is what Check finds out.
type Status struct {
	Current   string // without the leading v
	Latest    string
	Available bool // Latest is newer than Current; false in development builds
	Method    Method
	Command   string // how to update when Method is managed by another program
}

// Updater holds what the update takes from the environment. New fills it in;
// tests replace the fields.
type Updater struct {
	Version string
	// Injected: Version came from -ldflags (GoReleaser or make build).
	Injected bool
	// Module: the binary was built from a downloaded module (go install …@v).
	Module bool

	BaseURL      string
	Client       *http.Client
	GOOS, GOARCH string
	Executable   func() (string, error)
	LookPath     func(string) (string, error)
	Run          func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// New returns an Updater for the running binary.
func New(version string, injected, module bool) *Updater {
	return &Updater{
		Version: version, Injected: injected, Module: module,
		BaseURL:    RepoURL,
		Client:     &http.Client{Timeout: 10 * time.Minute},
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		Executable: os.Executable,
		LookPath:   exec.LookPath,
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // fixed programs found in the PATH
		},
	}
}

// Check asks for the latest release and how this binary was installed.
func (u *Updater) Check(ctx context.Context) (Status, error) {
	latest, err := u.latest(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("could not find the latest release: %w", err)
	}
	exe, err := u.path()
	if err != nil {
		return Status{}, err
	}
	st := Status{Current: strings.TrimPrefix(u.Version, "v"), Latest: latest.String()}
	st.Method = u.method(ctx, exe)
	if st.Method == Dev {
		return st, nil
	}
	current, _ := parseVersion(u.Version) // method already parsed it
	st.Available = current.less(latest)
	st.Command = u.command(st.Method, st.Latest)
	return st, nil
}

// get downloads a URL of at most limit bytes, over HTTPS only.
func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	client := *u.Client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return requireHTTPS(req)
	}
	resp, err := do(ctx, &client, http.MethodGet, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, limit)
	}
	return data, nil
}

func do(ctx context.Context, client *http.Client, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	if err := requireHTTPS(req); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", binary)
	return client.Do(req)
}

func requireHTTPS(req *http.Request) error {
	if req.URL.Scheme != "https" {
		return fmt.Errorf("refusing %s: not HTTPS", req.URL.Redacted())
	}
	return nil
}
