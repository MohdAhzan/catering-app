// Package storage keeps uploaded files: on disk for development, in any
// S3-compatible service (such as Neon Object Storage) in production.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

var ErrNotFound = errors.New("file not found in storage")

// Store saves files under keys the server makes up; callers never pass a key
// that came from a client.
type Store interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	// Permanent is false when a restart of the host may wipe the files.
	Permanent() bool
}

// ── Disk ────────────────────────────────────────────────────────────────────

type Disk struct {
	Dir  string
	Safe bool // the folder survives restarts
}

func (d Disk) path(key string) string { return filepath.Join(d.Dir, filepath.Base(key)) }
func (d Disk) Permanent() bool        { return d.Safe }

func (d Disk) Put(_ context.Context, key, _ string, data []byte) error {
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(d.path(key), data, 0o600)
}

func (d Disk) Get(_ context.Context, key string) (io.ReadCloser, error) {
	f, err := os.Open(d.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

func (d Disk) Delete(_ context.Context, key string) error {
	if err := os.Remove(d.path(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ── S3 ──────────────────────────────────────────────────────────────────────

type S3Config struct{ Endpoint, Region, Bucket, AccessKey, SecretKey string }

type S3 struct {
	c      *s3.Client
	bucket string
}

func NewS3(c S3Config) *S3 {
	return &S3{bucket: c.Bucket, c: s3.New(s3.Options{
		BaseEndpoint: aws.String(c.Endpoint), Region: c.Region, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, ""),
		HTTPClient:  &http.Client{Timeout: 45 * time.Second},
		// Waits longer between tries when the service says it is busy.
		Retryer: retry.NewStandard(func(o *retry.StandardOptions) { o.MaxAttempts, o.MaxBackoff = 4, 5*time.Second }),
		// Newer checksum headers are not understood by every S3 look-alike.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})}
}

func (s *S3) Permanent() bool { return true }

// Prepare makes sure the private bucket exists and that the keys work.
func (s *S3) Prepare(ctx context.Context) error {
	_, err := s.c.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket})
	if missing(err) {
		_, err = s.c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket})
	}
	if err != nil {
		return fmt.Errorf("file storage: %w", err)
	}
	return nil
}

func (s *S3) Put(ctx context.Context, key, contentType string, data []byte) error {
	_, err := s.c.PutObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, ContentType: &contentType,
		ContentLength: aws.Int64(int64(len(data))), Body: bytes.NewReader(data)})
	return err
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	o, err := s.c.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if missing(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return o.Body, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	_, err := s.c.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	return err
}

func missing(err error) bool {
	var a smithy.APIError
	return errors.As(err, &a) && (a.ErrorCode() == "NoSuchKey" || a.ErrorCode() == "NotFound" || a.ErrorCode() == "NoSuchBucket")
}
