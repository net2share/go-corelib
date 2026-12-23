package binman

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Limits for downloads. Variables so tests can lower them.
var (
	// maxDownloadSize caps a download or an extracted binary.
	maxDownloadSize int64 = 512 << 20
	// maxChecksumSize caps a checksum file.
	maxChecksumSize int64 = 1 << 20
	// stallTimeout fails a download when it makes no progress for this
	// long: no step of the connection (dial, TLS, each redirect, response
	// headers) completes, or no data arrives while reading. There is no
	// overall limit, so a slow but moving download still completes.
	stallTimeout = 60 * time.Second
)

var httpClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 30 * time.Second,
		IdleConnTimeout:     90 * time.Second,
	},
}

// Errors a download can fail with, for errors.Is.
var (
	// ErrStalled: the download made no progress for the stall timeout.
	ErrStalled = errors.New("download stalled")
	// ErrTooLarge: the file exceeds its size limit.
	ErrTooLarge = errors.New("file too large")
	// ErrChecksum: the checksum file could not be fetched (also matching
	// ErrStalled or ErrTooLarge where that is the cause), has no SHA-256
	// entry for the file, or the file does not match it. Also: the file does
	// not match BinaryDef.SHA256, or that has no hash for this platform.
	ErrChecksum = errors.New("checksum verification failed")
)

// tempPrefix names binman's staged files, so stale ones can be found.
const tempPrefix = ".binman-"

// body is a response body that fails when it stalls or exceeds its limit.
type body struct {
	io.ReadCloser
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
	limit  int64
	read   int64
	total  int64 // Content-Length, or -1
}

// fetch GETs url with stall detection and a size limit. Errors name url.
func fetch(url string, limit int64) (*body, error) {
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(stallTimeout, cancel)
	fail := func(err error) (*body, error) {
		timer.Stop()
		cancel()
		return nil, fmt.Errorf("failed to download %s: %w", url, err)
	}

	// Each completed step of the request restarts the stall timer, until
	// the response is in; from then on only reads run it. Hooks of
	// background dials may fire after that, hence the lock.
	var mu sync.Mutex
	headersDone := false
	progress := func() {
		mu.Lock()
		if !headersDone {
			timer.Reset(stallTimeout)
		}
		mu.Unlock()
	}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSDone:              func(httptrace.DNSDoneInfo) { progress() },
		ConnectDone:          func(string, string, error) { progress() },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { progress() },
		WroteRequest:         func(httptrace.WroteRequestInfo) { progress() },
		GotFirstResponseByte: progress,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fail(err)
	}
	req.Header.Set("User-Agent", "binman")
	resp, err := httpClient.Do(req)
	mu.Lock()
	headersDone = true
	// Time spent by the caller between reads does not count as a stall.
	timer.Stop()
	mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("%w: no progress for %s", ErrStalled, stallTimeout)
		}
		return fail(err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fail(fmt.Errorf("status %s", resp.Status))
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return fail(fmt.Errorf("%w: %d bytes, more than the %d allowed", ErrTooLarge, resp.ContentLength, limit))
	}
	return &body{ReadCloser: resp.Body, ctx: ctx, cancel: cancel, timer: timer, limit: limit, total: resp.ContentLength}, nil
}

// Read fails if no data arrives for stallTimeout or the body exceeds its
// limit.
func (b *body) Read(p []byte) (int, error) {
	b.timer.Reset(stallTimeout)
	n, err := b.ReadCloser.Read(p)
	b.timer.Stop()
	b.read += int64(n)
	if b.read > b.limit {
		return n, fmt.Errorf("%w: more than the %d bytes allowed", ErrTooLarge, b.limit)
	}
	if err != nil && err != io.EOF && b.ctx.Err() != nil {
		err = fmt.Errorf("%w: no data for %s", ErrStalled, stallTimeout)
	}
	return n, err
}

func (b *body) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}

// httpDownload downloads url to a new temp file in dir, reporting
// progress. Staging next to the target lets the caller install it with an
// atomic rename.
func httpDownload(url, dir string, fn ProgressFunc) (string, error) {
	b, err := fetch(url, maxDownloadSize)
	if err != nil {
		return "", err
	}
	defer b.Close()

	tmpFile, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}

	var reader io.Reader = b
	if fn != nil {
		reader = &progressReader{reader: b, total: b.total, progressFn: fn}
	}
	written, err := io.Copy(tmpFile, reader)
	if err == nil {
		err = tmpFile.Sync()
	}
	if cerr := tmpFile.Close(); err == nil {
		err = cerr
	}
	if err == nil && written == 0 {
		err = fmt.Errorf("downloaded file is empty")
	}
	if err != nil {
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("failed to download %s: %w", url, err)
	}
	return tmpFile.Name(), nil
}

// staleAge is how old a staged file must be before sweepStale removes it;
// a download still in progress in another process is younger.
const staleAge = time.Hour

// sweepStale removes staged files that a killed process left in dir.
func sweepStale(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), tempPrefix) || !e.Type().IsRegular() {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > staleAge {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// installFile renames src over dst, so dst is either the old file or the
// complete new one, and a running process keeps the old file until it
// restarts. src must be on dst's filesystem. The new file keeps the
// permission bits of the file it replaces (0755 if there is none; setuid,
// setgid and sticky are dropped) but is owned by the current user; a
// symlink at dst is replaced, not followed.
func installFile(src, dst string) error {
	mode := os.FileMode(0755)
	if fi, err := os.Lstat(dst); err == nil && fi.Mode().IsRegular() {
		mode = fi.Mode().Perm()
	}
	if err := os.Chmod(src, mode); err != nil {
		return fmt.Errorf("failed to set permissions: %w", err)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("failed to install %s: %w", dst, err)
	}
	if d, err := os.Open(filepath.Dir(dst)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

type progressReader struct {
	reader     io.Reader
	total      int64
	downloaded int64
	progressFn ProgressFunc
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	pr.downloaded += int64(n)
	if pr.progressFn != nil {
		pr.progressFn(pr.downloaded, pr.total)
	}
	return n, err
}
