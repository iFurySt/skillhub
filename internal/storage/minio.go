package storage

import (
	"context"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/ifuryst/skillhub/internal/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type MinIOStorage struct {
	client *minio.Client
	bucket string
}

func NewMinIOStorage(cfg config.Config) (*MinIOStorage, error) {
	endpoint := strings.TrimSpace(cfg.StorageEndpoint)
	useSSL := cfg.StorageUseSSL
	if parsed, err := url.Parse(endpoint); err == nil && parsed.Host != "" {
		endpoint = parsed.Host
		useSSL = parsed.Scheme == "https"
	}

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.StorageAccessKey, cfg.StorageSecretKey, ""),
		Secure: useSSL,
		Region: cfg.StorageRegion,
	})
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	var lastErr error
	for range 30 {
		exists, err := client.BucketExists(ctx, cfg.StorageBucket)
		if err == nil {
			if !exists {
				if err := client.MakeBucket(ctx, cfg.StorageBucket, minio.MakeBucketOptions{Region: cfg.StorageRegion}); err != nil && !bucketAlreadyOwned(err) {
					lastErr = err
					time.Sleep(2 * time.Second)
					continue
				}
			}
			lastErr = nil
			break
		}
		lastErr = err
		time.Sleep(2 * time.Second)
	}
	if lastErr != nil {
		return nil, lastErr
	}

	return &MinIOStorage{client: client, bucket: cfg.StorageBucket}, nil
}

func (m *MinIOStorage) PutObject(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := m.client.PutObject(ctx, m.bucket, key, body, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

func (m *MinIOStorage) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	object, err := m.client.GetObject(ctx, m.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := object.Stat(); err != nil {
		_ = object.Close()
		return nil, err
	}
	return object, nil
}

func (m *MinIOStorage) Health(ctx context.Context) error {
	_, err := m.client.BucketExists(ctx, m.bucket)
	return err
}

func (m *MinIOStorage) Close() error {
	return nil
}

func bucketAlreadyOwned(err error) bool {
	var response minio.ErrorResponse
	if errors.As(err, &response) {
		return response.Code == "BucketAlreadyOwnedByYou" || response.Code == "BucketAlreadyExists"
	}
	return false
}
