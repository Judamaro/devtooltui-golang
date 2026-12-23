package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	checksums = "checksums.txt"
	bundle    = "checksums.txt.sigstore.json"
)

// verifySignature checks checksums.txt with cosign, when it is installed:
// it must have been signed by the release workflow running on this tag.
func (u *Updater) verifySignature(ctx context.Context, version string, sums []byte) (checked bool, err error) {
	cosign, err := u.LookPath("cosign")
	if err != nil {
		return false, nil
	}
	sig, err := u.get(ctx, u.asset(version, bundle), maxText)
	if err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp("", binary+"-verify-")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	sumsPath, sigPath := filepath.Join(dir, checksums), filepath.Join(dir, bundle)
	if err := os.WriteFile(sumsPath, sums, 0o600); err != nil {
		return false, err
	}
	if err := os.WriteFile(sigPath, sig, 0o600); err != nil {
		return false, err
	}
	out, err := u.Run(ctx, cosign, "verify-blob",
		"--bundle", sigPath,
		"--certificate-identity", RepoURL+"/.github/workflows/release.yml@refs/tags/v"+version,
		"--certificate-oidc-issuer", "https://token.actions.githubusercontent.com",
		sumsPath)
	if err != nil {
		return false, fmt.Errorf("cosign rejected the signature of %s: %w\n%s", checksums, err, bytes.TrimSpace(out))
	}
	return true, nil
}

// verifyChecksum compares data with the entry for name in checksums.txt.
func verifyChecksum(sums []byte, name string, data []byte) error {
	for line := range strings.Lines(string(sums)) {
		f := strings.Fields(line)
		if len(f) != 2 || strings.TrimPrefix(f[1], "*") != name {
			continue
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, f[0]) {
			return fmt.Errorf("the checksum of %s does not match: got %s, want %s", name, got, f[0])
		}
		return nil
	}
	return fmt.Errorf("%s has no entry for %s", checksums, name)
}
