package binman

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ulikunitz/xz"
)

// release serves files by path. A path ending in "/stall" sends part of a
// body and then stops; "/hang" never answers; "/stream" streams files'
// "/tool" in chunks without a Content-Length.
func release(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/stall"):
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		case strings.HasSuffix(r.URL.Path, "/hang"):
			<-r.Context().Done()
			return
		case strings.HasSuffix(r.URL.Path, "/stream"):
			for data := files["/tool"]; len(data) > 0; data = data[min(len(data), 256):] {
				w.Write([]byte(data[:min(len(data), 256)]))
				w.(http.Flusher).Flush()
			}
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
	os.Chmod(dest, 0755) // independent of the umask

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
	cases := map[string]struct {
		def   BinaryDef
		cause error  // errors.Is target, or nil
		text  string // in the error message
	}{
		"checksum mismatch":      {BinaryDef{URLPattern: srv.URL + "/v2/tool", ChecksumURL: srv.URL + "/v2/SHA256SUMS"}, ErrChecksum, "SHA-256 mismatch"},
		"name only a suffix":     {BinaryDef{URLPattern: srv.URL + "/v2/suffix/tool", ChecksumURL: srv.URL + "/v2/suffix/SUMS"}, ErrChecksum, "no SHA-256 checksum for tool"},
		"checksum not a hash":    {BinaryDef{URLPattern: srv.URL + "/v2/garbage/tool", ChecksumURL: srv.URL + "/v2/garbage/SUMS"}, nil, "no SHA-256 checksum for tool"},
		"missing asset (404)":    {BinaryDef{URLPattern: srv.URL + "/v2/missing"}, nil, "404"},
		"missing checksum (404)": {BinaryDef{URLPattern: srv.URL + "/v2/tool", ChecksumURL: srv.URL + "/v2/none"}, nil, "404"},
		"stalled download":       {BinaryDef{URLPattern: srv.URL + "/v2/stall"}, ErrStalled, "no data for"},
		"no response":            {BinaryDef{URLPattern: srv.URL + "/v2/hang"}, ErrStalled, "no progress for"},
	}
	prev := stallTimeout
	stallTimeout = 300 * time.Millisecond
	defer func() { stallTimeout = prev }()

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "tool")
			os.WriteFile(dest, []byte("old build"), 0755)
			def := c.def
			def.Name = "tool"
			start := time.Now()
			err := NewManager(dir).Download(def, "v2", nil)
			if err == nil {
				t.Fatal("Download succeeded")
			}
			if c.cause != nil && !errors.Is(err, c.cause) || !strings.Contains(err.Error(), c.text) {
				t.Errorf("error %q: want cause %v and text %q", err, c.cause, c.text)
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
	// "/tool" is refused by its Content-Length, "/stream" while reading.
	for _, p := range []string{"/tool", "/stream"} {
		t.Run(p, func(t *testing.T) {
			dir := t.TempDir()
			err := NewManager(dir).Download(BinaryDef{Name: "tool", URLPattern: srv.URL + p}, "", nil)
			if !errors.Is(err, ErrTooLarge) {
				t.Fatalf("err = %v, want ErrTooLarge", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "tool")); !os.IsNotExist(err) {
				t.Error("installed an oversized download")
			}
			noTemps(t, dir)
		})
	}
}

// Time the caller spends between reads (a slow disk, a progress callback)
// is not a stall.
func TestSlowConsumerIsNotAStall(t *testing.T) {
	srv := release(t, map[string]string{"/tool": strings.Repeat("x", 1024)})
	prev := stallTimeout
	stallTimeout = 100 * time.Millisecond
	defer func() { stallTimeout = prev }()
	b, err := fetch(srv.URL+"/stream", maxDownloadSize)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	buf := make([]byte, 256)
	total := 0
	for {
		time.Sleep(250 * time.Millisecond)
		n, err := b.Read(buf)
		total += n
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("after %d bytes: %v", total, err)
		}
	}
	if total != 1024 {
		t.Errorf("read %d bytes, want 1024", total)
	}
}

// A killed download leaves its staged file; the next one removes it once
// it is old enough not to belong to a download still running.
func TestStaleTempsAreSwept(t *testing.T) {
	srv := release(t, map[string]string{"/tool": "build"})
	dir := t.TempDir()
	old := filepath.Join(dir, ".binman-old")
	fresh := filepath.Join(dir, ".binman-fresh")
	for _, p := range []string{old, fresh} {
		os.WriteFile(p, []byte("partial"), 0600)
	}
	os.Chtimes(old, time.Now().Add(-2*staleAge), time.Now().Add(-2*staleAge))
	if err := NewManager(dir).Download(BinaryDef{Name: "tool", URLPattern: srv.URL + "/tool"}, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the stale temp file is still there")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("a recent temp file (maybe a running download) was removed")
	}
}

func TestInstallKeepsPermissions(t *testing.T) {
	srv := release(t, map[string]string{"/tool": "build"})
	dir := t.TempDir()
	dest := filepath.Join(dir, "tool")
	os.WriteFile(dest, []byte("old"), 0700)
	os.Chmod(dest, 0700)
	if err := NewManager(dir).Download(BinaryDef{Name: "tool", URLPattern: srv.URL + "/tool"}, "", nil); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dest); fi.Mode().Perm() != 0700 {
		t.Errorf("mode = %v, want the old 0700", fi.Mode().Perm())
	}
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

	dangling := filepath.Join(dir, "dangling")
	os.Symlink(filepath.Join(dir, "missing"), dangling)
	cfg.TargetPath = dangling
	if err := SelfUpdate(cfg, "v9"); err == nil || !strings.Contains(err.Error(), "missing file") {
		t.Errorf("err = %v, want a refusal to replace a dangling symlink", err)
	}
	if fi, err := os.Lstat(dangling); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the dangling symlink was replaced")
	}
}

func TestChecksumFormats(t *testing.T) {
	h := sum("data")
	sha512 := strings.Repeat("ab", 64)
	for name, c := range map[string]struct {
		file string
		ok   bool
	}{
		"single hash":            {h + "\n", true},
		"sha256sum":              {sum("x") + "  a\n" + h + "  tool.tar.xz\n", true},
		"binary mode and path":   {"# release v2\n" + h + " *./dist/tool.tar.xz\n", true},
		"dgst":                   {"MD5= 0123\nSHA2-256= " + h + "\nSHA2-512= " + sha512 + "\n", true},
		"bsd tag":                {"SHA256 (other) = " + sum("x") + "\nSHA256 (tool.tar.xz) = " + h + "\n", true},
		"openssl dgst":           {"SHA2-256(tool.tar.xz)= " + h + "\n", true},
		"sha512 line first":      {sha512 + "  tool.tar.xz\n" + h + "  tool.tar.xz\n", true},
		"crlf":                   {sum("x") + "  a\r\n" + h + "  tool.tar.xz\r\n", true},
		"name with a space":      {sum("x") + "  debug tool.tar.xz\n" + h + "  tool.tar.xz\n", true},
		"openssl stdin":          {"SHA2-256(stdin)= " + h + "\n", true},
		"openssl 1.1 stdin":      {"(stdin)= " + h + "\n", true},
		"tab separated":          {sum("x") + "\ta\n" + h + "\t*tool.tar.xz\n", true},
		"unnamed other algo":     {"(other)= " + h + "\n", false},
		"sha256sum stdin":        {h + "  -\n", true},
		"named beats unnamed":    {sum("x") + "  -\n" + h + "  tool.tar.xz\n", true},
		"only a spaced name":     {h + "  my tool.tar.xz\n", false},
		"bsd tag for other file": {"SHA256 (tool.tar.xz.sig) = " + h + "\n", false},
		"only sha512":            {"SHA512 (tool.tar.xz) = " + sha512 + "\n", false},
		"single hash not sha256": {sha512 + "\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			srv := release(t, map[string]string{"/sum": c.file})
			p := filepath.Join(t.TempDir(), "f")
			os.WriteFile(p, []byte("data"), 0644)
			err := fetchAndVerifyChecksum(srv.URL+"/sum", p, "tool.tar.xz")
			if c.ok && err != nil {
				t.Error(err)
			}
			if !c.ok && (err == nil || !strings.Contains(err.Error(), "no SHA-256 checksum")) {
				t.Errorf("err = %v, want no SHA-256 checksum found", err)
			}
		})
	}
}

// A server that stalls (or runs on) after the matching line must not fail
// the verification.
func TestChecksumStopsAtTheMatch(t *testing.T) {
	h := sum("data")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(h + "  tool\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	prev := stallTimeout
	stallTimeout = 200 * time.Millisecond
	defer func() { stallTimeout = prev }()
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("data"), 0644)
	if err := fetchAndVerifyChecksum(srv.URL+"/sum", p, "tool"); err != nil {
		t.Fatal(err)
	}
}

func TestChecksumFileSizeLimit(t *testing.T) {
	srv := release(t, map[string]string{"/sum": strings.Repeat("#\n", 2048) + sum("data") + "  tool\n"})
	prev := maxChecksumSize
	maxChecksumSize = 1024
	defer func() { maxChecksumSize = prev }()
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("data"), 0644)
	if err := fetchAndVerifyChecksum(srv.URL+"/sum", p, "tool"); !errors.Is(err, ErrTooLarge) || !errors.Is(err, ErrChecksum) {
		t.Fatalf("err = %v, want ErrTooLarge and ErrChecksum", err)
	}
}

func TestChecksumMatchesURLPathOnly(t *testing.T) {
	if got := assetName("https://example.com/v1/tool-linux-amd64?raw=1"); got != "tool-linux-amd64" {
		t.Errorf("assetName = %q", got)
	}
}

func zipArchive(t *testing.T, entries map[string]string, symlink string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, _ := zw.Create(name)
		w.Write([]byte(data))
	}
	if symlink != "" {
		hdr := &zip.FileHeader{Name: symlink}
		hdr.SetMode(os.ModeSymlink | 0777)
		w, _ := zw.CreateHeader(hdr)
		w.Write([]byte("/etc/passwd"))
	}
	zw.Close()
	return buf.String()
}

func tarXzArchive(t *testing.T, entries map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	xw, err := xz.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(xw)
	for name, data := range entries {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(data)), Typeflag: tar.TypeReg})
		tw.Write([]byte(data))
	}
	tw.Close()
	xw.Close()
	return buf.String()
}

func TestArchiveExtraction(t *testing.T) {
	srv := release(t, map[string]string{
		"/ok.zip":     zipArchive(t, map[string]string{"pkg/README": "doc", "pkg/tool": "zip build"}, ""),
		"/link.zip":   zipArchive(t, nil, "tool"),
		"/ok.tar.xz":  tarXzArchive(t, map[string]string{"pkg/tool": "tar build"}),
		"/big.tar.xz": tarXzArchive(t, map[string]string{"tool": strings.Repeat("x", 4096)}),
	})
	cases := []struct {
		file, want string
		cause      error
	}{
		{"/ok.zip", "zip build", nil},
		{"/ok.tar.xz", "tar build", nil},
		{"/link.zip", "", nil}, // a symlink entry is not the binary
		{"/big.tar.xz", "", ErrTooLarge},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			prev := maxDownloadSize
			if c.cause == ErrTooLarge {
				maxDownloadSize = 1024 // still fits the compressed archive
			}
			defer func() { maxDownloadSize = prev }()
			dir := t.TempDir()
			ext := strings.TrimPrefix(filepath.Ext(c.file), ".")
			if strings.HasSuffix(c.file, ".tar.xz") {
				ext = "tar.xz"
			}
			def := BinaryDef{Name: "tool", URLPattern: srv.URL + c.file, ArchiveType: ext}
			err := NewManager(dir).Download(def, "", nil)
			switch {
			case c.want != "":
				if err != nil {
					t.Fatal(err)
				}
				if got := readFile(t, filepath.Join(dir, "tool")); got != c.want {
					t.Errorf("installed %q, want %q", got, c.want)
				}
			case err == nil:
				t.Fatal("Download succeeded")
			case c.cause != nil && !errors.Is(err, c.cause):
				t.Errorf("err = %v, want %v", err, c.cause)
			}
			noTemps(t, dir)
		})
	}
}

// Glob characters in the bin directory's name must not widen the sweep.
func TestSweepWithPatternCharsInDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin[1]")
	sibling := filepath.Join(root, "bin1")
	os.Mkdir(dir, 0755)
	os.Mkdir(sibling, 0755)
	old := time.Now().Add(-2 * staleAge)
	for _, d := range []string{dir, sibling} {
		p := filepath.Join(d, ".binman-old")
		os.WriteFile(p, nil, 0600)
		os.Chtimes(p, old, old)
	}
	sweepStale(dir)
	if _, err := os.Stat(filepath.Join(dir, ".binman-old")); !os.IsNotExist(err) {
		t.Error("the stale file in the bin directory was kept")
	}
	if _, err := os.Stat(filepath.Join(sibling, ".binman-old")); err != nil {
		t.Error("a file in another directory was removed")
	}
}

func TestDownloadPinnedSHA256(t *testing.T) {
	// Where the release has a checksum, it matches the file it serves.
	archive := tarXzArchive(t, map[string]string{"tool": "new"})
	srv := release(t, map[string]string{
		"/v1/tool": "new", "/v1/sums": sum("new") + "  tool\n",
		"/v2/tool": "newer", "/v2/sums": sum("newer") + "  tool\n",
		"/v3/tool":        "new", // no checksum file
		"/v1/tool.tar.xz": archive, "/v1/tool.tar.xz.sums": sum(archive) + "  tool.tar.xz\n",
	})
	platform := runtime.GOOS + "/" + runtime.GOARCH
	for name, tt := range map[string]struct {
		version string
		hashes  map[string]string
		ok      bool
	}{
		"matches":             {"v1", map[string]string{platform: sum("new")}, true},
		"replaced in release": {"v1", map[string]string{platform: sum("original")}, false},
		"platform missing":    {"v1", map[string]string{"plan9/mips": sum("new")}, false},
		"another version":     {"v2", map[string]string{platform: sum("new")}, true},
		"none pinned":         {"v1", nil, true},
		"no checksum file":    {"v3", map[string]string{platform: sum("new")}, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "tool")
			if err := os.WriteFile(dst, []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			def := BinaryDef{
				Name: "tool", PinnedVersion: "v1", SHA256: tt.hashes,
				URLPattern: srv.URL + "/{version}/tool", ChecksumURL: srv.URL + "/{version}/sums",
			}
			if tt.version == "v3" {
				def.PinnedVersion = "v3"
			}
			err := NewManager(dir).Download(def, tt.version, nil)
			if tt.ok != (err == nil) || !tt.ok && !errors.Is(err, ErrChecksum) {
				t.Fatalf("err = %v", err)
			}
			if got := readFile(t, dst); (got == "old") == tt.ok {
				t.Errorf("installed file is %q", got)
			}
			noTemps(t, dir)
		})
	}

	// An archive is checked as a whole, before anything is taken from it.
	for hash, ok := range map[string]bool{sum(archive): true, sum("new"): false} {
		dir := t.TempDir()
		def := BinaryDef{
			Name: "tool", PinnedVersion: "v1", ArchiveType: "tar.xz", SHA256: map[string]string{platform: hash},
			URLPattern: srv.URL + "/{version}/tool.tar.xz", ChecksumURL: srv.URL + "/{version}/tool.tar.xz.sums",
		}
		err := NewManager(dir).Download(def, "v1", nil)
		if ok != (err == nil) || !ok && !errors.Is(err, ErrChecksum) {
			t.Errorf("archive: %v, want ok %v", err, ok)
		}
		noTemps(t, dir)
	}
}
