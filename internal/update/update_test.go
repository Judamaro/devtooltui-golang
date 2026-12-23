package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test binary, copied and run with this variable, plays an old version
// that stays alive while it is replaced.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_RUNNING") != "" {
		fmt.Println("ready")
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

func archive(t *testing.T, ext, member, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	files := [][2]string{{"README.md", "readme"}, {"man/" + member, "decoy"}, {member, content}}
	if ext == "zip" {
		zw := zip.NewWriter(&buf)
		for _, f := range files {
			w, err := zw.Create(f[0])
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(f[1]))
		}
		_ = zw.Close()
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o755, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f[1]))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// fake is a GitHub with release v1.5.0 and an installed 1.4.1.
type fake struct {
	*Updater
	files  map[string][]byte // by asset name
	latest string            // Location of /releases/latest
	exe    string
}

func newFake(t *testing.T, goos string) *fake {
	t.Helper()
	ext, member := "tar.gz", "devtooltui"
	if goos == "windows" {
		ext, member = "zip", "devtooltui.exe"
	}
	name := "devtooltui_1.5.0_" + goos + "_amd64." + ext
	data := archive(t, ext, member, "new")
	f := &fake{latest: "/releases/tag/v1.5.0", files: map[string][]byte{
		name:      data,
		checksums: fmt.Appendf(nil, "%064d  other\n%x  %s\n", 0, sha256.Sum256(data), name),
		bundle:    []byte("{}"),
	}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest" {
			w.Header().Set("Location", f.latest)
			w.WriteHeader(http.StatusFound)
			return
		}
		data, ok := f.files[strings.TrimPrefix(r.URL.Path, "/releases/download/v1.5.0/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	f.exe = filepath.Join(t.TempDir(), member)
	if err := os.WriteFile(f.exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.Updater = &Updater{
		Version: "1.4.1", Injected: true, BaseURL: srv.URL, Client: srv.Client(), GOOS: goos, GOARCH: "amd64",
		Executable: func() (string, error) { return f.exe, nil },
		LookPath:   func(string) (string, error) { return "", exec.ErrNotFound },
		Run: func(context.Context, string, ...string) ([]byte, error) {
			t.Error("unexpected process")
			return nil, nil
		},
	}
	return f
}

func (f *fake) update(ctx context.Context) (string, error) {
	st, err := f.Check(ctx)
	if err != nil {
		return "", err
	}
	var log strings.Builder
	err = f.Apply(ctx, st, func(s string) { log.WriteString(s + "\n") })
	return log.String(), err
}

// check verifies the installed binary and that nothing else was left behind.
func (f *fake) check(t *testing.T, want string) {
	t.Helper()
	got, err := os.ReadFile(f.exe)
	if err != nil || string(got) != want {
		t.Errorf("binary = %q, %v; want %q", got, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(f.exe))
	if err != nil || len(entries) != 1 {
		t.Errorf("files left behind: %v, %v", entries, err)
	}
}

func TestVersions(t *testing.T) {
	stable, _ := parseVersion("v1.5.0")
	tests := []struct {
		in       string
		ok, less bool
	}{
		{"1.4.1", true, true},
		{"v1.4.10", true, true},
		{"1.5.0-rc.1", true, true},
		{"1.4.2-0.20261121000000-abcdef123456", true, true},
		{"1.5.0", true, false},
		{"1.10.0", true, false},
		{"2.0.0-rc.1", true, false},
		{"dev", false, false},
		{"abc1234", false, false},
		{"v1.4.1-3-gabc1234", false, false},
		{"v1.4.1-dirty", false, false},
		{"1.4.2-0.20261121000000-abcdef123456+dirty", false, false},
	}
	for _, tt := range tests {
		v, ok := parseVersion(tt.in)
		if ok != tt.ok || (ok && v.less(stable) != tt.less) {
			t.Errorf("%s: ok %v, less %v", tt.in, ok, v.less(stable))
		}
	}
}

func TestLatestErrors(t *testing.T) {
	for _, loc := range []string{"/releases", "/releases/tag/nightly", "/releases/tag/v1.5.0-rc.1", "/releases/tag/1.5.0", "/releases/tag/v01.5.0", ""} {
		f := newFake(t, "linux")
		f.latest = loc
		if st, err := f.Check(t.Context()); err == nil {
			t.Errorf("%q: got %+v, want an error", loc, st)
		}
	}
}

func TestRequiresHTTPS(t *testing.T) {
	f := newFake(t, "linux")
	f.BaseURL = strings.Replace(f.BaseURL, "https:", "http:", 1)
	if _, err := f.Check(t.Context()); err == nil || !strings.Contains(err.Error(), "not HTTPS") {
		t.Errorf("err = %v", err)
	}
}

func TestMethod(t *testing.T) {
	tests := []struct {
		name, goos, exe  string
		owner            string // package manager that owns the file
		version          string
		injected, module bool
		want             Method
		command          string
	}{
		{"release", "linux", "/opt/devtooltui", "", "1.4.1", true, false, Release, ""},
		{"cask", "darwin", "/opt/homebrew/Caskroom/devtooltui/1.4.1/devtooltui", "", "1.4.1", true, false, Homebrew, "brew upgrade --cask"},
		{"scoop", "windows", `C:\Users\me\scoop\apps\devtooltui\current\devtooltui.exe`, "", "1.4.1", true, false, Scoop, "scoop update"},
		{"deb", "linux", "/usr/bin/devtooltui", "dpkg", "1.4.1", true, false, Deb, "devtooltui_1.5.0_linux_amd64.deb"},
		{"rpm", "linux", "/usr/bin/devtooltui", "rpm", "1.4.1", true, false, RPM, "devtooltui_1.5.0_linux_amd64.rpm"},
		{"apk", "linux", "/usr/bin/devtooltui", "apk", "1.4.1", true, false, APK, "devtooltui_1.5.0_linux_amd64.apk"},
		{"go install", "linux", "/go/bin/devtooltui", "", "1.4.1", false, true, Go, "go install"},
		{"checkout", "linux", "/src/devtooltui", "", "1.4.2-0.20261121000000-abcdef123456", false, false, Dev, ""},
		{"make build", "linux", "/src/devtooltui", "", "v1.4.1-3-gabc1234", true, false, Dev, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &Updater{Version: tt.version, Injected: tt.injected, Module: tt.module, GOOS: tt.goos, GOARCH: "amd64",
				LookPath: func(s string) (string, error) { return s, nil },
				Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
					if !slices.Contains(args, tt.exe) {
						t.Errorf("%s %v does not ask for %s", name, args, tt.exe)
					}
					if name != tt.owner {
						return nil, errors.New("exit status 1")
					}
					return nil, nil
				}}
			m := u.method(t.Context(), tt.exe)
			if m != tt.want {
				t.Fatalf("method = %s, want %s", m, tt.want)
			}
			if c := u.command(m, "1.5.0"); !strings.Contains(c, tt.command) || (tt.command == "") != (c == "") {
				t.Errorf("command = %q, want %q", c, tt.command)
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			f := newFake(t, goos)
			log, err := f.update(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			f.check(t, "new")
			if !strings.Contains(log, "signature not checked") {
				t.Errorf("log = %q", log)
			}
			if info, _ := os.Stat(f.exe); runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
				t.Errorf("mode = %v", info.Mode())
			}
		})
	}
}

func TestUpdateThroughSymlink(t *testing.T) {
	f := newFake(t, "linux")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.exe, link); err != nil {
		t.Skip(err)
	}
	f.Executable = func() (string, error) { return link, nil }
	if _, err := f.update(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.check(t, "new")
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
}

func TestUpdateErrors(t *testing.T) {
	const name = "devtooltui_1.5.0_linux_amd64.tar.gz"
	tests := []struct {
		name  string
		setup func(*fake)
		want  string
	}{
		{"wrong checksum", func(f *fake) { f.files[name] = append(f.files[name], 0) }, "does not match"},
		{"no checksum entry", func(f *fake) { f.files[checksums] = []byte("abc  other\n") }, "no entry"},
		{"no checksums file", func(f *fake) { delete(f.files, checksums) }, "404"},
		{"no archive for the platform", func(f *fake) { delete(f.files, name) }, "404"},
		{"no binary in the archive", func(f *fake) {
			f.files[name] = archive(t, "tar.gz", "other", "x")
			f.files[checksums] = fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(f.files[name]), name)
		}, "no devtooltui inside"},
		{"not an archive", func(f *fake) {
			f.files[name] = []byte("junk")
			f.files[checksums] = fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(f.files[name]), name)
		}, "tar.gz: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, "linux")
			tt.setup(f)
			if _, err := f.update(t.Context()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
			f.check(t, "old")
		})
	}
}

func TestCancelled(t *testing.T) {
	f := newFake(t, "linux")
	st, err := f.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.Apply(ctx, st, func(string) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	f.check(t, "old")
}

func TestReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs Unix permissions and a normal user")
	}
	f := newFake(t, "linux")
	dir := filepath.Dir(f.exe)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o755) }()
	if _, err := f.update(t.Context()); err == nil || !strings.Contains(err.Error(), "no permission") {
		t.Errorf("err = %v", err)
	}
	f.check(t, "old")
}

func TestCosign(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("fail=%v", fail), func(t *testing.T) {
			f := newFake(t, "linux")
			f.LookPath = func(s string) (string, error) {
				if s == "cosign" {
					return s, nil
				}
				return "", exec.ErrNotFound
			}
			f.Run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
				if !slices.Contains(args, RepoURL+"/.github/workflows/release.yml@refs/tags/v1.5.0") {
					t.Errorf("args = %q", args)
				}
				if got, err := os.ReadFile(args[len(args)-1]); err != nil || !bytes.Equal(got, f.files[checksums]) {
					t.Errorf("signed file = %q, %v", got, err)
				}
				if fail {
					return []byte("no matching signatures"), errors.New("exit status 1")
				}
				return nil, nil
			}
			log, err := f.update(t.Context())
			if fail {
				if err == nil || !strings.Contains(err.Error(), "no matching signatures") {
					t.Errorf("err = %v", err)
				}
				f.check(t, "old")
				return
			}
			if err != nil || !strings.Contains(log, "cosign signature") {
				t.Errorf("log = %q, err = %v", log, err)
			}
			f.check(t, "new")
		})
	}
}

func TestApplyOnlyReplacesReleases(t *testing.T) {
	f := newFake(t, "linux")
	for _, m := range []Method{Dev, Go, Homebrew} {
		if err := f.Apply(t.Context(), Status{Latest: "1.5.0", Method: m}, func(string) {}); err == nil {
			t.Errorf("%s: no error", m)
		}
	}
	f.check(t, "old")
}

func TestReplaceRollsBack(t *testing.T) {
	f := newFake(t, "windows")
	if err := replace("windows", f.exe+".missing", f.exe); err == nil {
		t.Error("no error")
	}
	f.check(t, "old")
}

// TestReplaceRunning replaces an executable while it runs, with the
// strategy of the system the tests run on.
func TestReplaceRunning(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe, next := filepath.Join(dir, "app.exe"), filepath.Join(dir, "next")
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "FAKE_RUNNING=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if _, err := out.Read(make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	if err := replace(runtime.GOOS, next, exe); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "new" {
		t.Errorf("binary = %.10q, %v", got, err)
	}
}
