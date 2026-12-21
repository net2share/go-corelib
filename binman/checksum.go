package binman

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

// bsdLine matches a tagged checksum line: "SHA256 (file) = hash" (BSD,
// sha256sum --tag), "SHA2-256(file)= hash" (openssl dgst) or, without a
// file name, "SHA2-256= hash" (Xray's .dgst files).
var bsdLine = regexp.MustCompile(`^([A-Za-z0-9-]+) ?(?:\((.*)\))? ?= ?([0-9A-Fa-f]+)$`)

// fetchAndVerifyChecksum downloads a checksum file and verifies the target
// file against its SHA-256 entry for expectedFilename. Lines in other
// algorithms or for other files are skipped. Supported formats: a single
// hash (a per-file .sha256), "hash  file" or "hash *file" lines (sha256sum;
// the file may be a path), and tagged lines (see bsdLine).
func fetchAndVerifyChecksum(checksumURL, filePath, expectedFilename string) error {
	b, err := fetch(checksumURL, maxChecksumSize)
	if err != nil {
		return fmt.Errorf("failed to fetch checksum: %w", err)
	}
	defer b.Close()

	expectedHash := ""
	scanner := bufio.NewScanner(b)
	lineCount := 0
	for scanner.Scan() && expectedHash == "" {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lineCount++

		if m := bsdLine.FindStringSubmatch(line); m != nil {
			algo := strings.ReplaceAll(strings.ToUpper(m[1]), "-", "")
			named := strings.Contains(line, "(")
			if (algo == "SHA256" || algo == "SHA2256") && isSHA256(m[3]) && (!named || path.Base(m[2]) == expectedFilename) {
				expectedHash = m[3]
			}
			continue
		}

		fields := strings.Fields(line)
		switch {
		case len(fields) >= 2:
			name := path.Base(strings.TrimPrefix(fields[len(fields)-1], "*"))
			if name == expectedFilename && isSHA256(fields[0]) {
				expectedHash = fields[0]
			}
		case len(fields) == 1 && lineCount == 1 && isSHA256(fields[0]):
			expectedHash = fields[0]
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to parse checksum file: %w", err)
	}
	if expectedHash == "" {
		return fmt.Errorf("no SHA-256 checksum for %s in %s", expectedFilename, checksumURL)
	}
	return verifyFileSHA256(filePath, expectedHash)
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
		return fmt.Errorf("SHA256 checksum mismatch: expected %s, got %s", expectedHash, actual)
	}

	return nil
}
