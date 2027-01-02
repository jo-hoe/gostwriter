// Package b2 implements a Backblaze B2 target using the S3-compatible API.
//
// It uploads the Markdown transcription as a .md object and, when archiving is
// enabled, the original document alongside it. Only the AWS SDK for Go v2 S3
// client is used (no Backblaze-specific SDK), so the target is portable to any
// S3-compatible provider.
package b2

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	appcfg "github.com/jo-hoe/gostwriter/internal/config"
	"github.com/jo-hoe/gostwriter/internal/naming"
	"github.com/jo-hoe/gostwriter/internal/targets"
	"github.com/jo-hoe/gostwriter/internal/targets/mdpath"
)

// contentTypeMarkdown is the MIME type used for uploaded transcriptions.
const contentTypeMarkdown = "text/markdown"

// Target implements targets.Target backed by a B2 (S3-compatible) bucket.
type Target struct {
	name   string
	cfg    appcfg.B2TargetConfig
	client *s3.Client
	namer  naming.FileNamer
}

// New creates a B2 Target. Unless a client is injected via WithS3Client, an
// S3 client is constructed from the config's credentials, region and endpoint.
func New(name string, cfg appcfg.B2TargetConfig, namer naming.FileNamer) (*Target, error) {
	if strings.TrimSpace(cfg.BucketName) == "" {
		return nil, fmt.Errorf("b2 bucketName must not be empty")
	}
	if strings.TrimSpace(cfg.Auth.KeyID) == "" || strings.TrimSpace(cfg.Auth.ApplicationKey) == "" {
		return nil, fmt.Errorf("b2 credentials (keyId/applicationKey) must not be empty")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, fmt.Errorf("b2 region must not be empty")
	}
	return &Target{
		name:   name,
		cfg:    cfg,
		client: newS3Client(cfg),
		namer:  namer,
	}, nil
}

// newS3Client builds an S3 client pointed at the B2 S3-compatible endpoint.
// Path-style addressing is required for B2 and for local test servers.
func newS3Client(cfg appcfg.B2TargetConfig) *s3.Client {
	endpoint := strings.TrimSpace(cfg.EndpointURL)
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://s3.%s.backblazeb2.com", cfg.Region)
	}
	return s3.New(s3.Options{
		Region:       cfg.Region,
		BaseEndpoint: aws.String(endpoint),
		UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(
			cfg.Auth.KeyID, cfg.Auth.ApplicationKey, "",
		),
	})
}

// NewS3Client builds an S3 client for the given B2 config. It is exported so
// the same client can be shared between the target and its collision checker.
func NewS3Client(cfg appcfg.B2TargetConfig) *s3.Client {
	return newS3Client(cfg)
}

// WithS3Client injects a custom S3 client (e.g. pointing at an httptest server)
// and returns the target for chaining. Intended for tests.
func (t *Target) WithS3Client(c *s3.Client) *Target {
	t.client = c
	return t
}

// Name returns the target's registered name.
func (t *Target) Name() string { return t.name }

// Post uploads req.Markdown (and optionally the original document) to the
// configured bucket and returns where it landed.
func (t *Target) Post(ctx context.Context, req targets.TargetRequest) (targets.TargetResult, error) {
	// Resolve object key via the injected naming strategy.
	nr := naming.Request{
		JobID:         req.JobID,
		Timestamp:     req.Timestamp,
		SuggestedSlug: req.SuggestedSlug,
		Metadata:      req.Metadata,
		BasePath:      t.cfg.BasePath,
		Extension:     ".md",
	}
	var key string
	var err error
	if cn, ok := t.namer.(*naming.CollisionNamer); ok {
		key, err = cn.NameWithContext(ctx, nr)
	} else {
		key, err = t.namer.Name(nr)
	}
	if err != nil {
		return targets.TargetResult{}, fmt.Errorf("resolve object key: %w", err)
	}
	key = filepath.ToSlash(key)

	markdown := req.Markdown

	// Optionally archive the original document first, mirroring the GitHub target.
	if t.cfg.Archive.Enabled && req.Original != nil {
		originalKey := mdpath.SwapDirExt(key, t.cfg.Archive.Path, req.Original.Extension)
		if originalKey == key {
			return targets.TargetResult{}, fmt.Errorf("archive original would overwrite transcription at %q: choose a distinct b2.archive.path or a non-Markdown original", key)
		}
		ct := req.Original.MimeType
		if _, err := t.putObject(ctx, originalKey, req.Original.Content, ct); err != nil {
			return targets.TargetResult{}, fmt.Errorf("archive original: %w", err)
		}
		if t.cfg.Archive.LinkInFrontmatter != nil && *t.cfg.Archive.LinkInFrontmatter {
			markdown = mdpath.InjectFrontmatterOriginal(markdown, mdpath.RelLink(key, originalKey))
		}
	}

	out, err := t.putObject(ctx, key, []byte(markdown), contentTypeMarkdown)
	if err != nil {
		return targets.TargetResult{}, fmt.Errorf("put markdown: %w", err)
	}

	return targets.TargetResult{
		TargetName: t.name,
		Location:   fmt.Sprintf("b2:%s/%s", t.cfg.BucketName, key),
		Commit:     objectVersion(out),
	}, nil
}

// putObject uploads content to the given key in the configured bucket.
func (t *Target) putObject(ctx context.Context, key string, content []byte, contentType string) (*s3.PutObjectOutput, error) {
	in := &s3.PutObjectInput{
		Bucket: aws.String(t.cfg.BucketName),
		Key:    aws.String(key),
		Body:   bytes.NewReader(content),
	}
	if strings.TrimSpace(contentType) != "" {
		in.ContentType = aws.String(contentType)
	}
	out, err := t.client.PutObject(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("s3 put object %q: %w", key, err)
	}
	return out, nil
}

// objectVersion returns a stable identifier for an uploaded object: the S3
// VersionId when the bucket is versioned, otherwise the ETag (quotes stripped).
func objectVersion(out *s3.PutObjectOutput) string {
	if out == nil {
		return ""
	}
	if out.VersionId != nil && *out.VersionId != "" {
		return *out.VersionId
	}
	if out.ETag != nil {
		return strings.Trim(*out.ETag, `"`)
	}
	return ""
}
