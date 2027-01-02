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
func InjectFrontmatterOriginal(md, link string) string {
	const sep = "---"
	trimmed := strings.TrimLeft(md, "\n")
	if strings.HasPrefix(trimmed, sep+"\n") {
		// Find the closing ---
		rest := trimmed[len(sep)+1:]
		if idx := strings.Index(rest, "\n"+sep); idx >= 0 {
			before := trimmed[:len(sep)+1+idx] // opening --- + fields
			after := rest[idx+1+len(sep):]     // after closing ---
			return before + fmt.Sprintf("\noriginal: %s\n", link) + sep + after
		}
	}
	// No existing frontmatter — prepend a minimal block.
	return fmt.Sprintf("---\noriginal: %s\n---\n\n%s", link, trimmed)
}
