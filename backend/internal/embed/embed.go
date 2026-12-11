// Package embed keeps one vector for each Job, so that Jobs can be compared. It
// only runs when embeddings are on.
package embed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Embedder turns a text into a vector of length one. It cuts a text that is
// longer than its model reads. It is used by one goroutine at a time.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	Close() error
}

// Service embeds the Jobs in the background.
type Service struct {
	Store *store.Store
	// Model names the model and the way the text is prepared. Another name
	// embeds every Job again.
	Model string
	// Load makes the embedder ready, which can mean a download. It is called
	// again after an error.
	Load func(ctx context.Context) (Embedder, error)

	// Interval is the time between two looks for Jobs to embed. Zero means one
	// minute.
	Interval time.Duration
	// Retry is the first wait after a failed Load, which then doubles up to an
	// hour. Zero means one minute.
	Retry time.Duration
}

// Run loads the embedder and then embeds Jobs until ctx ends. A failure is
// logged and tried again, so it never stops the caller.
func (s *Service) Run(ctx context.Context) {
	embedder := s.load(ctx)
	if embedder == nil {
		return
	}
	defer func() {
		if err := embedder.Close(); err != nil {
			slog.Warn("close the embedder", "error", err)
		}
	}()
	slog.Info("embeddings ready", "model", s.Model)

	// One worker, apart from the other queue workers: a long backlog must not
	// delay Polls, and two inferences at once need much more memory.
	runner := queue.New(s.Store, queue.Config{Workers: 1})
	runner.Handle(store.EmbedKind, s.handler(embedder), nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run(ctx)
	}()
	defer func() { <-done }()

	ticker := time.NewTicker(orMinute(s.Interval))
	defer ticker.Stop()
	for {
		if _, err := s.Store.QueueEmbeds(ctx, s.Model, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("queue embeds", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// load returns nil when ctx ends first.
func (s *Service) load(ctx context.Context) Embedder {
	wait := orMinute(s.Retry)
	for {
		embedder, err := s.tryLoad(ctx)
		if err == nil {
			return embedder
		}
		if ctx.Err() != nil {
			return nil
		}
		slog.Error("load the embedding model", "error", err, "retry_in", wait.String())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		wait = min(2*wait, time.Hour)
	}
}

// tryLoad turns a panic of the model library into an error.
func (s *Service) tryLoad(ctx context.Context) (embedder Embedder, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return s.Load(ctx)
}

func orMinute(d time.Duration) time.Duration {
	if d <= 0 {
		return time.Minute
	}
	return d
}

func (s *Service) handler(embedder Embedder) queue.Handler {
	return func(ctx context.Context, item store.WorkItem) error {
		var payload struct {
			JobID int64 `json:"job_id"`
		}
		if err := json.Unmarshal([]byte(item.Payload), &payload); err != nil {
			return fmt.Errorf("embed payload: %w", err)
		}
		err := s.embed(ctx, embedder, payload.JobID)
		// A Job that is gone leaves nothing to retry.
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	}
}

func (s *Service) embed(ctx context.Context, embedder Embedder, jobID int64) error {
	in, err := s.Store.EmbedInput(ctx, jobID)
	if err != nil {
		return err
	}
	// The hash is of the Job alone. The company text that is removed depends on
	// the other postings, which must not embed this Job again.
	sum := sha256.Sum256([]byte(strings.Join([]string{in.Title, in.Department, in.Description}, "\x00")))
	hash := hex.EncodeToString(sum[:])
	if in.Model == s.Model && in.SourceHash == hash {
		return s.Store.MarkEmbeddingCurrent(ctx, jobID)
	}
	others, err := s.Store.CompanyDescriptions(ctx, in.CompanyID)
	if err != nil {
		return err
	}
	text := strings.Join([]string{in.Title, in.Department, withoutRepeated(in.Description, others)}, "\n")
	embedCtx, op := telemetry.Start(ctx, "embeddings", "gen_ai.client.operation.duration", []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", "embeddings"),
		attribute.String("gen_ai.provider.name", "local"),
		attribute.String("gen_ai.request.model", s.Model),
	})
	vector, err := embedder.Embed(embedCtx, text)
	op.Done(embedCtx, err)
	if err != nil {
		return fmt.Errorf("embed job %d: %w", jobID, err)
	}
	return s.Store.SaveEmbedding(ctx, jobID, s.Model, hash, in, vector)
}
