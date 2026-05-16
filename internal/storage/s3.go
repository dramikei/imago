package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/dramikei/imago/internal/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Client struct {
	mc              *minio.Client
	bucketOriginals string
	bucketConverted string
}

func New(cfg *config.S3Config) (*Client, error) {
	mc, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	c := &Client{mc: mc, bucketOriginals: cfg.BucketOriginals, bucketConverted: cfg.BucketConverted}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.ensureBucket(ctx, cfg.BucketOriginals, cfg.Region); err != nil {
		return nil, err
	}
	if err := c.ensureBucket(ctx, cfg.BucketConverted, cfg.Region); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) ensureBucket(ctx context.Context, name, region string) error {
	ok, err := c.mc.BucketExists(ctx, name)
	if err != nil {
		return fmt.Errorf("bucket exists %q: %w", name, err)
	}
	if ok {
		return nil
	}
	return c.mc.MakeBucket(ctx, name, minio.MakeBucketOptions{Region: region})
}

func (c *Client) BucketOriginals() string { return c.bucketOriginals }
func (c *Client) BucketConverted() string { return c.bucketConverted }

// PutOriginal uploads to the originals bucket and returns the object key.
func (c *Client) PutOriginal(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := c.mc.PutObject(ctx, c.bucketOriginals, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

func (c *Client) PutConverted(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := c.mc.PutObject(ctx, c.bucketConverted, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

// Get retrieves an object body. Caller must close the reader.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *minio.ObjectInfo, error) {
	obj, err := c.mc.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, nil, err
	}
	info, err := obj.Stat()
	if err != nil {
		obj.Close()
		return nil, nil, err
	}
	return obj, &info, nil
}

// GetBytes reads the entire object into memory. Use only for small objects
// (workers use this for image conversion since images are bounded by upload size).
func (c *Client) GetBytes(ctx context.Context, bucket, key string) ([]byte, error) {
	r, _, err := c.Get(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
