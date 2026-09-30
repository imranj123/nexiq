// Package storage keeps media, thumbnails and (later) exports and OTA bundles
// in an S3-compatible bucket: AWS S3, RustFS or MinIO, Cloudflare R2, or
// Google Cloud Storage through its interoperability endpoint.
//
// Two endpoints: the internal one the cloud talks to, and the public one
// that presigned URLs point at, which browsers, phones and screens use. The
// public one is the content domain (a CDN in production): a separate
// registrable domain, never a host under the product's own domain, so a file
// someone uploaded can never run as the product's pages.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// ErrNotFound: no object under that key.
var ErrNotFound = errors.New("storage: not found")

// Config reaches the bucket.
type Config struct {
	// Endpoint is the S3 API the cloud calls, e.g. http://s3:9000; empty
	// means AWS S3 in Region.
	Endpoint string
	// PublicEndpoint is where presigned URLs point; empty means Endpoint.
	PublicEndpoint string
	Region         string
	Bucket         string
	// AccessKey and SecretKey; both empty means the environment's default
	// credentials (workload identity, instance role).
	AccessKey, SecretKey string
	// PathStyle addresses the bucket as endpoint/bucket rather than
	// bucket.endpoint; S3-compatible servers usually need it.
	PathStyle bool
}

// Store is a bucket.
type Store struct {
	c      *s3.Client
	public *s3.PresignClient
	bucket string
	origin string
}

// Object describes a stored object.
type Object struct {
	Key          string
	Size         int64
	ContentType  string
	LastModified time.Time
}

// Part is an uploaded part of a multipart upload.
type Part struct {
	Number int32
	ETag   string
	Size   int64
}

// New connects to cfg's bucket; it makes no request.
func New(cfg Config) (*Store, error) {
	if cfg.Bucket == "" {
		return nil, errors.New("storage: no bucket")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.PublicEndpoint == "" {
		cfg.PublicEndpoint = cfg.Endpoint
	}
	base := aws.Config{
		Region: cfg.Region,
		// Only the checksums S3 requires: S3-compatible servers do not all
		// accept the SDK's default trailing checksums, and a presigned URL
		// must not demand one the uploading browser cannot compute.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	switch {
	case cfg.AccessKey != "" && cfg.SecretKey != "":
		base.Credentials = credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")
	case cfg.AccessKey != "" || cfg.SecretKey != "":
		return nil, errors.New("storage: set both the access key and the secret key, or neither")
	default:
		c, err := defaultCredentials()
		if err != nil {
			return nil, err
		}
		base.Credentials = c
	}
	client := func(endpoint string) *s3.Client {
		return s3.NewFromConfig(base, func(o *s3.Options) {
			if endpoint != "" {
				o.BaseEndpoint = aws.String(endpoint)
			}
			o.UsePathStyle = cfg.PathStyle
		})
	}
	origin, err := publicOrigin(cfg)
	if err != nil {
		return nil, err
	}
	return &Store{c: client(cfg.Endpoint), public: s3.NewPresignClient(client(cfg.PublicEndpoint)), bucket: cfg.Bucket, origin: origin}, nil
}

// Origin is where browsers reach the bucket (scheme://host): the web app's
// Content-Security-Policy allows media from it, and uploads to it.
func (s *Store) Origin() string { return s.origin }

// publicOrigin presigns a throwaway URL, with made-up keys so it needs no
// credentials or network, and keeps its origin: the SDK knows best how a bucket is
// addressed (path style, virtual host, AWS's regional endpoints).
func publicOrigin(cfg Config) (string, error) {
	c := s3.NewPresignClient(s3.New(s3.Options{
		Region:      cfg.Region,
		Credentials: credentials.NewStaticCredentialsProvider("origin", "origin", ""),
		BaseEndpoint: func() *string {
			if cfg.PublicEndpoint == "" {
				return nil
			}
			return aws.String(cfg.PublicEndpoint)
		}(),
		UsePathStyle: cfg.PathStyle,
	}))
	req, err := c.PresignGetObject(context.Background(), &s3.GetObjectInput{Bucket: aws.String(cfg.Bucket), Key: aws.String("origin")})
	if err != nil {
		return "", fmt.Errorf("storage: public endpoint: %w", err)
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		return "", fmt.Errorf("storage: public endpoint: %w", err)
	}
	return u.Scheme + "://" + u.Host, nil
}

// Bucket names the bucket.
func (s *Store) Bucket() string { return s.bucket }

// Check reaches the bucket (readiness).
func (s *Store) Check(ctx context.Context) error {
	_, err := s.c.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket})
	if err != nil {
		return fmt.Errorf("storage: bucket %s: %w", s.bucket, err)
	}
	return nil
}

// EnsureBucket creates the bucket if it is missing, with CORS for browser
// uploads from origins. Development only: elsewhere the bucket, its CORS and
// its lifecycle rules are infrastructure (deploy/README.md).
func (s *Store) EnsureBucket(ctx context.Context, origins []string) error {
	if s.Check(ctx) != nil {
		if _, err := s.c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket}); err != nil {
			var owned *types.BucketAlreadyOwnedByYou
			if !errors.As(err, &owned) {
				return fmt.Errorf("storage: create bucket %s: %w", s.bucket, err)
			}
		}
	}
	if len(origins) == 0 {
		return nil
	}
	_, err := s.c.PutBucketCors(ctx, &s3.PutBucketCorsInput{Bucket: &s.bucket, CORSConfiguration: &types.CORSConfiguration{
		CORSRules: []types.CORSRule{{
			AllowedOrigins: origins,
			AllowedMethods: []string{http.MethodGet, http.MethodPut, http.MethodHead},
			AllowedHeaders: []string{"*"},
			ExposeHeaders:  []string{"ETag"},
			MaxAgeSeconds:  aws.Int32(3600),
		}},
	}})
	if err != nil {
		// Some S3-compatible servers configure CORS elsewhere; uploads from
		// the browser then fail visibly, which is what the logs will say.
		return fmt.Errorf("storage: bucket CORS: %w", err)
	}
	return nil
}

// ---- multipart uploads, straight from the client --------------------------------

// CreateMultipart starts an upload to key.
func (s *Store) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	out, err := s.c.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: &s.bucket, Key: &key, ContentType: nonEmpty(contentType),
	})
	if err != nil {
		return "", fmt.Errorf("storage: create upload: %w", err)
	}
	return aws.ToString(out.UploadId), nil
}

// PresignPart signs a PUT of part n on the public endpoint. The length is
// not part of the signature: a phone's fetch does not send the Content-Length
// the signer would have required, and storage answers 403.
func (s *Store) PresignPart(ctx context.Context, key, uploadID string, n int32, _ int64, ttl time.Duration) (string, error) {
	req, err := s.public.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket: &s.bucket, Key: &key, UploadId: &uploadID, PartNumber: aws.Int32(n),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage: sign part %d: %w", n, err)
	}
	return req.URL, nil
}

// ListParts lists what has been uploaded so far.
func (s *Store) ListParts(ctx context.Context, key, uploadID string) ([]Part, error) {
	var parts []Part
	p := s3.NewListPartsPaginator(s.c, &s3.ListPartsInput{Bucket: &s.bucket, Key: &key, UploadId: &uploadID})
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("storage: list parts: %w", notFound(err))
		}
		for _, pt := range page.Parts {
			parts = append(parts, Part{Number: aws.ToInt32(pt.PartNumber), ETag: aws.ToString(pt.ETag), Size: aws.ToInt64(pt.Size)})
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Number < parts[j].Number })
	return parts, nil
}

// CompleteMultipart joins parts into the object.
func (s *Store) CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error {
	done := make([]types.CompletedPart, len(parts))
	for i, p := range parts {
		done[i] = types.CompletedPart{PartNumber: aws.Int32(p.Number), ETag: aws.String(p.ETag)}
	}
	_, err := s.c.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: &s.bucket, Key: &key, UploadId: &uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: done},
	})
	if err != nil {
		return fmt.Errorf("storage: complete upload: %w", notFound(err))
	}
	return nil
}

// AbortMultipart drops an upload and its parts. An upload already gone is
// not an error.
func (s *Store) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := s.c.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &s.bucket, Key: &key, UploadId: &uploadID})
	if err != nil && !errors.Is(notFound(err), ErrNotFound) {
		return fmt.Errorf("storage: abort upload: %w", err)
	}
	return nil
}

// ---- objects --------------------------------------------------------------------

// Head describes the object at key.
func (s *Store) Head(ctx context.Context, key string) (Object, error) {
	out, err := s.c.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return Object{}, fmt.Errorf("storage: head %s: %w", key, notFound(err))
	}
	return Object{Key: key, Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType), LastModified: aws.ToTime(out.LastModified)}, nil
}

// Get streams the object at key.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	out, err := s.c.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return nil, 0, fmt.Errorf("storage: get %s: %w", key, notFound(err))
	}
	return out.Body, aws.ToInt64(out.ContentLength), nil
}

// Put stores size bytes from r at key. r should be a file: the SDK seeks it
// to sign the request.
func (s *Store) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.c.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, Body: r, ContentLength: aws.Int64(size), ContentType: nonEmpty(contentType),
	})
	if err != nil {
		return fmt.Errorf("storage: put %s: %w", key, err)
	}
	return nil
}

// Copy copies an object inside the bucket (at most 5 GB, S3's limit for one
// copy; uploads are capped below it).
func (s *Store) Copy(ctx context.Context, from, to, contentType string) error {
	src := s.bucket + "/" + from
	in := &s3.CopyObjectInput{Bucket: &s.bucket, Key: &to, CopySource: &src}
	if contentType != "" {
		in.ContentType, in.MetadataDirective = &contentType, types.MetadataDirectiveReplace
	}
	if _, err := s.c.CopyObject(ctx, in); err != nil {
		return fmt.Errorf("storage: copy %s to %s: %w", from, to, notFound(err))
	}
	return nil
}

// Delete removes objects; missing ones are fine.
func (s *Store) Delete(ctx context.Context, keys ...string) error {
	for len(keys) > 0 {
		n := min(len(keys), 1000)
		ids := make([]types.ObjectIdentifier, n)
		for i, k := range keys[:n] {
			ids[i] = types.ObjectIdentifier{Key: aws.String(k)}
		}
		out, err := s.c.DeleteObjects(ctx, &s3.DeleteObjectsInput{Bucket: &s.bucket, Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)}})
		if err != nil {
			return fmt.Errorf("storage: delete: %w", err)
		}
		for _, e := range out.Errors {
			if aws.ToString(e.Code) != "NoSuchKey" {
				return fmt.Errorf("storage: delete %s: %s", aws.ToString(e.Key), aws.ToString(e.Message))
			}
		}
		keys = keys[n:]
	}
	return nil
}

// List calls fn for every object under prefix, in key order.
func (s *Store) List(ctx context.Context, prefix string, fn func(Object) error) error {
	p := s3.NewListObjectsV2Paginator(s.c, &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix})
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("storage: list %s: %w", prefix, err)
		}
		for _, o := range page.Contents {
			if err := fn(Object{Key: aws.ToString(o.Key), Size: aws.ToInt64(o.Size), LastModified: aws.ToTime(o.LastModified)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// PresignGet signs a GET of key on the public endpoint. A non-empty
// filename makes browsers download it under that name.
func (s *Store) PresignGet(ctx context.Context, key string, ttl time.Duration, filename string) (string, error) {
	in := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}
	if filename != "" {
		in.ResponseContentDisposition = aws.String(`attachment; filename="` + strings.NewReplacer(`"`, "", "\\", "", "\r", "", "\n", "").Replace(filename) + `"`)
	}
	req, err := s.public.PresignGetObject(ctx, in, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage: sign get %s: %w", key, err)
	}
	return req.URL, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// notFound maps the several ways S3 says "no such thing" to ErrNotFound.
func notFound(err error) error {
	var nk *types.NoSuchKey
	var nu *types.NoSuchUpload
	var nf *types.NotFound
	if errors.As(err, &nk) || errors.As(err, &nu) || errors.As(err, &nf) {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	var api smithy.APIError
	if errors.As(err, &api) {
		switch api.ErrorCode() {
		case "NoSuchKey", "NoSuchUpload", "NotFound", "404":
			return fmt.Errorf("%w: %w", ErrNotFound, err)
		}
	}
	return err
}
