package logger

import (
	"encoding/json"
	"time"

	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

// ecsEncoder emits Elastic Common Schema (ECS) JSON. Field names follow
// https://www.elastic.co/guide/en/ecs/current/ecs-field-reference.html
type ecsEncoder struct {
	zapcore.Encoder // delegate for With() field accumulation
	service         string
	pool            buffer.Pool
}

func NewECSEncoder(service string) zapcore.Encoder {
	enc := zapcore.NewMapObjectEncoder()
	_ = enc
	return &ecsEncoder{
		Encoder: zapcore.NewJSONEncoder(prodEncoderConfig()),
		service: service,
		pool:    buffer.NewPool(),
	}
}

func (e *ecsEncoder) Clone() zapcore.Encoder {
	return &ecsEncoder{
		Encoder: e.Encoder.Clone(),
		service: e.service,
		pool:    e.pool,
	}
}

func (e *ecsEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) {
	mo := zapcore.NewMapObjectEncoder()
	for _, f := range fields {
		f.AddTo(mo)
	}

	doc := map[string]any{
		"@timestamp":    ent.Time.UTC().Format(time.RFC3339Nano),
		"ecs.version":   "8.11.0",
		"log.level":     ent.Level.String(),
		"log.logger":    ent.LoggerName,
		"message":       ent.Message,
		"service.name":  e.service,
	}
	if ent.Caller.Defined {
		doc["log.origin.file.name"] = ent.Caller.File
		doc["log.origin.file.line"] = ent.Caller.Line
		doc["log.origin.function"] = ent.Caller.Function
	}
	if ent.Stack != "" {
		doc["error.stack_trace"] = ent.Stack
	}
	if len(mo.Fields) > 0 {
		doc["labels"] = mo.Fields
	}

	buf := e.pool.Get()
	if err := json.NewEncoder(buf).Encode(doc); err != nil {
		buf.Free()
		return nil, err
	}
	return buf, nil
}
