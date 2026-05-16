// Package workerapp wires the Temporal worker's fx module.
package workerapp

import (
	"context"

	"github.com/dramikei/imago/internal/config"
	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/ent"
	"github.com/dramikei/imago/internal/mongox"
	"github.com/dramikei/imago/internal/redisx"
	"github.com/dramikei/imago/internal/storage"
	"github.com/dramikei/imago/internal/temporal/activities"
	"github.com/dramikei/imago/internal/temporal/workflows"
	tclient "go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Module provides the Temporal worker registered with imago activities + workflow.
var Module = fx.Options(
	fx.Provide(
		provideActivities,
		provideTemporalWorker,
	),
	fx.Invoke(startWorker),
)

func provideActivities(
	s3 *storage.Client,
	p *redisx.Progress,
	c *redisx.Concurrency,
	e *ent.Client,
	m *mongox.MetadataRepo,
) *activities.Activities {
	return activities.New(s3, p, c, e, m)
}

func provideTemporalWorker(cli tclient.Client, cfg *config.Config, acts *activities.Activities) worker.Worker {
	w := worker.New(cli, cfg.Temporal.TaskQueue, worker.Options{})
	w.RegisterWorkflowWithOptions(workflows.ConvertImageWorkflow, workflow.RegisterOptions{
		Name: conversion.WorkflowName,
	})
	w.RegisterActivity(acts)
	return w
}

func startWorker(lc fx.Lifecycle, w worker.Worker, log *zap.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			log.Info("temporal worker starting")
			return w.Start()
		},
		OnStop: func(_ context.Context) error {
			log.Info("temporal worker stopping")
			w.Stop()
			return nil
		},
	})
}
