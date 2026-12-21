package binman

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// SelfUpdateConfig configures a self-update operation.
type SelfUpdateConfig struct {
	Repo       string // "owner/name"
	URLPattern string // with {version}, {os}, {arch}
	// ChecksumURLPattern, when set, names a checksum file (same
	// placeholders) that the download must match before it is installed.
	ChecksumURLPattern string
	// TargetPath is the file to replace. Empty means the running executable.
	TargetPath string
	StatusFn   StatusFunc
}

// CheckSelfUpdate checks if a newer version is available.
func CheckSelfUpdate(repo, currentVersion string) (latestVersion string, available bool, err error) {
	release, err := GetLatestRelease(repo)
	if err != nil {
		return "", false, err
	}
	if IsNewer(currentVersion, release.TagName) {
		return release.TagName, true, nil
	}
	return release.TagName, false, nil
}

// SelfUpdate downloads, verifies and installs a new version of the binary.
// The download is staged next to the target and renamed over it, so a
// failure at any point leaves the installed binary untouched.
func SelfUpdate(cfg SelfUpdateConfig, newVersion string) error {
	status := func(msg string) {
		if cfg.StatusFn != nil {
			cfg.StatusFn(msg)
		}
	}

	target := cfg.TargetPath
	if target == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("failed to find current executable: %w", err)
		}
		target = exe
	}
	// Replace the file a symlink points to, not the link. A link to a
	// missing file is refused rather than replaced by a file.
	switch resolved, err := filepath.EvalSymlinks(target); {
	case err == nil:
		target = resolved
	case errors.Is(err, fs.ErrNotExist):
		if fi, lerr := os.Lstat(target); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink to a missing file", target)
		}
	default:
		return fmt.Errorf("failed to resolve %s: %w", target, err)
	}

	sweepStale(filepath.Dir(target))
	status(fmt.Sprintf("Downloading %s...", newVersion))
	url := expandURL(cfg.URLPattern, newVersion)
	tmpPath, err := httpDownload(url, filepath.Dir(target), nil)
	if err != nil {
		return err
	}
	defer os.Remove(tmpPath)

	if cfg.ChecksumURLPattern != "" {
		if err := fetchAndVerifyChecksum(expandURL(cfg.ChecksumURLPattern, newVersion), tmpPath, path.Base(url)); err != nil {
			return fmt.Errorf("checksum verification failed: %w", err)
		}
	}

	status("Installing new version...")
	if err := installFile(tmpPath, target); err != nil {
		return err
	}

	status(fmt.Sprintf("Updated to %s", newVersion))
	return nil
}

// expandURL replaces {version}, {os}, {arch} in a URL pattern.
func expandURL(pattern, version string) string {
	r := strings.NewReplacer(
		"{version}", version,
		"{os}", runtime.GOOS,
		"{arch}", runtime.GOARCH,
	)
	return r.Replace(pattern)
}
