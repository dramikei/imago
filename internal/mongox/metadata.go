package mongox

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type JobMetadata struct {
	JobID            uuid.UUID `bson:"job_id"`
	UserID           uuid.UUID `bson:"user_id"`
	SourceFormat     string    `bson:"source_format"`
	TargetFormat     string    `bson:"target_format"`
	SourceObjectKey  string    `bson:"source_object_key"`
	TargetObjectKey  string    `bson:"target_object_key"`
	SourceSize       int       `bson:"source_size"`
	TargetSize       int       `bson:"target_size"`
	SourceWidth      int       `bson:"source_width"`
	SourceHeight     int       `bson:"source_height"`
	TargetWidth      int       `bson:"target_width"`
	TargetHeight     int       `bson:"target_height"`
	DurationMS       int64     `bson:"duration_ms"`
	CreatedAt        time.Time `bson:"created_at"`
}

type MetadataRepo struct {
	col *mongo.Collection
}

func NewMetadataRepo(db *mongo.Database) *MetadataRepo {
	return &MetadataRepo{col: db.Collection("job_metadata")}
}

func (r *MetadataRepo) Save(ctx context.Context, m JobMetadata) error {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	_, err := r.col.UpdateOne(ctx,
		bson.M{"job_id": m.JobID},
		bson.M{"$set": m},
		options.Update().SetUpsert(true),
	)
	return err
}

func (r *MetadataRepo) Get(ctx context.Context, jobID uuid.UUID) (*JobMetadata, error) {
	var m JobMetadata
	err := r.col.FindOne(ctx, bson.M{"job_id": jobID}).Decode(&m)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}
