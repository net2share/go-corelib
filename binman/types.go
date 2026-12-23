// Package binman provides binary management: download, install, update, and version tracking.
package binman

// ArchMapping maps platform identifiers (e.g. "linux/amd64") to replacement strings.
type ArchMapping map[string]string

// BinaryDef defines a downloadable binary.
type BinaryDef struct {
	Name          string
	EnvOverride   string                 // env var to override binary path
	URLPattern    string                 // supports {version}, {os}, {arch}, {ext}
	PinnedVersion string                 // version to install ("latest" = head of release)
	Archive       bool                   // true if download is tar.xz (kept for backward compat)
	ArchiveType   string                 // archive type: "", "tar.xz", "zip" (overrides Archive when set)
	ChecksumURL   string                 // URL pattern for checksum file (empty = skip)
	SHA256        map[string]string      // "os/arch" -> SHA-256 of PinnedVersion's download (an archive as a whole); that version is checked against it, not ChecksumURL
	Platforms     map[string][]string    // os -> []arch; nil = all
	SkipUpdate    bool                   // exclude from update checks
	ArchMappings  map[string]ArchMapping // custom placeholder -> platform mapping
}

// IsArchive returns true if the binary is distributed as an archive.
func (d BinaryDef) IsArchive() bool {
	if d.ArchiveType != "" {
		return true
	}
	return d.Archive
}

// GetArchiveType returns the archive type for extraction dispatch.
func (d BinaryDef) GetArchiveType() string {
	if d.ArchiveType != "" {
		return d.ArchiveType
	}
	if d.Archive {
		return "tar.xz"
	}
	return ""
}

// ProgressFunc reports download progress.
type ProgressFunc func(downloaded, total int64)

// StatusFunc reports status messages.
type StatusFunc func(message string)
