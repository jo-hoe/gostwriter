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
