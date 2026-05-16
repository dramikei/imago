// Package activities holds Temporal activity implementations.
package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/ent"
	entjob "github.com/dramikei/imago/internal/ent/job"
	"github.com/dramikei/imago/internal/mongox"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/storage"
	"github.com/google/uuid"
	"github.com/h2non/bimg"
)

// Activities groups every activity exposed to the worker.
type Activities struct {
	S3       *storage.Client
	Progress *redisx.Progress
	Conc     *redisx.Concurrency
	Ent      *ent.Client
	Meta     *mongox.MetadataRepo
}

func New(s3 *storage.Client, p *redisx.Progress, c *redisx.Concurrency, e *ent.Client, m *mongox.MetadataRepo) *Activities {
	return &Activities{S3: s3, Progress: p, Conc: c, Ent: e, Meta: m}
}

type DownloadResult struct {
	Bytes []byte
}

func (a *Activities) Download(ctx context.Context, in conversion.ConvertInput) (DownloadResult, error) {
	buf, err := a.S3.GetBytes(ctx, in.SourceBucket, in.SourceObjectKey)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("download: %w", err)
	}
	return DownloadResult{Bytes: buf}, nil
}

type ConvertResult struct {
	Bytes        []byte
	SourceWidth  int
	SourceHeight int
	TargetWidth  int
	TargetHeight int
	SourceSize   int
	TargetSize   int
	ContentType  string
	DurationMS   int64
}

func (a *Activities) Convert(ctx context.Context, in conversion.ConvertInput, src DownloadResult) (ConvertResult, error) {
	start := time.Now()
	img := bimg.NewImage(src.Bytes)
	srcMeta, err := img.Metadata()
	if err != nil {
		return ConvertResult{}, fmt.Errorf("source metadata: %w", err)
	}
	target := bimg.PNG
	contentType := "image/png"
	if in.TargetFormat == "jpg" {
		target = bimg.JPEG
		contentType = "image/jpeg"
	}
	out, err := img.Convert(target)
	if err != nil {
		return ConvertResult{}, fmt.Errorf("convert: %w", err)
	}
	dstMeta, err := bimg.NewImage(out).Metadata()
	if err != nil {
		return ConvertResult{}, fmt.Errorf("dest metadata: %w", err)
	}
	return ConvertResult{
		Bytes:        out,
		SourceWidth:  srcMeta.Size.Width,
		SourceHeight: srcMeta.Size.Height,
		TargetWidth:  dstMeta.Size.Width,
		TargetHeight: dstMeta.Size.Height,
		SourceSize:   len(src.Bytes),
		TargetSize:   len(out),
		ContentType:  contentType,
		DurationMS:   time.Since(start).Milliseconds(),
	}, nil
}

func (a *Activities) Upload(ctx context.Context, in conversion.ConvertInput, res ConvertResult) error {
	if err := a.S3.PutConverted(ctx, in.TargetObjectKey, res.Bytes, res.ContentType); err != nil {
		return fmt.Errorf("upload: %w", err)
	}
	return nil
}

func (a *Activities) SaveMetadata(ctx context.Context, in conversion.ConvertInput, res ConvertResult) error {
	doc := mongox.JobMetadata{
		JobID:           in.JobID,
		UserID:          in.UserID,
		SourceFormat:    in.SourceFormat,
		TargetFormat:    in.TargetFormat,
		SourceObjectKey: in.SourceObjectKey,
		TargetObjectKey: in.TargetObjectKey,
		SourceSize:      res.SourceSize,
		TargetSize:      res.TargetSize,
		SourceWidth:     res.SourceWidth,
		SourceHeight:    res.SourceHeight,
		TargetWidth:     res.TargetWidth,
		TargetHeight:    res.TargetHeight,
		DurationMS:      res.DurationMS,
	}
	if err := a.Meta.Save(ctx, doc); err != nil {
		return fmt.Errorf("save metadata: %w", err)
	}
	return nil
}

func (a *Activities) MarkJobStatus(ctx context.Context, jobID uuid.UUID, status string, errMsg string) error {
	upd := a.Ent.Job.UpdateOneID(jobID).SetStatus(entjob.Status(status))
	if errMsg != "" {
		upd = upd.SetError(errMsg)
	}
	if status == "succeeded" || status == "failed" {
		upd = upd.SetCompletedAt(time.Now())
	}
	_, err := upd.Save(ctx)
	return err
}

func (a *Activities) PublishProgress(ctx context.Context, ev redisx.ProgressEvent) error {
	if ev.TS == 0 {
		ev.TS = time.Now().UnixMilli()
	}
	return a.Progress.Publish(ctx, ev)
}

func (a *Activities) ReleaseConcurrency(ctx context.Context, userID uuid.UUID) error {
	return a.Conc.Release(ctx, userID)
}
