package binman

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
)

// bsdLine matches a tagged checksum line: "SHA256 (file) = hash" (BSD,
// sha256sum --tag), "SHA2-256(file)= hash" (openssl dgst) or, without a
// file name, "SHA2-256= hash" (Xray's .dgst files).
var bsdLine = regexp.MustCompile(`^([A-Za-z0-9-]*) ?(?:\((.*)\))? ?= ?([0-9A-Fa-f]+)$`)

// fetchAndVerifyChecksum downloads a checksum file and verifies the target
// file against its SHA-256 entry for expectedFilename. Supported formats: a
// single hash (a per-file .sha256), "hash  file" or "hash *file" lines
// (sha256sum; the file may be a path, and may contain spaces), and tagged
// lines (see bsdLine). An entry for the file by name wins; failing that, an
// entry with no name, or named "-" or "stdin" (a per-file checksum made
// from standard input), is used. Lines in other algorithms or for other
// files are skipped.
func fetchAndVerifyChecksum(checksumURL, filePath, expectedFilename string) error {
	b, err := fetch(checksumURL, maxChecksumSize)
	if err != nil {
		return fmt.Errorf("%w: failed to fetch checksum: %w", ErrChecksum, err)
	}
	defer b.Close()

	named, unnamed := "", ""
	consider := func(name, hash string) {
		if !isSHA256(hash) {
			return
		}
		if name != "" {
			name = path.Base(name)
		}
		switch name {
		case expectedFilename:
			named = hash
		case "", "-", "stdin":
			if unnamed == "" {
				unnamed = hash
			}
		}
	}
	scanner := bufio.NewScanner(b)
	for named == "" && scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if m := bsdLine.FindStringSubmatch(line); m != nil {
			// OpenSSL 1.1 omits the algorithm for stdin: "(stdin)= hash".
			if algo := strings.ReplaceAll(strings.ToUpper(m[1]), "-", ""); algo == "SHA256" || algo == "SHA2256" || algo == "" && m[2] == "stdin" {
				consider(m[2], m[3])
			}
			continue
		}
		hash, name := line, ""
		if i := strings.IndexAny(line, " \t"); i >= 0 {
			hash, name = line[:i], strings.TrimLeft(line[i:], " \t")
		}
		consider(strings.TrimPrefix(name, "*"), hash)
	}
	if named == "" {
		if err := scanner.Err(); err != nil {
			return fmt.Errorf("%w: failed to read checksum file: %w", ErrChecksum, err)
		}
	}
	hash := named
	if hash == "" {
		hash = unnamed
	}
	if hash == "" {
		return fmt.Errorf("%w: no SHA-256 checksum for %s in %s", ErrChecksum, expectedFilename, checksumURL)
	}
	return verifyFileSHA256(filePath, hash)
}

// assetName is the file name a download URL serves, which its checksum
// entry is matched by.
func assetName(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		return path.Base(u.Path)
	}
	return path.Base(rawURL)
}

func isSHA256(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// verifyFileSHA256 computes the SHA256 of a file and compares it to the expected hash.
func verifyFileSHA256(filePath, expectedHash string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file for checksum: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("failed to compute checksum: %w", err)
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedHash) {
		return fmt.Errorf("%w: SHA-256 mismatch: expected %s, got %s", ErrChecksum, expectedHash, actual)
	}

	return nil
}
