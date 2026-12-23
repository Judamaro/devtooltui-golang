package update

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Method is how the binary was installed.
type Method string

// Only a Release binary is replaced; the rest belong to another program, or
// to the user (Dev).
const (
	Release  Method = "release"
	Homebrew Method = "homebrew"
	Scoop    Method = "scoop"
	Deb      Method = "deb"
	RPM      Method = "rpm"
	APK      Method = "apk"
	Go       Method = "go"
	Dev      Method = "dev"
)

// path is the real file behind the running binary.
func (u *Updater) path() (string, error) {
	exe, err := u.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("could not locate the running binary: %w", err)
	}
	return exe, nil
}

func (u *Updater) method(ctx context.Context, exe string) Method {
	p := strings.ToLower(strings.ReplaceAll(exe, `\`, "/"))
	switch {
	case strings.Contains(p, "/caskroom/"):
		return Homebrew
	case u.GOOS == "windows" && strings.Contains(p, "/apps/"+binary+"/"):
		return Scoop
	}
	if u.GOOS == "linux" {
		for _, q := range []struct {
			method Method
			name   string
			args   []string
		}{
			{Deb, "dpkg", []string{"-S", exe}},
			{RPM, "rpm", []string{"-qf", exe}},
			{APK, "apk", []string{"info", "-W", exe}},
		} {
			prog, err := u.LookPath(q.name)
			if err != nil {
				continue
			}
			if _, err := u.Run(ctx, prog, q.args...); err == nil { // it fails when no package owns the file
				return q.method
			}
		}
	}
	_, ok := parseVersion(u.Version)
	switch {
	case !ok:
		return Dev
	case u.Injected:
		return Release
	case u.Module:
		return Go
	}
	return Dev
}

// command is what the user has to run to update a managed binary.
func (u *Updater) command(m Method, latest string) string {
	pkg := fmt.Sprintf("%s_%s_linux_%s.%s", binary, latest, u.GOARCH, m)
	switch m {
	case Homebrew:
		return "brew update && brew upgrade --cask " + binary
	case Scoop:
		return "scoop update " + binary
	case Deb:
		return fmt.Sprintf("curl -fLO %s && sudo apt install ./%s", u.asset(latest, pkg), pkg)
	case RPM:
		return "sudo rpm -U " + u.asset(latest, pkg)
	case APK:
		return fmt.Sprintf("wget %s && sudo apk add --allow-untrusted ./%s", u.asset(latest, pkg), pkg)
	case Go:
		return "go install github.com/Judamaro/devtooltui-golang/cmd/devtooltui@latest"
	}
	return ""
}
