package entdb

import (
	"context"

	"github.com/dramikei/imago/internal/ent"
	"github.com/dramikei/imago/internal/logger"
)

type auditLogWriter struct {
	client *ent.Client
}

// NewAuditLogWriter returns a logger.DBWriter backed by the Ent AuditLog entity.
func NewAuditLogWriter(client *ent.Client) logger.DBWriter {
	return &auditLogWriter{client: client}
}

func (w *auditLogWriter) Write(ctx context.Context, entries []logger.LogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	builders := make([]*ent.AuditLogCreate, 0, len(entries))
	for _, e := range entries {
		b := w.client.AuditLog.Create().
			SetTimestamp(e.Timestamp).
			SetLevel(e.Level).
			SetMessage(e.Message)
		if e.Caller != "" {
			b = b.SetCaller(e.Caller)
		}
		if len(e.Fields) > 0 {
			b = b.SetFields(e.Fields)
		}
		builders = append(builders, b)
	}
	_, err := w.client.AuditLog.CreateBulk(builders...).Save(ctx)
	return err
}
