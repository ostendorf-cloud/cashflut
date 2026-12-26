// SPDX-License-Identifier: Elastic-2.0

package filestore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The time of one call of the store.
const (
	transferTimeout = 60 * time.Second
	checkTimeout    = 10 * time.Second
)

// S3Options name a bucket without versioning.
type S3Options struct {
	// Endpoint is the address of the store, for example "https://s3.example.com".
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     secret.String
}

// S3 keeps objects in a bucket.
type S3 struct {
	client *minio.Client
	bucket string
}

var _ Store = (*S3)(nil)

// NewS3 makes the client. It does not call the store.
func NewS3(o S3Options) (*S3, error) {
	u, err := url.Parse(o.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("the endpoint of the file store is no address")
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(o.AccessKey.Reveal(), o.SecretKey.Reveal(), ""),
		Secure: u.Scheme == "https",
		Region: o.Region,
		// Path style works with every store, also with one that has no name per bucket.
		BucketLookup: minio.BucketLookupPath,
		MaxRetries:   1,
		// The client asks for it before it sends a checksum header.
		TrailingHeaders: true,
	})
	if err != nil {
		return nil, fmt.Errorf("make the client of the file store: %w", err)
	}
	return &S3{client: client, bucket: o.Bucket}, nil
}

// cause drops the address of a failed request, so that no log line holds the endpoint.
func cause(err error) error {
	var request *url.Error
	if errors.As(err, &request) {
		return request.Err
	}
	return err
}

// Put implements Store: one request with the checksum of the body.
func (s *S3) Put(ctx context.Context, key string, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	sum := sha256.Sum256(body)
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType:      "application/octet-stream",
		DisableMultipart: true,
		// The checksum header covers the body, so the body is not signed a second time.
		DisableContentSha256: true,
		UserMetadata:         map[string]string{"x-amz-checksum-sha256": base64.StdEncoding.EncodeToString(sum[:])},
	})
	if err != nil {
		return fmt.Errorf("upload to the file store: %w", cause(err))
	}
	return nil
}

// Get implements Store.
func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, readError(err)
	}
	defer func() { _ = object.Close() }()
	data, err := io.ReadAll(io.LimitReader(object, maxObject))
	if err != nil {
		return nil, readError(err)
	}
	return data, nil
}

func readError(err error) error {
	if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
		return ErrNotFound
	}
	return fmt.Errorf("read from the file store: %w", cause(err))
}

// Delete implements Store.
func (s *S3) Delete(ctx context.Context, key string) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		return fmt.Errorf("delete from the file store: %w", cause(err))
	}
	return nil
}

// Check implements Store. A store that does not know the call for versioning has none.
func (s *S3) Check(ctx context.Context) (State, string) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	versioning, err := s.client.GetBucketVersioning(ctx, s.bucket)
	if err != nil {
		response := minio.ToErrorResponse(err)
		if response.Code != "NotImplemented" && response.StatusCode != http.StatusNotImplemented {
			// Without the answer, versioning cannot be ruled out. A store that did not answer
			// has no code.
			return Unreachable, response.Code
		}
	}
	if versioning.Enabled() {
		return Versioned, ""
	}
	return Ready, ""
}
