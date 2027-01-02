package b2

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	appcfg "github.com/jo-hoe/gostwriter/internal/config"
	"github.com/jo-hoe/gostwriter/internal/naming"
	"github.com/jo-hoe/gostwriter/internal/targets"
)

const testBucket = "letters"

// stubNamer returns a fixed key regardless of the request.
type stubNamer struct{ key string }

func (s *stubNamer) Name(_ naming.Request) (string, error) { return s.key, nil }

func boolPtr(b bool) *bool { return &b }

// recordedPut captures a PutObject call made against the fake S3 server.
type recordedPut struct {
	Path        string
	Body        string
	ContentType string
}

// fakeS3 is a minimal S3-compatible server supporting PutObject and HeadObject.
// headStatus controls the HTTP status returned for HEAD requests.
type fakeS3 struct {
	mu         sync.Mutex
	puts       []recordedPut
	headStatus int  // status code for HEAD; 0 => 404
	putStatus  int  // status code for PUT; 0 => 200
	etag       string
}

func (f *fakeS3) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			status := f.headStatus
			if status == 0 {
				status = http.StatusNotFound
			}
			w.WriteHeader(status)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			_ = r.Body.Close()
			f.mu.Lock()
			f.puts = append(f.puts, recordedPut{
				Path:        r.URL.Path,
				Body:        string(body),
				ContentType: r.Header.Get("Content-Type"),
			})
			f.mu.Unlock()
			etag := f.etag
			if etag == "" {
				etag = "abc123"
			}
			status := f.putStatus
			if status == 0 {
				status = http.StatusOK
			}
			w.Header().Set("ETag", `"`+etag+`"`)
			w.WriteHeader(status)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
}

func (f *fakeS3) recorded() []recordedPut {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedPut, len(f.puts))
	copy(out, f.puts)
	return out
}

// testClient builds an S3 client pointed at the given test server URL, using
// path-style addressing so requests land at /{bucket}/{key}.
func testClient(url string) *s3.Client {
	return s3.New(s3.Options{
		Region:       "us-test-001",
		BaseEndpoint: aws.String(url),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})
}

func testConfig(archiveEnabled bool) appcfg.B2TargetConfig {
	cfg := appcfg.B2TargetConfig{
		Enabled:        true,
		BucketName:     testBucket,
		Region:         "us-test-001",
		BasePath:       "inbox/",
		NamingStrategy: "template",
		Auth:           appcfg.B2AuthConfig{KeyID: "key", ApplicationKey: "secret"},
	}
	if archiveEnabled {
		cfg.Archive = appcfg.ArchiveConfig{Enabled: true, Path: "originals/", LinkInFrontmatter: boolPtr(false)}
	}
	return cfg
}

func newTestTarget(t *testing.T, cfg appcfg.B2TargetConfig, key string, client *s3.Client) *Target {
	t.Helper()
	tg, err := New("b2", cfg, &stubNamer{key: key})
	if err != nil {
		t.Fatalf("New b2 target: %v", err)
	}
	return tg.WithS3Client(client)
}

func TestName(t *testing.T) {
	srv := httptest.NewServer((&fakeS3{}).handler())
	defer srv.Close()
	tg := newTestTarget(t, testConfig(false), "inbox/job.md", testClient(srv.URL))
	if tg.Name() != "b2" {
		t.Fatalf("Name()=%q want b2", tg.Name())
	}
}

func TestPost_TranscriptionOnly(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	tg := newTestTarget(t, testConfig(false), "inbox/job-xyz.md", testClient(srv.URL))
	res, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title\n\nbody",
		Timestamp: time.Now().UTC(),
		Original:  &targets.OriginalDocument{Content: []byte("%PDF"), Extension: ".pdf", MimeType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	puts := f.recorded()
	if len(puts) != 1 {
		t.Fatalf("expected 1 PUT (archive disabled), got %d: %+v", len(puts), puts)
	}
	if !strings.HasSuffix(puts[0].Path, "/"+testBucket+"/inbox/job-xyz.md") {
		t.Fatalf("unexpected key path: %s", puts[0].Path)
	}
	if puts[0].ContentType != contentTypeMarkdown {
		t.Fatalf("content type=%q want %q", puts[0].ContentType, contentTypeMarkdown)
	}
	if res.Location != "b2:"+testBucket+"/inbox/job-xyz.md" {
		t.Fatalf("Location=%q", res.Location)
	}
	if res.Commit != "abc123" {
		t.Fatalf("Commit=%q want abc123 (etag without quotes)", res.Commit)
	}
	if res.TargetName != "b2" {
		t.Fatalf("TargetName=%q", res.TargetName)
	}
}

func TestPost_ArchiveEnabled_OrderAndLink(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	cfg := testConfig(true)
	cfg.Archive.LinkInFrontmatter = boolPtr(true)
	tg := newTestTarget(t, cfg, "inbox/job-xyz.md", testClient(srv.URL))

	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title\n\nbody",
		Timestamp: time.Now().UTC(),
		Original:  &targets.OriginalDocument{Content: []byte("%PDF"), Extension: ".pdf", MimeType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	puts := f.recorded()
	if len(puts) != 2 {
		t.Fatalf("expected 2 PUTs (original then transcription), got %d", len(puts))
	}
	// Original uploaded first.
	if !strings.HasSuffix(puts[0].Path, "/originals/job-xyz.pdf") {
		t.Fatalf("first PUT should be the original, got: %s", puts[0].Path)
	}
	if puts[0].ContentType != "application/pdf" {
		t.Fatalf("original content type=%q want application/pdf", puts[0].ContentType)
	}
	// Transcription uploaded second, with injected frontmatter link.
	if !strings.HasSuffix(puts[1].Path, "/inbox/job-xyz.md") {
		t.Fatalf("second PUT should be the transcription, got: %s", puts[1].Path)
	}
	if !strings.Contains(puts[1].Body, "original: ../originals/job-xyz.pdf") {
		t.Fatalf("transcription frontmatter missing original link:\n%s", puts[1].Body)
	}
}

func TestPost_ArchiveDisabled_OriginalPresent(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	tg := newTestTarget(t, testConfig(false), "inbox/job-xyz.md", testClient(srv.URL))
	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title",
		Timestamp: time.Now().UTC(),
		Original:  &targets.OriginalDocument{Content: []byte("%PDF"), Extension: ".pdf", MimeType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if puts := f.recorded(); len(puts) != 1 {
		t.Fatalf("archive disabled: expected 1 PUT, got %d", len(puts))
	}
}

func TestPost_ArchiveEnabled_NilOriginal(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	tg := newTestTarget(t, testConfig(true), "inbox/job-xyz.md", testClient(srv.URL))
	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title",
		Timestamp: time.Now().UTC(),
		Original:  nil,
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if puts := f.recorded(); len(puts) != 1 {
		t.Fatalf("nil original: expected 1 PUT, got %d", len(puts))
	}
}

func TestPost_ExistingFrontmatterPreserved(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	cfg := testConfig(true)
	cfg.Archive.LinkInFrontmatter = boolPtr(true)
	tg := newTestTarget(t, cfg, "inbox/job-xyz.md", testClient(srv.URL))

	existing := "---\nsource: scan.png\n---\n\n# Title\n\nbody"
	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  existing,
		Timestamp: time.Now().UTC(),
		Original:  &targets.OriginalDocument{Content: []byte("%PDF"), Extension: ".pdf", MimeType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	md := f.recorded()[1].Body
	if !strings.Contains(md, "source: scan.png") {
		t.Fatalf("existing frontmatter not preserved:\n%s", md)
	}
	if !strings.Contains(md, "original: ../originals/job-xyz.pdf") {
		t.Fatalf("original link not injected into existing frontmatter:\n%s", md)
	}
	if strings.Count(md, "---") != 2 {
		t.Fatalf("expected a single frontmatter block:\n%s", md)
	}
}

func TestPost_PutError(t *testing.T) {
	f := &fakeS3{putStatus: http.StatusForbidden}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	tg := newTestTarget(t, testConfig(false), "inbox/job-xyz.md", testClient(srv.URL))
	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title",
		Timestamp: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected error from non-2xx PutObject response")
	}
}

func TestPost_ArchiveMarkdownOriginalRejected(t *testing.T) {
	f := &fakeS3{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	// Co-locate originals with the transcription; a .md original would collide.
	cfg := testConfig(true)
	cfg.Archive.Path = "inbox/"
	tg := newTestTarget(t, cfg, "inbox/job-xyz.md", testClient(srv.URL))

	_, err := tg.Post(context.Background(), targets.TargetRequest{
		JobID:     "job-xyz",
		Markdown:  "# Title",
		Timestamp: time.Now().UTC(),
		Original:  &targets.OriginalDocument{Content: []byte("# raw"), Extension: ".md"},
	})
	if err == nil {
		t.Fatal("expected error when archiving a .md original into the transcription folder")
	}
	if puts := f.recorded(); len(puts) != 0 {
		t.Fatalf("no PUT should occur on collision, got %d", len(puts))
	}
}

func TestB2PathChecker(t *testing.T) {
	// HeadObject returns 200 => exists.
	f := &fakeS3{headStatus: http.StatusOK}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	checker := naming.NewB2PathChecker(testClient(srv.URL), testBucket)
	exists, err := checker.Exists(context.Background(), "inbox/a.md")
	if err != nil {
		t.Fatalf("Exists (200): %v", err)
	}
	if !exists {
		t.Fatal("expected exists=true for HTTP 200")
	}

	// HeadObject returns 404 => does not exist.
	f2 := &fakeS3{headStatus: http.StatusNotFound}
	srv2 := httptest.NewServer(f2.handler())
	defer srv2.Close()
	checker2 := naming.NewB2PathChecker(testClient(srv2.URL), testBucket)
	exists, err = checker2.Exists(context.Background(), "inbox/a.md")
	if err != nil {
		t.Fatalf("Exists (404): %v", err)
	}
	if exists {
		t.Fatal("expected exists=false for HTTP 404")
	}
}
