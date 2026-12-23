package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Apply downloads the release found by Check, verifies it and replaces the
// running binary. On any error the binary stays as it was. log receives the
// progress.
func (u *Updater) Apply(ctx context.Context, st Status, log func(string)) error {
	switch {
	case st.Method == Dev:
		return ErrDevBuild
	case st.Method != Release:
		return fmt.Errorf("installed with %s; run: %s", st.Method, st.Command)
	}
	exe, err := u.path()
	if err != nil {
		return err
	}
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	// Next to the binary, so that the rename stays in one file system, and
	// before downloading, so that a read-only directory fails at once.
	tmp, err := os.CreateTemp(filepath.Dir(exe), "."+binary+"-update-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("no permission to write in %s; run update as a user who can: %w", filepath.Dir(exe), err)
		}
		return err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name()) // gone after a successful rename
	}()

	bin, err := u.download(ctx, st.Latest, log)
	if err != nil {
		return err
	}
	if _, err := tmp.Write(bin); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return replace(u.GOOS, tmp.Name(), exe)
}

// download returns the verified binary of a release.
func (u *Updater) download(ctx context.Context, version string, log func(string)) ([]byte, error) {
	ext, member := "tar.gz", binary
	if u.GOOS == "windows" {
		ext, member = "zip", binary+".exe"
	}
	name := fmt.Sprintf("%s_%s_%s_%s.%s", binary, version, u.GOOS, u.GOARCH, ext)

	sums, err := u.get(ctx, u.asset(version, checksums), maxText)
	if err != nil {
		return nil, err
	}
	signed, err := u.verifySignature(ctx, version, sums)
	if err != nil {
		return nil, err
	}
	log("Downloading " + name)
	archive, err := u.get(ctx, u.asset(version, name), maxArchive)
	if err != nil {
		return nil, err
	}
	if err := verifyChecksum(sums, name, archive); err != nil {
		return nil, err
	}
	if signed {
		log("Verified: SHA-256 and cosign signature")
	} else {
		log("Verified: SHA-256 (signature not checked: cosign is not installed)")
	}
	bin, err := extract(archive, ext, member)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return bin, nil
}

// extract returns one regular file at the root of the archive.
func extract(archive []byte, ext, member string) ([]byte, error) {
	if ext == "zip" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Clean(f.Name) != member || !f.Mode().IsRegular() {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = r.Close() }()
			return readBinary(r)
		}
		return nil, fmt.Errorf("no %s inside", member)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no %s inside", member)
		}
		if err != nil {
			return nil, err
		}
		if path.Clean(h.Name) == member && h.Typeflag == tar.TypeReg {
			return readBinary(tr)
		}
	}
}

func readBinary(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBinary+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxBinary {
		return nil, fmt.Errorf("unexpected binary size: %d bytes", len(data))
	}
	return data, nil
}

// replace puts next in the place of exe. Windows does not let a running
// executable be overwritten, but it can be renamed: the old one stays as
// exe.old until the next update.
func replace(goos, next, exe string) error {
	if goos != "windows" {
		return os.Rename(next, exe)
	}
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("could not remove the previous version (is it still running?): %w", err)
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		if back := os.Rename(old, exe); back != nil {
			return fmt.Errorf("%w; the previous binary is in %s: %w", err, old, back)
		}
		return err
	}
	_ = os.Remove(old) // fails while it runs
	return nil
}
