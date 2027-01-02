// Package mdpath provides path and Markdown frontmatter helpers shared by
// output targets. The helpers operate on slash-separated, root-relative paths
// so they behave identically across targets (GitHub repositories, S3 buckets).
package mdpath

import (
	"fmt"
	"path"
	"strings"
)

// SwapDirExt derives a sibling path from a base path by replacing its directory
// prefix with newDir and its extension with newExt. All paths are
// slash-separated.
func SwapDirExt(basePath, newDir, newExt string) string {
	base := path.Base(basePath)
	stem := strings.TrimSuffix(base, path.Ext(base))
	return path.Join(newDir, stem+newExt)
}

// RelLink returns a relative link from fromFile to toFile, both root-relative
// slash-separated paths, usable as a Markdown link target.
func RelLink(fromFile, toFile string) string {
	fromDir := path.Dir(fromFile)
	if fromDir == "." {
		fromDir = ""
	}
	fromParts := splitPath(fromDir)
	toParts := splitPath(toFile)

	i := 0
	for i < len(fromParts) && i < len(toParts)-1 && fromParts[i] == toParts[i] {
		i++
	}

	var out []string
	for range fromParts[i:] {
		out = append(out, "..")
	}
	out = append(out, toParts[i:]...)
	return path.Join(out...)
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// InjectFrontmatterOriginal adds an `original` field to the YAML frontmatter of
// the Markdown document pointing to the archived original via a relative link.
// If the document already starts with a frontmatter block (---…---) the field
// is appended inside it; otherwise a minimal block is prepended.
//
// Both LF and CRLF line endings are handled: an existing block opened with
// "---\n" or "---\r\n" is detected, and the injected field adopts the block's
// own newline style so the document's line endings stay consistent.
func InjectFrontmatterOriginal(md, link string) string {
	const sep = "---"
	trimmed := strings.TrimLeft(md, "\r\n")

	// An opening fence is "---" followed by its line ending. Detect the newline
	// style (CRLF or LF) so the injected field and any prepended block match it.
	var nl string
	switch {
	case strings.HasPrefix(trimmed, sep+"\r\n"):
		nl = "\r\n"
	case strings.HasPrefix(trimmed, sep+"\n"):
		nl = "\n"
	}

	if nl != "" {
		// Find the closing fence: a line ending followed by "---".
		rest := trimmed[len(sep)+len(nl):]
		if idx := strings.Index(rest, nl+sep); idx >= 0 {
			before := trimmed[:len(sep)+len(nl)+idx] // opening fence + fields
			after := rest[idx+len(nl)+len(sep):]     // after closing ---
			return before + nl + "original: " + link + nl + sep + after
		}
	}
	// No existing frontmatter — prepend a minimal block using LF.
	return fmt.Sprintf("---\noriginal: %s\n---\n\n%s", link, trimmed)
}

