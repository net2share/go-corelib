package binman

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v1.2.0", "v1.2.0", 0},
		{"v1.2.0", "v1.10.0", -1},
		{"v2026.02.22.1", "v2026.04.22.1", -1},
		{"v1.20260501.0", "v1.20250101.0", 1},
		{"2026.01.29", "2026.02.01", -1},
		{"v1.2", "v1.2.0", 0},
		// semver pre-releases rank below their release (semver.org, item 11)
		{"v1.2.0-rc.1", "v1.2.0", -1},
		{"v1.2.0", "v1.2.0-rc.1", 1},
		{"v1.2.0-rc.1", "v1.1.9", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0-alpha.beta", "1.0.0-beta", -1},
		{"1.0.0-beta", "1.0.0-beta.2", -1},
		{"1.0.0-beta.2", "1.0.0-beta.11", -1},
		{"1.0.0-beta.11", "1.0.0-rc.1", -1},
		{"1.0.0+build.5", "1.0.0", 0},
		// git describe builds rank above their tag and below the next release
		{"v0.7.1-12-gabcdef0", "v0.7.1", 1},
		{"v0.7.1-12-gabcdef0-dirty", "v0.7.1", 1},
		{"v0.7.1-12-gabcdef0", "v0.7.1-3-g1234567", 1},
		{"v0.7.1-12-gabcdef0", "v0.8.0", -1},
		{"v0.8.0-rc.1-2-gabcdef0", "v0.8.0-rc.1", 1},
		{"v0.8.0-rc.1-2-gabcdef0", "v0.8.0", -1},
		{"v0.7.1-dirty", "v0.7.1", 0},
		// dev builds and missing versions rank below any release
		{"dev", "v0.1.0", -1},
		{"", "v0.1.0", -1},
		{"latest", "dev", 0},
		// a build from a clone with no tags is the bare commit: a dev build
		{"1a2b3c4", "v0.7.1", -1},
		{"9fe1234-dirty", "v0.1.0", -1},
		{"abcdef0", "dev", 0},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := CompareVersions(c.b, c.a); got != -c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
}

func TestManifestSaveReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "versions.json")
	m := &VersionManifest{Versions: map[string]string{"a": "v1"}}
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	m.SetVersion("a", "v2")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	// Whoever had it open still reads the complete old manifest.
	if data, _ := io.ReadAll(old); !strings.Contains(string(data), "v1") {
		t.Errorf("the old file was written to: %s", data)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0644 {
		t.Errorf("mode %v, %v; want 0644", fi.Mode(), err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}
