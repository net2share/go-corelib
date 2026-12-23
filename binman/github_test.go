package binman

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetLatestReleaseOfMajor(t *testing.T) {
	rel := func(tags ...string) string {
		var s []string
		for _, tag := range tags {
			s = append(s, fmt.Sprintf(`{"tag_name":%q}`, tag))
		}
		return strings.Join(s, ",")
	}
	tests := []struct {
		name            string
		major           int
		pages           []string
		status          int    // of the last page, if not 200
		header          string // sent with status, as "Name: value"
		body            string // sent with status
		ofMajor, newest string
		wantErr         string
	}{
		{name: "one major", pages: []string{rel("v0.8.0", "v0.7.2")}, ofMajor: "v0.8.0", newest: "v0.8.0"},
		{name: "newer major", pages: []string{rel("v1.0.0", "v0.8.0", "v0.8.1")}, ofMajor: "v0.8.1", newest: "v1.0.0"},
		{name: "patch after a newer major", pages: []string{rel("v0.8.2", "v1.0.0", "v0.8.1")}, ofMajor: "v0.8.2", newest: "v1.0.0"},
		{name: "other major", major: 1, pages: []string{rel("v2.0.0", "v1.3.0", "v0.8.1")}, ofMajor: "v1.3.0", newest: "v2.0.0"},
		{name: "by version, not text", pages: []string{rel("v0.9.0", "v0.10.0")}, ofMajor: "v0.10.0", newest: "v0.10.0"},
		{name: "on later pages", pages: []string{rel("v1.0.0"), rel("v1.2.0"), rel("v0.9.0")}, ofMajor: "v0.9.0", newest: "v1.2.0"},
		{name: "not full releases", pages: []string{
			`{"tag_name":"v0.9.3","draft":true},{"tag_name":"v1.0.0","prerelease":true},` +
				rel("v0.9.1-rc.1", "0.9", "latest", "v0.8.0")}, ofMajor: "v0.8.0", newest: "v0.8.0"},
		{name: "none of the major", pages: []string{rel("v10.0.0")}, major: 1, newest: "v10.0.0"},
		{name: "no releases", pages: []string{""}},
		{name: "429 on page 2", pages: []string{rel("v0.8.0"), ""}, status: http.StatusTooManyRequests, wantErr: "rate limit"},
		{name: "403, none remaining", pages: []string{""}, status: http.StatusForbidden, header: "X-RateLimit-Remaining: 0", wantErr: "rate limit"},
		{name: "403, retry later", pages: []string{""}, status: http.StatusForbidden, header: "Retry-After: 60", wantErr: "rate limit"},
		{name: "403, limit in the body", pages: []string{""}, status: http.StatusForbidden, body: `{"message":"You have exceeded a secondary rate limit."}`, wantErr: "rate limit"},
		{name: "403, refused", pages: []string{""}, status: http.StatusForbidden, header: "X-RateLimit-Remaining: 59", wantErr: "refused"},
		{name: "500", pages: []string{""}, status: http.StatusInternalServerError, wantErr: "status 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var page int
				fmt.Sscan(r.URL.Query().Get("page"), &page)
				if r.URL.Path != "/repos/o/r/releases" || r.URL.Query().Get("per_page") != "100" || page < 1 || page > len(tt.pages) {
					t.Errorf("unexpected request %s", r.URL)
					return
				}
				if page < len(tt.pages) {
					w.Header().Set("Link", `<https://example.com/?page=2>; rel="next", <https://example.com/?page=9>; rel="last"`)
				} else if tt.status != 0 {
					if name, value, ok := strings.Cut(tt.header, ": "); ok {
						w.Header().Set(name, value)
					}
					w.WriteHeader(tt.status)
					fmt.Fprint(w, tt.body)
					return
				}
				fmt.Fprintf(w, "[%s]", tt.pages[page-1])
			}))
			defer srv.Close()
			defer func(old string) { githubAPI = old }(githubAPI)
			githubAPI = srv.URL

			ofMajor, newest, err := GetLatestReleaseOfMajor("o/r", tt.major)
			if (err != nil) != (tt.wantErr != "") || err != nil && !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %v, want %q", err, tt.wantErr)
			}
			tag := func(r *GitHubRelease) string {
				if r == nil {
					return ""
				}
				return r.TagName
			}
			if tag(ofMajor) != tt.ofMajor || tag(newest) != tt.newest {
				t.Errorf("got %q, newest %q; want %q, %q", tag(ofMajor), tag(newest), tt.ofMajor, tt.newest)
			}
		})
	}
}
