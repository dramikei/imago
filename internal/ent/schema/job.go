package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Job records each image conversion request and its current status.
type Job struct {
	ent.Schema
}

func (Job) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New),
		field.UUID("user_id", uuid.UUID{}),
		field.Enum("source_format").Values("jpg", "png"),
		field.Enum("target_format").Values("jpg", "png"),
		field.Enum("status").
			Values("queued", "running", "succeeded", "failed").
			Default("queued"),
		field.String("workflow_id").Optional(),
		field.String("run_id").Optional(),
		field.String("source_object_key").NotEmpty(),
		field.String("target_object_key").NotEmpty(),
		field.String("error").Optional(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
		field.Time("completed_at").Optional().Nillable(),
	}
}

func (Job) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).
			Ref("jobs").
			Field("user_id").
			Unique().
			Required(),
	}
}

func (Job) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "created_at"),
		index.Fields("status"),
	}
}
