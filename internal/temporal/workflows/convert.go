// Package workflows holds Temporal workflow definitions.
package workflows

import (
	"time"

	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/temporal/activities"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const WorkflowName = conversion.WorkflowName

// ConvertImageWorkflow runs the durable JPG↔PNG conversion pipeline.
//
// Steps (each its own activity so failure is retryable + observable):
//
//	1. download original from MinIO
//	2. convert via libvips (bimg)
//	3. upload converted to MinIO
//	4. persist metadata to Mongo and update Postgres job row
//	5. publish a "complete" progress event
//
// Concurrency semaphore is released in defer no matter the outcome.
func ConvertImageWorkflow(ctx workflow.Context, in conversion.ConvertInput) error {
	logger := workflow.GetLogger(ctx)
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 60 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    1 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    20 * time.Second,
			MaximumAttempts:    3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)

	var act *activities.Activities

	defer func() {
		// Release semaphore in a disconnected context so cancellation doesn't skip it.
		releaseCtx, _ := workflow.NewDisconnectedContext(ctx)
		releaseCtx = workflow.WithActivityOptions(releaseCtx, workflow.ActivityOptions{
			StartToCloseTimeout: 10 * time.Second,
		})
		_ = workflow.ExecuteActivity(releaseCtx, act.ReleaseConcurrency, in.UserID).Get(releaseCtx, nil)
	}()

	if err := publish(ctx, act, in, "queued", 5, ""); err != nil {
		logger.Warn("publish queued failed", "err", err)
	}
	if err := markStatus(ctx, act, in, "running", ""); err != nil {
		return failWith(ctx, act, in, err)
	}

	var dl activities.DownloadResult
	if err := workflow.ExecuteActivity(ctx, act.Download, in).Get(ctx, &dl); err != nil {
		return failWith(ctx, act, in, err)
	}
	_ = publish(ctx, act, in, "downloaded", 25, "")

	var conv activities.ConvertResult
	if err := workflow.ExecuteActivity(ctx, act.Convert, in, dl).Get(ctx, &conv); err != nil {
		return failWith(ctx, act, in, err)
	}
	_ = publish(ctx, act, in, "converted", 70, "")

	if err := workflow.ExecuteActivity(ctx, act.Upload, in, conv).Get(ctx, nil); err != nil {
		return failWith(ctx, act, in, err)
	}
	_ = publish(ctx, act, in, "uploaded", 90, "")

	if err := workflow.ExecuteActivity(ctx, act.SaveMetadata, in, conv).Get(ctx, nil); err != nil {
		return failWith(ctx, act, in, err)
	}
	if err := markStatus(ctx, act, in, "succeeded", ""); err != nil {
		return failWith(ctx, act, in, err)
	}
	_ = publish(ctx, act, in, "complete", 100, "")
	return nil
}

func publish(ctx workflow.Context, act *activities.Activities, in conversion.ConvertInput, stage string, percent int, errMsg string) error {
	ev := redisx.ProgressEvent{
		JobID:   in.JobID,
		Stage:   stage,
		Percent: percent,
		Error:   errMsg,
	}
	return workflow.ExecuteActivity(ctx, act.PublishProgress, ev).Get(ctx, nil)
}

func markStatus(ctx workflow.Context, act *activities.Activities, in conversion.ConvertInput, status, errMsg string) error {
	return workflow.ExecuteActivity(ctx, act.MarkJobStatus, in.JobID, status, errMsg).Get(ctx, nil)
}

func failWith(ctx workflow.Context, act *activities.Activities, in conversion.ConvertInput, err error) error {
	_ = markStatus(ctx, act, in, "failed", err.Error())
	_ = publish(ctx, act, in, "failed", 100, err.Error())
	return err
}
