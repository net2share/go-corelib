package binman

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// release serves files by path; a path ending in "/stall" sends part of a
// body and then stops.
func release(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/stall") {
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noTemps fails if a staged download was left in dir.
func noTemps(t *testing.T, dir string) {
	t.Helper()
	left, _ := filepath.Glob(filepath.Join(dir, ".binman-*"))
	if len(left) > 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func TestDownloadReplacesAtomically(t *testing.T) {
	srv := release(t, map[string]string{
		"/v2/tool":       "new build",
		"/v2/SHA256SUMS": sum("other") + "  tool-old\n" + sum("new build") + " *dist/tool\n",
	})
	dir := t.TempDir()
	dest := filepath.Join(dir, "tool")
	os.WriteFile(dest, []byte("old build"), 0755)

	// A running binary keeps its file open; it must keep the old contents.
	running, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()

	m := NewManager(dir)
	def := BinaryDef{Name: "tool", URLPattern: srv.URL + "/{version}/tool", ChecksumURL: srv.URL + "/{version}/SHA256SUMS"}
	if err := m.Download(def, "v2", nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dest); got != "new build" {
		t.Errorf("installed %q, want the new build", got)
	}
	if fi, _ := os.Stat(dest); fi.Mode().Perm() != 0755 {
		t.Errorf("mode = %v, want 0755", fi.Mode().Perm())
	}
	buf := make([]byte, 32)
	n, _ := running.ReadAt(buf, 0)
	if string(buf[:n]) != "old build" {
		t.Errorf("the open old file now reads %q", buf[:n])
	}
	noTemps(t, dir)
}

func TestDownloadFailuresLeaveTheOldBinary(t *testing.T) {
	srv := release(t, map[string]string{
		"/v2/tool":         "tampered",
		"/v2/SHA256SUMS":   sum("new build") + "  tool\n",
		"/v2/suffix/tool":  "new build",
		"/v2/suffix/SUMS":  sum("new build") + "  evil-tool\n",
		"/v2/garbage/tool": "new build",
		"/v2/garbage/SUMS": "not-a-hash  tool\n",
	})
	cases := map[string]BinaryDef{
		"checksum mismatch":      {URLPattern: srv.URL + "/v2/tool", ChecksumURL: srv.URL + "/v2/SHA256SUMS"},
		"name only a suffix":     {URLPattern: srv.URL + "/v2/suffix/tool", ChecksumURL: srv.URL + "/v2/suffix/SUMS"},
		"checksum not a hash":    {URLPattern: srv.URL + "/v2/garbage/tool", ChecksumURL: srv.URL + "/v2/garbage/SUMS"},
		"missing asset (404)":    {URLPattern: srv.URL + "/v2/missing"},
		"missing checksum (404)": {URLPattern: srv.URL + "/v2/tool", ChecksumURL: srv.URL + "/v2/none"},
		"stalled download":       {URLPattern: srv.URL + "/v2/stall"},
	}
	prev := stallTimeout
	stallTimeout = 300 * time.Millisecond
	defer func() { stallTimeout = prev }()

	for name, def := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "tool")
			os.WriteFile(dest, []byte("old build"), 0755)
			def.Name = "tool"
			start := time.Now()
			if err := NewManager(dir).Download(def, "v2", nil); err == nil {
				t.Fatal("Download succeeded")
			}
			if time.Since(start) > 5*time.Second {
				t.Errorf("took %v", time.Since(start))
			}
			if got := readFile(t, dest); got != "old build" {
				t.Errorf("installed file is now %q", got)
			}
			noTemps(t, dir)
		})
	}
}

func TestDownloadSizeLimit(t *testing.T) {
	srv := release(t, map[string]string{"/tool": strings.Repeat("x", 2048)})
	prev := maxDownloadSize
	maxDownloadSize = 1024
	defer func() { maxDownloadSize = prev }()
	dir := t.TempDir()
	if err := NewManager(dir).Download(BinaryDef{Name: "tool", URLPattern: srv.URL + "/tool"}, "", nil); err == nil {
		t.Fatal("downloaded more than the limit")
	}
	if _, err := os.Stat(filepath.Join(dir, "tool")); !os.IsNotExist(err) {
		t.Error("installed an oversized download")
	}
	noTemps(t, dir)
}

func TestSelfUpdate(t *testing.T) {
	srv := release(t, map[string]string{
		"/v9/app-linux":        "v9 build",
		"/v9/app-linux.sha256": sum("v9 build") + "  app-linux\n",
		"/v8/app-linux":        "v8 build",
		"/v8/app-linux.sha256": sum("tampered") + "  app-linux\n",
	})
	dir := t.TempDir()
	target := filepath.Join(dir, "app")
	os.WriteFile(target, []byte("v1 build"), 0755)
	link := filepath.Join(dir, "app-link")
	os.Symlink(target, link)
	cfg := SelfUpdateConfig{
		URLPattern:         srv.URL + "/{version}/app-linux",
		ChecksumURLPattern: srv.URL + "/{version}/app-linux.sha256",
		TargetPath:         link,
	}

	if err := SelfUpdate(cfg, "v8"); err == nil {
		t.Fatal("installed a build that failed its checksum")
	}
	if got := readFile(t, target); got != "v1 build" {
		t.Fatalf("after a failed update the binary is %q", got)
	}
	if err := SelfUpdate(cfg, "v9"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, target); got != "v9 build" {
		t.Errorf("binary is %q, want v9", got)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced instead of its target")
	}
	noTemps(t, dir)
}

func TestChecksumFormats(t *testing.T) {
	h := sum("data")
	for name, file := range map[string]string{
		"single hash": h + "\n",
		"sha256sum":   sum("x") + "  a\n" + h + "  tool.tar.xz\n",
		"binary mode": h + " *tool.tar.xz\n",
		"dgst":        "MD5= 0123\nSHA2-256= " + h + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			srv := release(t, map[string]string{"/sum": file})
			p := filepath.Join(t.TempDir(), "f")
			os.WriteFile(p, []byte("data"), 0644)
			if err := fetchAndVerifyChecksum(srv.URL+"/sum", p, "tool.tar.xz"); err != nil {
				t.Error(err)
			}
		})
	}
}
