package binman

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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

// GetLatestReleaseOfMajor returns a GitHub repository's newest release with
// the given major version, and its newest release overall. Drafts,
// pre-releases and tags that are not plain versions do not count; either is
// nil if there is none. The newest is found by version, not by GitHub's
// "latest" mark, which a patch of an older major version can carry.
// To withdraw a release, mark it as a pre-release or delete it.
func GetLatestReleaseOfMajor(repo string, major int) (ofMajor, newest *GitHubRelease, err error) {
	newer := func(r, than *GitHubRelease) bool {
		return than == nil || CompareVersions(r.TagName, than.TagName) > 0
	}
	for page, more := 1, true; more; page++ {
		var releases []GitHubRelease
		more, err = getGitHub(repo, fmt.Sprintf("releases?per_page=100&page=%d", page), &releases)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range releases {
			m := releaseTag.FindStringSubmatch(r.TagName)
			if m == nil || r.Draft || r.Prerelease {
				continue
			}
			if newer(&r, newest) {
				newest = &r
			}
			if n, err := strconv.Atoi(m[1]); err == nil && n == major && newer(&r, ofMajor) {
				ofMajor = &r
			}
		}
		more = more && len(releases) > 0
	}
	return ofMajor, newest, nil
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
		// Other 403s are a refusal, by GitHub or by a proxy on the way, that
		// waiting does not solve. GitHub may name a limit only in the body.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if bytes.Contains(bytes.ToLower(body), []byte("rate limit")) || resp.StatusCode == http.StatusTooManyRequests ||
			resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" {
			return false, fmt.Errorf("GitHub API rate limit exceeded")
		}
		return false, fmt.Errorf("GitHub API refused the request for %s (status %d)", repo, resp.StatusCode)
	default:
		return false, fmt.Errorf("GitHub API returned status %d for %s", resp.StatusCode, repo)
	}

	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return false, fmt.Errorf("failed to parse release: %w", err)
	}
	return strings.Contains(resp.Header.Get("Link"), `rel="next"`), nil
}
