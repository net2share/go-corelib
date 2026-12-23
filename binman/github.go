package binman

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitHubRelease represents a GitHub release.
type GitHubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
}

// githubAPI is a variable so tests can replace it.
var githubAPI = "https://api.github.com"

// GetLatestRelease fetches the latest release from a GitHub repository.
func GetLatestRelease(repo string) (*GitHubRelease, error) {
	var release GitHubRelease
	if _, err := getGitHub(repo, "releases/latest", &release); err != nil {
		return nil, err
	}
	return &release, nil
}

// releaseTag matches the tag of a full release, capturing its major version.
var releaseTag = regexp.MustCompile(`^v?(\d+)\.\d+\.\d+$`)

// GetLatestReleaseOfMajor fetches the latest release of a GitHub repository
// and the newest one with the given major version, which are the same unless
// another major version has been released. Drafts, pre-releases and tags that
// are not plain versions do not count. ofMajor is nil if there is none.
func GetLatestReleaseOfMajor(repo string, major int) (ofMajor, latest *GitHubRelease, err error) {
	isOfMajor := func(r *GitHubRelease) bool {
		m := releaseTag.FindStringSubmatch(r.TagName)
		if m == nil || r.Draft || r.Prerelease {
			return false
		}
		n, err := strconv.Atoi(m[1])
		return err == nil && n == major
	}

	latest, err = GetLatestRelease(repo)
	if err != nil {
		return nil, nil, err
	}
	if isOfMajor(latest) {
		return latest, latest, nil
	}

	// The API does not document an order, so look at every release.
	for page, more := 1, true; more; page++ {
		var releases []GitHubRelease
		more, err = getGitHub(repo, fmt.Sprintf("releases?per_page=100&page=%d", page), &releases)
		if err != nil {
			return nil, latest, err
		}
		for _, r := range releases {
			if isOfMajor(&r) && (ofMajor == nil || CompareVersions(r.TagName, ofMajor.TagName) > 0) {
				ofMajor = &r
			}
		}
		more = more && len(releases) > 0
	}
	return ofMajor, latest, nil
}

// getGitHub decodes a GitHub API resource of repo into v, and reports
// whether another page follows it.
func getGitHub(repo, resource string, v any) (more bool, err error) {
	client := &http.Client{Transport: httpClient.Transport, Timeout: 30 * time.Second}

	req, err := http.NewRequest("GET", fmt.Sprintf("%s/repos/%s/%s", githubAPI, repo, resource), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "binman")

	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to fetch release: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return false, fmt.Errorf("GitHub API rate limit exceeded")
	default:
		return false, fmt.Errorf("GitHub API returned status %d for %s", resp.StatusCode, repo)
	}

	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return false, fmt.Errorf("failed to parse release: %w", err)
	}
	return strings.Contains(resp.Header.Get("Link"), `rel="next"`), nil
}
