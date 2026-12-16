package services

import (
	"backend/internal/models"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"golang.org/x/sync/errgroup"
)

var artifactRefPattern = regexp.MustCompile(`^r[1-9][0-9]*_a[1-9][0-9]*$`)

func ValidArtifactRef(ref string) bool {
	return artifactRefPattern.MatchString(ref)
}

type ArtifactStore struct {
	client *s3.Client
	bucket string
}

func NewArtifactStore(client *s3.Client, bucket string) *ArtifactStore {
	return &ArtifactStore{client: client, bucket: bucket}
}

func artifactPrefix(conversationID string) string {
	return "conversations/" + conversationID + "/artifacts/"
}

func (s *ArtifactStore) list(prefix string) *s3.ListObjectsV2Paginator {
	return s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: &s.bucket, Prefix: &prefix,
	})
}

func (s *ArtifactStore) get(ctx context.Context, conversationID, ref string) (json.RawMessage, error) {
	key := artifactPrefix(conversationID) + ref + ".json"
	object, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		var missing *types.NoSuchKey
		if errors.As(err, &missing) {
			return nil, models.ErrNotFound
		}
		return nil, fmt.Errorf("%w: get artifact %s", models.ErrUnavailable, ref)
	}
	defer object.Body.Close()
	body, err := io.ReadAll(object.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: read artifact %s", models.ErrUnavailable, ref)
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("%w: invalid JSON for artifact %s", models.ErrUnavailable, ref)
	}
	return json.RawMessage(body), nil
}

func (s *ArtifactStore) loadConversation(ctx context.Context, conversationID string) (map[string]json.RawMessage, error) {
	artifacts := make(map[string]json.RawMessage)
	prefix := artifactPrefix(conversationID)
	pages := s.list(prefix)
	var mu sync.Mutex
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: list conversation artifacts", models.ErrUnavailable)
		}
		group, readCtx := errgroup.WithContext(ctx)
		group.SetLimit(4)
		for _, object := range page.Contents {
			if readCtx.Err() != nil {
				break
			}
			if object.Key == nil {
				continue
			}
			name, underPrefix := strings.CutPrefix(*object.Key, prefix)
			ref, isJSON := strings.CutSuffix(name, ".json")
			if !underPrefix || !isJSON || !ValidArtifactRef(ref) {
				continue
			}
			group.Go(func() error {
				body, err := s.get(readCtx, conversationID, ref)
				if errors.Is(err, models.ErrNotFound) {
					return fmt.Errorf("%w: listed artifact %s disappeared", models.ErrUnavailable, ref)
				}
				if err != nil {
					return err
				}
				mu.Lock()
				artifacts[ref] = body
				mu.Unlock()
				return nil
			})
		}
		if err := group.Wait(); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return artifacts, nil
}

func (s *ArtifactStore) deleteRun(ctx context.Context, conversationID string, runNumber int64) error {
	prefix := fmt.Sprintf("%sr%d_", artifactPrefix(conversationID), runNumber)
	pages := s.list(prefix)
	var keys []types.ObjectIdentifier
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("%w: list run artifacts for deletion", models.ErrUnavailable)
		}
		for _, object := range page.Contents {
			if object.Key != nil && strings.HasPrefix(*object.Key, prefix) {
				keys = append(keys, types.ObjectIdentifier{Key: object.Key})
			}
		}
	}

	for len(keys) > 0 {
		count := min(1000, len(keys))
		output, err := s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: &s.bucket, Delete: &types.Delete{Objects: keys[:count]},
		})
		if err != nil {
			return fmt.Errorf("%w: delete run artifact batch", models.ErrUnavailable)
		}
		if len(output.Errors) > 0 {
			return fmt.Errorf("%w: S3 reported %d object deletion errors", models.ErrUnavailable, len(output.Errors))
		}
		keys = keys[count:]
	}
	return nil
}
