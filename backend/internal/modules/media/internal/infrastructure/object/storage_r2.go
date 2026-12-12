package object

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type R2Store struct {
	bucket string
	client *s3.Client
	signer *s3.PresignClient
}

var errR2Unavailable = errors.New("private storage operation failed")

// NewR2Store uses the configured private S3 API endpoint, including its jurisdiction.
// It never discovers credentials, creates buckets or enables public access.
func NewR2Store(endpoint, bucket, accessKeyID, secretAccessKey string) (*R2Store, error) {
	if !validOrigin(endpoint) || !domain.ValidObjectKey(bucket) || strings.Contains(bucket, "/") || accessKeyID == "" || secretAccessKey == "" {
		return nil, errObjectRequest
	}
	options := s3.Options{
		BaseEndpoint: aws.String(strings.TrimSuffix(endpoint, "/")),
		Region:       "auto",
		UsePathStyle: true,
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: accessKeyID, SecretAccessKey: secretAccessKey}, nil
		}),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	client := s3.New(options)
	return &R2Store{bucket: bucket, client: client, signer: s3.NewPresignClient(client)}, nil
}

func (s *R2Store) SignUpload(ctx context.Context, key, mime string, size int64, expiresAt time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ttl := time.Until(expiresAt).Truncate(time.Second)
	if !domain.ValidUpload(key, mime, size) || ttl < time.Second || ttl > 7*24*time.Hour {
		return "", errObjectRequest
	}
	request, err := s.signer.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &mime, ContentLength: &size,
	}, func(o *s3.PresignOptions) { o.Expires = ttl })
	if err != nil {
		return "", r2Error(ctx, err)
	}
	if request.SignedHeader.Get("Content-Type") != mime ||
		request.SignedHeader.Get("Content-Length") != strconv.FormatInt(size, 10) {
		return "", errR2Unavailable
	}
	return request.URL, nil
}

func (s *R2Store) SignRead(ctx context.Context, key string, expiresAt time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ttl := time.Until(expiresAt)
	if domain.DerivativeLimit(key) == 0 || ttl < time.Second || ttl > readTTL {
		return "", errObjectRequest
	}
	request, err := s.signer.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: &s.bucket, Key: &key, ResponseCacheControl: aws.String("private, no-store"), ResponseContentType: aws.String("image/jpeg"),
	}, func(o *s3.PresignOptions) { o.Expires = ttl.Truncate(time.Second) })
	if err != nil {
		return "", r2Error(ctx, err)
	}
	return request.URL, nil
}

func r2Status(err error) int {
	var response *smithyhttp.ResponseError
	if errors.As(err, &response) {
		return response.HTTPStatusCode()
	}
	return 0
}

// SDK and transport errors can contain request URLs. Only return safe classifications.
func r2Error(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if r2Status(err) == http.StatusNotFound {
		return contract.ErrObjectMissing
	}
	return errR2Unavailable
}

func (s *R2Store) Read(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	if !domain.ValidObjectKey(key) || maxBytes < 0 || maxBytes > storageSizeLimit {
		return nil, errObjectRequest
	}
	obj, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return nil, r2Error(ctx, err)
	}
	defer obj.Body.Close()
	if obj.ContentLength != nil && *obj.ContentLength > maxBytes {
		return nil, contract.ErrObjectTooLarge
	}
	data, err := boundedRead(obj.Body, maxBytes)
	if err != nil && !errors.Is(err, contract.ErrObjectTooLarge) {
		return nil, r2Error(ctx, err)
	}
	return data, err
}

func (s *R2Store) PutImmutable(ctx context.Context, key, mime string, data []byte) error {
	if !domain.ValidObjectKey(key) || strings.HasPrefix(key, "quarantine/") || mime == "" {
		return errObjectRequest
	}
	if int64(len(data)) > storageSizeLimit {
		return contract.ErrObjectTooLarge
	}
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &mime, Body: bytes.NewReader(data),
		IfNoneMatch: aws.String("*"),
	})
	if err == nil {
		return nil
	}
	if r2Status(err) != http.StatusPreconditionFailed {
		return r2Error(ctx, err)
	}
	found, err := s.Read(ctx, key, int64(len(data)))
	if errors.Is(err, contract.ErrObjectTooLarge) || (err == nil && !bytes.Equal(found, data)) {
		return contract.ErrObjectConflict
	}
	return err
}

func (s *R2Store) Delete(ctx context.Context, key string) error {
	if !domain.ValidObjectKey(key) {
		return errObjectRequest
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil && r2Status(err) != http.StatusNotFound {
		return r2Error(ctx, err)
	}
	return nil
}
