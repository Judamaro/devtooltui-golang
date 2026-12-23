package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strconv"
)

var (
	versionRE = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	// What git describe adds to the tag in a local build.
	describeRE = regexp.MustCompile(`-\d+-g[0-9a-f]+|-dirty|\+dirty`)
)

type version struct {
	num [3]int
	pre string // with its leading "-"; empty in a stable release
}

func parseVersion(s string) (version, bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil || describeRE.MatchString(s) {
		return version{}, false
	}
	var v version
	for i := range v.num {
		v.num[i], _ = strconv.Atoi(m[i+1]) // at most 9 digits
	}
	v.pre = m[4]
	return v, true
}

func (v version) String() string {
	return fmt.Sprintf("%d.%d.%d%s", v.num[0], v.num[1], v.num[2], v.pre)
}

// less compares with a stable release: a pre-release comes before its final
// version.
func (v version) less(stable version) bool {
	for i := range v.num {
		if v.num[i] != stable.num[i] {
			return v.num[i] < stable.num[i]
		}
	}
	return v.pre != "" && stable.pre == ""
}

// latest reads the tag from the redirect of /releases/latest, which skips
// pre-releases and drafts and, unlike the API, has no tight rate limit.
func (u *Updater) latest(ctx context.Context) (version, error) {
	client := *u.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := do(ctx, &client, http.MethodHead, u.BaseURL+"/releases/latest")
	if err != nil {
		return version{}, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return version{}, fmt.Errorf("unexpected answer: %s", resp.Status)
	}
	loc, err := resp.Location()
	if err != nil {
		return version{}, err
	}
	if path.Base(path.Dir(loc.Path)) != "tag" {
		return version{}, errors.New("no release published")
	}
	tag := path.Base(loc.Path)
	v, ok := parseVersion(tag)
	if !ok || v.pre != "" || tag != "v"+v.String() {
		return version{}, fmt.Errorf("unexpected tag %q", tag)
	}
	return v, nil
}

// asset is the URL of a file of a release.
func (u *Updater) asset(version, name string) string {
	return u.BaseURL + "/releases/download/v" + version + "/" + name
}
