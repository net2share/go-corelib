package binman

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetLatestReleaseOfMajor(t *testing.T) {
	rel := func(tag string) string { return fmt.Sprintf(`{"tag_name":%q}`, tag) }
	tests := []struct {
		name, latest string
		pages        []string // nil: the list must not be fetched
		status       int      // of the list, if not 200
		want         string   // "" for none
		wantErr      string
	}{
		{name: "same major", latest: "v0.8.0", want: "v0.8.0"},
		{name: "newer major", latest: "v1.0.0", pages: []string{rel("v1.0.0") + "," + rel("v0.8.0") + "," + rel("v0.8.1")}, want: "v0.8.1"},
		{name: "by version, not text or order", latest: "v1.0.0", pages: []string{rel("v0.10.0") + "," + rel("v0.9.0")}, want: "v0.10.0"},
		{name: "on a later page", latest: "v1.2.0", pages: []string{rel("v1.2.0"), rel("v1.0.0"), rel("v0.9.0")}, want: "v0.9.0"},
		{name: "not full releases", latest: "v1.0.0", pages: []string{
			`{"tag_name":"v0.9.3","draft":true},{"tag_name":"v0.9.2","prerelease":true},` +
				rel("v0.9.1-rc.1") + "," + rel("0.9") + "," + rel("latest") + "," + rel("v0.8.0")}, want: "v0.8.0"},
		{name: "major is not a prefix", latest: "v1.0.0", pages: []string{rel("v01x.0.0") + "," + rel("v10.0.0")}},
		{name: "rate limited", latest: "v1.0.0", pages: []string{""}, status: http.StatusTooManyRequests, wantErr: "rate limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/o/r/releases/latest":
					fmt.Fprint(w, rel(tt.latest))
				case "/repos/o/r/releases":
					var page int
					fmt.Sscan(r.URL.Query().Get("page"), &page)
					if page < 1 || page > len(tt.pages) {
						t.Errorf("unexpected request for page %d", page)
						return
					}
					if tt.status != 0 {
						w.WriteHeader(tt.status)
						return
					}
					if page < len(tt.pages) {
						w.Header().Set("Link", `<https://example.com/?page=2>; rel="next", <https://example.com/?page=9>; rel="last"`)
					}
					fmt.Fprintf(w, "[%s]", tt.pages[page-1])
				default:
					t.Errorf("unexpected request %s", r.URL)
				}
			}))
			defer srv.Close()
			defer func(old string) { githubAPI = old }(githubAPI)
			githubAPI = srv.URL

			got, latest, err := GetLatestReleaseOfMajor("o/r", 0)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tag := ""
			if got != nil {
				tag = got.TagName
			}
			if tag != tt.want || latest.TagName != tt.latest {
				t.Errorf("got %q, latest %q; want %q, %q", tag, latest.TagName, tt.want, tt.latest)
			}
		})
	}
}
