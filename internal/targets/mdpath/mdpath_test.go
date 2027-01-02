package mdpath

import (
	"strings"
	"testing"
)

func TestSwapDirExt(t *testing.T) {
	cases := []struct {
		basePath, newDir, newExt, want string
	}{
		{"inbox/foo.md", "originals/", ".pdf", "originals/foo.pdf"},
		{"inbox/2024-note.md", "archive/", ".png", "archive/2024-note.png"},
		{"a/b/c/x.md", "orig/", ".jpg", "orig/x.jpg"},
	}
	for _, c := range cases {
		if got := SwapDirExt(c.basePath, c.newDir, c.newExt); got != c.want {
			t.Errorf("SwapDirExt(%q,%q,%q)=%q want %q", c.basePath, c.newDir, c.newExt, got, c.want)
		}
	}
}

func TestRelLink(t *testing.T) {
	cases := []struct {
		from, to, want string
	}{
		{"inbox/a.md", "originals/a.pdf", "../originals/a.pdf"},
		{"a.md", "originals/a.pdf", "originals/a.pdf"},
		{"inbox/a.md", "inbox/a.pdf", "a.pdf"},
		{"x/y/a.md", "x/orig/a.pdf", "../orig/a.pdf"},
		{"deep/nested/a.md", "originals/a.pdf", "../../originals/a.pdf"},
	}
	for _, c := range cases {
		if got := RelLink(c.from, c.to); got != c.want {
			t.Errorf("RelLink(%q,%q)=%q want %q", c.from, c.to, got, c.want)
		}
	}
}

func TestInjectFrontmatterOriginal(t *testing.T) {
	// No existing frontmatter — minimal block created.
	got := InjectFrontmatterOriginal("# Title\n\nbody", "orig/a.pdf")
	if !strings.HasPrefix(got, "---\noriginal: orig/a.pdf\n---\n\n# Title") {
		t.Errorf("no-FM case:\n%q", got)
	}

	// Existing frontmatter — field appended inside it.
	fm := "---\nsource: x\n---\n\nbody"
	got = InjectFrontmatterOriginal(fm, "orig/a.pdf")
	if !strings.Contains(got, "source: x") || !strings.Contains(got, "original: orig/a.pdf") {
		t.Errorf("existing-FM case field missing:\n%q", got)
	}
	if strings.Count(got, "---") != 2 {
		t.Errorf("existing-FM case should have exactly 2 --- markers:\n%q", got)
	}
	// original field must be inside the frontmatter block (before the second ---)
	closingIdx := strings.Index(got, "\n---\n")
	if closingIdx < 0 {
		closingIdx = strings.Index(got, "\n---")
	}
	if !strings.Contains(got[:closingIdx], "original:") {
		t.Errorf("original field not inside frontmatter block:\n%q", got)
	}
}

// TestInjectFrontmatterOriginalCRLF guards against issue #110: for CRLF
// documents the existing frontmatter block must be detected (not duplicated),
// and the injected field must adopt the block's CRLF newline style.
func TestInjectFrontmatterOriginalCRLF(t *testing.T) {
	// Existing CRLF frontmatter — field appended inside the single block.
	fm := "---\r\nsource: x\r\ntranscriptionDate: 2026-12-27T12:04:28Z\r\n---\r\n\r\n# Title\r\n\r\nbody"
	got := InjectFrontmatterOriginal(fm, "originals/a.jpg")

	// Exactly one block: two "---" fence markers, never four.
	if n := strings.Count(got, "---"); n != 2 {
		t.Fatalf("CRLF existing-FM should have exactly one block (2 fences), got %d:\n%q", n, got)
	}
	// Real fields preserved, original injected, no LF-only duplicate prepended.
	for _, want := range []string{"source: x", "transcriptionDate: 2026-12-27T12:04:28Z", "original: originals/a.jpg"} {
		if !strings.Contains(got, want) {
			t.Fatalf("CRLF existing-FM missing %q:\n%q", want, got)
		}
	}
	// The injected field must use CRLF, matching the block.
	if !strings.Contains(got, "\r\noriginal: originals/a.jpg\r\n") {
		t.Fatalf("injected field should adopt CRLF style:\n%q", got)
	}
	// The original field is inside the block (before the closing fence).
	closing := strings.Index(got, "\r\n---")
	if closing < 0 || !strings.Contains(got[:closing], "original:") {
		t.Fatalf("original field not inside the CRLF frontmatter block:\n%q", got)
	}

	// CRLF document with NO frontmatter — a single block is prepended, not two.
	got = InjectFrontmatterOriginal("# Title\r\n\r\nbody", "orig/a.pdf")
	if n := strings.Count(got, "---"); n != 2 {
		t.Fatalf("CRLF no-FM should prepend exactly one block (2 fences), got %d:\n%q", n, got)
	}
	if !strings.HasPrefix(got, "---\noriginal: orig/a.pdf\n---") {
		t.Fatalf("CRLF no-FM case should prepend a minimal block:\n%q", got)
	}
}

