package naming

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// B2PathChecker checks whether an object key already exists in an S3-compatible
// bucket (such as Backblaze B2) by issuing a HeadObject request.
type B2PathChecker struct {
	client *s3.Client
	bucket string
}

// NewB2PathChecker creates a B2PathChecker for the given bucket and client.
func NewB2PathChecker(client *s3.Client, bucket string) *B2PathChecker {
	return &B2PathChecker{client: client, bucket: bucket}
}

// Exists reports whether key already exists in the bucket. A missing object
// (HTTP 404 / NoSuchKey / NotFound) yields (false, nil); other errors are
// returned.
func (c *B2PathChecker) Exists(ctx context.Context, key string) (bool, error) {
	_, err := c.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err == nil {
		return true, nil
	}
	var nsk *types.NoSuchKey
	var nf *types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return false, nil
	}
	return false, fmt.Errorf("head object %q: %w", key, err)
}
