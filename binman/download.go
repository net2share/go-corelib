package binman

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Limits for downloads. Variables so tests can lower them.
var (
	// maxDownloadSize caps a download or an extracted binary.
	maxDownloadSize int64 = 512 << 20
	// maxChecksumSize caps a checksum file.
	maxChecksumSize int64 = 1 << 20
	// stallTimeout fails a download when no data arrives for this long,
	// including while waiting for the response. There is no overall limit,
	// so a slow but moving download still completes.
	stallTimeout = 60 * time.Second
)

var httpClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

var errStalled = errors.New("no data received")

// body is a response body that fails when it stalls or exceeds its limit.
type body struct {
	io.ReadCloser
	url    string
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
	limit  int64
	read   int64
	total  int64 // Content-Length, or -1
}

// fetch GETs url with stall detection and a size limit.
func fetch(url string, limit int64) (*body, error) {
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(stallTimeout, cancel)
	fail := func(err error) (*body, error) {
		timer.Stop()
		cancel()
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fail(err)
	}
	req.Header.Set("User-Agent", "binman")
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("%w for %s", errStalled, stallTimeout)
		}
		return fail(fmt.Errorf("failed to download %s: %w", url, err))
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fail(fmt.Errorf("download failed with status %s for %s", resp.Status, url))
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return fail(fmt.Errorf("%s is %d bytes, more than the %d allowed", url, resp.ContentLength, limit))
	}
	return &body{ReadCloser: resp.Body, url: url, ctx: ctx, cancel: cancel, timer: timer, limit: limit, total: resp.ContentLength}, nil
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timer.Reset(stallTimeout)
	}
	b.read += int64(n)
	if b.read > b.limit {
		return n, fmt.Errorf("%s is more than the %d bytes allowed", b.url, b.limit)
	}
	if err != nil && err != io.EOF && b.ctx.Err() != nil {
		err = fmt.Errorf("download of %s stopped: %w for %s", b.url, errStalled, stallTimeout)
	}
	return n, err
}

func (b *body) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}

// httpDownload downloads url to a new temp file in dir (the system temp
// directory if dir is empty), reporting progress. Staging next to the
// target lets the caller install it with an atomic rename.
func httpDownload(url, dir string, fn ProgressFunc) (string, error) {
	b, err := fetch(url, maxDownloadSize)
	if err != nil {
		return "", err
	}
	defer b.Close()

	tmpFile, err := os.CreateTemp(dir, ".binman-*")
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

// installFile makes src executable and renames it over dst, so dst is
// either the old file or the complete new one, and a running process keeps
// the old file until it restarts. src must be on dst's filesystem.
func installFile(src, dst string) error {
	if err := os.Chmod(src, 0755); err != nil {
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
