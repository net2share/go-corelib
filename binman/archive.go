package binman

import (
	"archive/tar"
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ulikunitz/xz"
)

// extractTarXz extracts binaryName from a tar.xz archive into a temp file
// in dir, returning its path.
func extractTarXz(archivePath, binaryName, dir string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", fmt.Errorf("failed to open archive: %w", err)
	}
	defer f.Close()

	xzReader, err := xz.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("failed to create xz reader: %w", err)
	}

	tarReader := tar.NewReader(xzReader)

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("failed to read tar entry: %w", err)
		}

		entryName := filepath.Base(header.Name)
		if entryName == binaryName && header.Typeflag == tar.TypeReg {
			return extractTo(dir, tarReader)
		}
	}

	return "", fmt.Errorf("binary '%s' not found in archive", binaryName)
}

// extractZip extracts binaryName from a ZIP archive into a temp file in
// dir, returning its path.
func extractZip(archivePath, binaryName, dir string) (string, error) {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("failed to open zip archive: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		if !f.Mode().IsRegular() {
			continue
		}

		entryName := filepath.Base(f.Name)
		if entryName == binaryName {
			rc, err := f.Open()
			if err != nil {
				return "", fmt.Errorf("failed to open zip entry: %w", err)
			}
			defer rc.Close()

			return extractTo(dir, rc)
		}
	}

	return "", fmt.Errorf("binary '%s' not found in zip archive", binaryName)
}

// extractTo copies an archive entry to a new temp file in dir, refusing
// entries larger than maxDownloadSize.
func extractTo(dir string, r io.Reader) (string, error) {
	tmpFile, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	n, err := io.Copy(tmpFile, io.LimitReader(r, maxDownloadSize+1))
	if err == nil && n > maxDownloadSize {
		err = fmt.Errorf("%w: more than the %d bytes allowed", ErrTooLarge, maxDownloadSize)
	}
	if err == nil {
		err = tmpFile.Sync()
	}
	if cerr := tmpFile.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("failed to extract binary: %w", err)
	}
	return tmpFile.Name(), nil
}
