package conversion

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/ent"
	entjob "github.com/dramikei/imago/internal/ent/job"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/storage"
	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

const (
	WorkflowName = "ConvertImageWorkflow"
)

var (
	ErrUnsupportedType = errors.New("unsupported content type; only JPG and PNG are accepted")
	ErrQuotaExceeded   = errors.New("daily quota exceeded")
	ErrParallelLimit   = errors.New("parallel limit exceeded")
)

type ConvertInput struct {
	JobID           uuid.UUID
	UserID          uuid.UUID
	SourceFormat    string
	TargetFormat    string
	SourceBucket    string
	SourceObjectKey string
	TargetBucket    string
	TargetObjectKey string
}

type Service struct {
	cfg         *config.Config
	client      *ent.Client
	s3          *storage.Client
	temporalCli client.Client
	quota       *redisx.Quota
	conc        *redisx.Concurrency
}

func NewService(
	cfg *config.Config,
	c *ent.Client,
	s3 *storage.Client,
	tcli client.Client,
	quota *redisx.Quota,
	conc *redisx.Concurrency,
) *Service {
	return &Service{cfg: cfg, client: c, s3: s3, temporalCli: tcli, quota: quota, conc: conc}
}

// Submit uploads the incoming image to MinIO, records a job row, enforces
// quota+concurrency, and starts the Temporal workflow. The semaphore is
// released by the workflow itself (success or failure).
func (s *Service) Submit(ctx context.Context, userID uuid.UUID, role auth.Role, body io.Reader, declaredCT string) (*ent.Job, error) {
	buf, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if len(buf) == 0 {
		return nil, ErrUnsupportedType
	}
	srcFormat, contentType, err := detectFormat(buf)
	if err != nil {
		return nil, err
	}
	dstFormat := flip(srcFormat)

	roleQuota := quotaForRole(s.cfg, role)
	jobID := uuid.New()

	if _, err := s.quota.CheckAndRecord(ctx, userID, roleQuota.DailyLimit, jobID); err != nil {
		if errors.Is(err, redisx.ErrQuotaExceeded) {
			return nil, ErrQuotaExceeded
		}
		return nil, fmt.Errorf("quota: %w", err)
	}

	if err := s.conc.Acquire(ctx, userID, roleQuota.ParallelLimit); err != nil {
		if errors.Is(err, redisx.ErrConcurrencyExceeded) {
			return nil, ErrParallelLimit
		}
		return nil, fmt.Errorf("concurrency: %w", err)
	}

	srcKey := fmt.Sprintf("%s/%s.%s", userID, jobID, srcFormat)
	dstKey := fmt.Sprintf("%s/%s.%s", userID, jobID, dstFormat)

	uploadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.s3.PutOriginal(uploadCtx, srcKey, buf, contentType); err != nil {
		_ = s.conc.Release(ctx, userID)
		return nil, fmt.Errorf("upload original: %w", err)
	}

	job, err := s.client.Job.Create().
		SetID(jobID).
		SetUserID(userID).
		SetSourceFormat(entjob.SourceFormat(srcFormat)).
		SetTargetFormat(entjob.TargetFormat(dstFormat)).
		SetSourceObjectKey(srcKey).
		SetTargetObjectKey(dstKey).
		SetStatus(entjob.StatusQueued).
		Save(ctx)
	if err != nil {
		_ = s.conc.Release(ctx, userID)
		return nil, fmt.Errorf("persist job: %w", err)
	}

	input := ConvertInput{
		JobID:           jobID,
		UserID:          userID,
		SourceFormat:    srcFormat,
		TargetFormat:    dstFormat,
		SourceBucket:    s.s3.BucketOriginals(),
		SourceObjectKey: srcKey,
		TargetBucket:    s.s3.BucketConverted(),
		TargetObjectKey: dstKey,
	}

	startOpts := client.StartWorkflowOptions{
		ID:        "convert-" + jobID.String(),
		TaskQueue: s.cfg.Temporal.TaskQueue,
	}
	run, err := s.temporalCli.ExecuteWorkflow(ctx, startOpts, WorkflowName, input)
	if err != nil {
		_ = s.conc.Release(ctx, userID)
		_, _ = s.client.Job.UpdateOneID(jobID).SetStatus(entjob.StatusFailed).SetError(err.Error()).Save(ctx)
		return nil, fmt.Errorf("start workflow: %w", err)
	}

	job, err = s.client.Job.UpdateOneID(jobID).
		SetWorkflowID(run.GetID()).
		SetRunID(run.GetRunID()).
		Save(ctx)
	if err != nil {
		// Workflow is running; we just couldn't record metadata. Don't abort.
		return job, nil
	}
	return job, nil
}

func detectFormat(buf []byte) (format string, contentType string, err error) {
	ct := http.DetectContentType(buf[:min(512, len(buf))])
	switch ct {
	case "image/jpeg":
		return "jpg", ct, nil
	case "image/png":
		return "png", ct, nil
	}
	return "", "", ErrUnsupportedType
}

func flip(src string) string {
	if src == "jpg" {
		return "png"
	}
	return "jpg"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func quotaForRole(cfg *config.Config, r auth.Role) config.RoleQuota {
	switch r {
	case auth.RoleAdmin:
		return cfg.Quota.Admin
	case auth.RolePaid:
		return cfg.Quota.Paid
	default:
		return cfg.Quota.Free
	}
}

// JobsForUser lists jobs scoped to a user (admin gets all jobs when userID is nil).
func (s *Service) JobsForUser(ctx context.Context, userID *uuid.UUID, limit int) ([]*ent.Job, error) {
	q := s.client.Job.Query().Order(ent.Desc(entjob.FieldCreatedAt)).Limit(limit)
	if userID != nil {
		q = q.Where(entjob.UserIDEQ(*userID))
	}
	return q.All(ctx)
}

func (s *Service) GetJob(ctx context.Context, jobID uuid.UUID) (*ent.Job, error) {
	return s.client.Job.Get(ctx, jobID)
}
