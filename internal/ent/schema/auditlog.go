package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AuditLog stores entries emitted by the zap DB sink.
type AuditLog struct {
	ent.Schema
}

func (AuditLog) Fields() []ent.Field {
	return []ent.Field{
		field.Time("timestamp").Default(time.Now),
		field.String("level"),
		field.Text("message"),
		field.String("caller").Optional(),
		field.JSON("fields", map[string]any{}).Optional(),
	}
}

func (AuditLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("timestamp"),
		index.Fields("level"),
	}
}
