package logger

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap/zapcore"
)

// LogEntry is the structured row written by the DB sink.
type LogEntry struct {
	Timestamp time.Time
	Level     string
	Message   string
	Caller    string
	Fields    map[string]any
}

// DBWriter persists batches of log entries. Implementations should be safe for
// concurrent use and should return quickly; long writes will back-pressure logging.
type DBWriter interface {
	Write(ctx context.Context, entries []LogEntry) error
}

// dbCore is a zapcore.Core that buffers entries and flushes them in batches.
type dbCore struct {
	zapcore.LevelEnabler
	writer   DBWriter
	encoder  zapcore.Encoder
	mu       sync.Mutex
	buf      []LogEntry
	batch    int
	flushIvl time.Duration
	stopCh   chan struct{}
	once     sync.Once
}

func NewDBCore(w DBWriter, level zapcore.LevelEnabler, batchSize int, flushInterval time.Duration) zapcore.Core {
	if batchSize <= 0 {
		batchSize = 100
	}
	if flushInterval <= 0 {
		flushInterval = 2 * time.Second
	}
	c := &dbCore{
		LevelEnabler: level,
		writer:       w,
		encoder:      zapcore.NewJSONEncoder(prodEncoderConfig()),
		batch:        batchSize,
		flushIvl:     flushInterval,
		stopCh:       make(chan struct{}),
	}
	go c.run()
	return c
}

func (c *dbCore) With(fields []zapcore.Field) zapcore.Core {
	clone := *c
	clone.encoder = c.encoder.Clone()
	for i := range fields {
		fields[i].AddTo(clone.encoder)
	}
	return &clone
}

func (c *dbCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

func (c *dbCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	mo := zapcore.NewMapObjectEncoder()
	for _, f := range fields {
		f.AddTo(mo)
	}
	entry := LogEntry{
		Timestamp: ent.Time,
		Level:     ent.Level.String(),
		Message:   ent.Message,
		Caller:    ent.Caller.TrimmedPath(),
		Fields:    mo.Fields,
	}
	c.mu.Lock()
	c.buf = append(c.buf, entry)
	full := len(c.buf) >= c.batch
	c.mu.Unlock()
	if full {
		c.flush()
	}
	return nil
}

func (c *dbCore) Sync() error {
	c.flush()
	return nil
}

func (c *dbCore) Stop() {
	c.once.Do(func() { close(c.stopCh) })
	c.flush()
}

func (c *dbCore) run() {
	t := time.NewTicker(c.flushIvl)
	defer t.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-t.C:
			c.flush()
		}
	}
}

func (c *dbCore) flush() {
	c.mu.Lock()
	if len(c.buf) == 0 {
		c.mu.Unlock()
		return
	}
	batch := c.buf
	c.buf = nil
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.writer.Write(ctx, batch) // intentional: never block app on log persistence errors
}
