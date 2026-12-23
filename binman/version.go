package binman

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// VersionManifest tracks installed binary versions.
type VersionManifest struct {
	Versions  map[string]string `json:"versions"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// NewManifest creates an empty version manifest.
func NewManifest() *VersionManifest {
	return &VersionManifest{
		Versions: make(map[string]string),
	}
}

// LoadManifest loads a version manifest from path. Returns an empty manifest on ENOENT.
func LoadManifest(path string) (*VersionManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewManifest(), nil
		}
		return nil, err
	}

	var m VersionManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m.Versions == nil {
		m.Versions = make(map[string]string)
	}
	return &m, nil
}

// Save writes the manifest to path.
func (m *VersionManifest) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}

	m.UpdatedAt = time.Now()

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}

	// Through a temporary file, so a crash or a full disk leaves the old
	// manifest rather than a cut-off one.
	tmp, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	sweepStale(dir)
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// GetVersion returns the installed version for a binary name.
func (m *VersionManifest) GetVersion(name string) string {
	return m.Versions[name]
}

// SetVersion sets the installed version for a binary name.
func (m *VersionManifest) SetVersion(name, version string) {
	m.Versions[name] = version
}

// CompareVersions compares two version strings.
// Returns -1 if v1 < v2, 0 if v1 == v2, 1 if v1 > v2.
// Handles both semver (v1.23.0) and date-based (v2026.01.29) versions.
func CompareVersions(v1, v2 string) int {
	v1 = strings.TrimPrefix(v1, "v")
	v2 = strings.TrimPrefix(v2, "v")

	if v1 == "" && v2 == "" {
		return 0
	}
	if v1 == "" {
		return -1
	}
	if v2 == "" {
		return 1
	}

	if isDevVersion(v1) && !isDevVersion(v2) {
		return -1
	}
	if !isDevVersion(v1) && isDevVersion(v2) {
		return 1
	}
	if isDevVersion(v1) && isDevVersion(v2) {
		return 0
	}

	// Date-based versions (YYYY.MM.DD)
	datePattern := regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)
	if datePattern.MatchString(v1) && datePattern.MatchString(v2) {
		return strings.Compare(v1, v2)
	}

	core1, pre1, post1 := splitVersion(v1)
	core2, pre2, post2 := splitVersion(v2)
	if c := compareNumbers(parseVersion(core1), parseVersion(core2)); c != 0 {
		return c
	}
	if c := comparePrerelease(pre1, pre2); c != 0 {
		return c
	}
	return cmpInt(post1, post2)
}

// describePattern matches a `git describe` version: a tag, the number of
// commits since it, and the commit, as in 1.2.0-3-gabc1234 (or -dirty).
var describePattern = regexp.MustCompile(`^(.+)-(\d+)-g[0-9a-f]{4,}(-dirty)?$`)

// splitVersion splits v (without its "v") into the release numbers, the
// semver pre-release (after the first "-") and, for a `git describe`
// version, the commits after the tag, which make it newer than the tag.
// Build metadata (after "+") and a "-dirty" suffix are ignored. A version
// that does not start with a digit is all core, as it was before.
func splitVersion(v string) (core, pre string, post int) {
	v, _, _ = strings.Cut(v, "+")
	if m := describePattern.FindStringSubmatch(v); m != nil {
		v = m[1]
		post, _ = strconv.Atoi(m[2])
	} else {
		v = strings.TrimSuffix(v, "-dirty")
	}
	if v == "" || v[0] < '0' || v[0] > '9' {
		return v, "", post
	}
	core, pre, _ = strings.Cut(v, "-")
	return core, pre, post
}

// compareNumbers compares release numbers part by part; a missing part
// counts as 0.
func compareNumbers(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if c := cmpInt(x, y); c != 0 {
			return c
		}
	}
	return 0
}

// comparePrerelease orders semver pre-releases: none ranks above any;
// otherwise dot-separated identifiers compare in turn, numbers numerically
// and below words, words in ASCII order, and more identifiers rank higher.
func comparePrerelease(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, xerr := strconv.Atoi(as[i])
		y, yerr := strconv.Atoi(bs[i])
		var c int
		switch {
		case xerr == nil && yerr == nil:
			c = cmpInt(x, y)
		case xerr == nil:
			c = -1
		case yerr == nil:
			c = 1
		default:
			c = strings.Compare(as[i], bs[i])
		}
		if c != 0 {
			return c
		}
	}
	return cmpInt(len(as), len(bs))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// IsNewer returns true if candidate is newer than current.
func IsNewer(current, candidate string) bool {
	return CompareVersions(current, candidate) < 0
}

// hashPattern matches what `git describe --always` gives in a clone with no
// tags: the commit alone.
var hashPattern = regexp.MustCompile(`^[0-9a-f]{7,40}(-dirty)?$`)

func isDevVersion(v string) bool {
	switch v {
	case "dev", "unknown", "latest":
		return true
	}
	if hashPattern.MatchString(v) {
		return true
	}
	for _, c := range v {
		if c >= '0' && c <= '9' {
			return false
		}
	}
	return true
}

func parseVersion(v string) []int {
	re := regexp.MustCompile(`[^\d]+`)
	parts := re.Split(v, -1)

	var result []int
	for _, p := range parts {
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		result = append(result, n)
	}
	return result
}
