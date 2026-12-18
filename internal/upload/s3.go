package upload

import (
	"bytes"
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

type S3Config struct {
	Endpoint  string `json:"endpoint,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	Region    string `json:"region,omitempty"`
	AccessKey string `json:"-"`
	SecretKey string `json:"-"`
}

var (
	bucketName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,61}[a-zA-Z0-9]$`)
	regionName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func (c S3Config) Valid() bool {
	if !bucketName.MatchString(c.Bucket) || strings.TrimSpace(c.AccessKey) == "" || strings.TrimSpace(c.SecretKey) == "" {
		return false
	}
	if c.Region != "" && !regionName.MatchString(c.Region) {
		return false
	}
	// S3 limits the entire object key to 1,024 UTF-8 bytes.
	if len(ObjectKey(c.Prefix, imageName(uuid.Nil))) > 1024 {
		return false
	}
	for part := range strings.SplitSeq(c.Prefix, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	if c.Endpoint == "" {
		return true // Resolve the regional AWS endpoint through the SDK.
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	return u.Scheme == "https" || (local && u.Scheme == "http")
}

// ObjectKey applies the same prefix rules to previews and actual uploads.
func ObjectKey(prefix, name string) string {
	if prefix = strings.Trim(strings.TrimSpace(prefix), "/"); prefix != "" {
		return prefix + "/" + name
	}
	return name
}

func (s *session) putObject(ctx context.Context, c S3Config) error {
	region := c.Region
	if region == "" {
		region = "us-east-1"
	}
	opts := s3.Options{
		Region:     region,
		HTTPClient: s.client,
		Retryer:    aws.NopRetryer{},
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: c.AccessKey, SecretAccessKey: c.SecretKey}, nil
		}),
		// Some S3-compatible services reject optional AWS checksum headers.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
	}
	if c.Endpoint != "" {
		opts.BaseEndpoint = aws.String(c.Endpoint)
		opts.UsePathStyle = true
	}
	_, err := s3.New(opts).PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.Bucket),
		Key:         aws.String(ObjectKey(c.Prefix, s.name)),
		ContentType: aws.String("image/png"),
		Body:        bytes.NewReader(s.png),
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return ErrFailed
	}
	return nil
}
