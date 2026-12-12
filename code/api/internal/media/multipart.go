package media

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// --- Multipart upload and object inspection (video bucket) ---

var ErrObjectNotFound = errors.New("media: object not found")

type CompletedPart struct {
	PartNumber int32
	ETag       string
}

const presignPartTTL = time.Hour

func (c *Client) videoReady() error {
	if c.videoBucket == "" || c.s3 == nil {
		return ErrNotConfigured
	}
	return nil
}

func (c *Client) CreateVideoMultipart(ctx context.Context, objectKey, contentType string) (string, error) {
	if err := c.videoReady(); err != nil {
		return "", err
	}
	out, err := c.s3.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(c.videoBucket),
		Key:         aws.String(objectKey),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", err
	}
	return aws.ToString(out.UploadId), nil
}

func (c *Client) PresignVideoPart(ctx context.Context, objectKey, uploadID string, partNumber int32) (string, time.Time, error) {
	if err := c.videoReady(); err != nil {
		return "", time.Time{}, err
	}
	req, err := s3.NewPresignClient(c.s3).PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(c.videoBucket),
		Key:        aws.String(objectKey),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(partNumber),
	}, s3.WithPresignExpires(presignPartTTL))
	if err != nil {
		return "", time.Time{}, err
	}
	return req.URL, time.Now().Add(presignPartTTL), nil
}

func (c *Client) CompleteVideoMultipart(ctx context.Context, objectKey, uploadID string, parts []CompletedPart) error {
	if err := c.videoReady(); err != nil {
		return err
	}
	completed := make([]types.CompletedPart, len(parts))
	for i, p := range parts {
		completed[i] = types.CompletedPart{PartNumber: aws.Int32(p.PartNumber), ETag: aws.String(p.ETag)}
	}
	_, err := c.s3.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:          aws.String(c.videoBucket),
		Key:             aws.String(objectKey),
		UploadId:        aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: completed},
	})
	return err
}

func (c *Client) AbortVideoMultipart(ctx context.Context, objectKey, uploadID string) error {
	if err := c.videoReady(); err != nil {
		return err
	}
	_, err := c.s3.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(c.videoBucket),
		Key:      aws.String(objectKey),
		UploadId: aws.String(uploadID),
	})
	return err
}

func (c *Client) VideoObjectSize(ctx context.Context, objectKey string) (int64, error) {
	if err := c.videoReady(); err != nil {
		return 0, err
	}
	out, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.videoBucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		var notFound *types.NotFound
		if errors.As(err, &notFound) {
			return 0, ErrObjectNotFound
		}
		return 0, err
	}
	return aws.ToInt64(out.ContentLength), nil
}
