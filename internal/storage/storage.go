package storage

import (
	"context"
	"io"
)

type Storage interface {
	PutObject(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	Health(ctx context.Context) error
	Close() error
}
