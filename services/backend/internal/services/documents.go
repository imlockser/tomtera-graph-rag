package services

import (
	"backend/internal/models"
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrDocumentRange = errors.New("document range not satisfiable")

func (s *ArtifactStore) OpenDocument(ctx context.Context, id string, byteRange *string) (*s3.GetObjectOutput, error) {
	key := "documents/" + id + ".pdf"
	object, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &s.bucket, Key: &key, Range: byteRange,
	})
	if err == nil {
		return object, nil
	}

	var response interface{ HTTPStatusCode() int }
	if errors.As(err, &response) {
		switch response.HTTPStatusCode() {
		case 404:
			return nil, models.ErrNotFound
		case 416:
			meta, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
			if err == nil && meta.ContentLength != nil {
				contentRange := fmt.Sprintf("bytes */%d", *meta.ContentLength)
				return &s3.GetObjectOutput{ContentRange: &contentRange}, ErrDocumentRange
			}
			return nil, ErrDocumentRange
		}
	}
	return nil, fmt.Errorf("%w: get document", models.ErrUnavailable)
}
