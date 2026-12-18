// Command server runs the jobhunter backend. It only wires modules together.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/access"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assess"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assessapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/backup"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/bge"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/embed"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/localonly"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/mcpapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/pipelineapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rulesetapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/system"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetryapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/webui"
)

// The largest size of the telemetry database.
const telemetryBytes = 128 << 20

// release-please rewrites this line, which keeps it in step with version.txt.
var version = "0.10.0" // x-release-please-version

func main() {
	// This also formats what the standard log package writes.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg, err := config.Load(os.Args[1:], os.LookupEnv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		slog.Error("configuration", "error", err)
		os.Exit(2)
	}

	local, stopTelemetry := startTelemetry(cfg)
	err = run(cfg, local)
	if err != nil {
		slog.Error("server stopped", "error", err)
	}
	stopTelemetry()
	if err != nil {
		os.Exit(1)
	}
}

// startTelemetry does nothing unless telemetry is on. It also returns the local
// store of the telemetry view, which is nil without one. The returned function
// writes and sends what is waiting, for at most five seconds.
func startTelemetry(cfg config.Config) (*store.TelemetryDB, func()) {
	if !cfg.Telemetry {
		return nil, func() {}
	}
	settings := telemetry.Config{Version: version}
	local := openLocalTelemetry(cfg)
	// A nil pointer in the interface would not be nil.
	if local != nil {
		settings.Local = local
	}
	t := telemetry.Setup(context.Background(), settings)
	// OTEL_SDK_DISABLED turns off everything, so there is nothing to show.
	if local != nil && !t.KeepsLocal() {
		_ = local.Close()
		local = nil
	}
	slog.SetDefault(slog.New(t.LogHandler(slog.NewJSONHandler(os.Stdout, nil))))
	return local, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		t.Shutdown(ctx)
		if local != nil {
			_ = local.Close()
		}
	}
}

// openLocalTelemetry opens telemetry.db next to the database. Without it the
// server runs as before, and has no telemetry view.
func openLocalTelemetry(cfg config.Config) *store.TelemetryDB {
	path := filepath.Join(filepath.Dir(cfg.DBPath), "telemetry.db")
	// Some file systems do not tell upper case from lower case.
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(cfg.DBPath)) {
		slog.Warn("telemetry: the database has the name of the telemetry file, so there is no telemetry view")
		return nil
	}
	local, err := store.OpenTelemetry(context.Background(), path, telemetryBytes)
	if err != nil {
		slog.Warn("telemetry: no telemetry view, the local store cannot be opened", "error", err)
		return nil
	}
	return local
}

func run(cfg config.Config, local *store.TelemetryDB) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	backups := backup.Dir{Path: cfg.BackupDir, Keep: cfg.BackupKeep, Now: time.Now}
	db, err := store.OpenWithBackup(ctx, cfg.DBPath, backups.PreMigration)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	// Jobs that older rules normalized are queued before the workers start.
	queued, err := normalize.QueueStale(ctx, db, 0, time.Now())
	if err != nil {
		return err
	}
	slog.Info("queued stale Jobs", "count", queued)
	// Items of an earlier run with embeddings on would wait forever.
	if !cfg.Embeddings {
		if err := db.DropEmbeds(ctx); err != nil {
			return err
		}
	}

	// A later start with an LLM must not spend money on old requests.
	if !cfg.Assessment() {
		if err := db.DropAssesses(ctx); err != nil {
			return err
		}
	}

	// This goes before the scheduler, so that its first run sees the Companies.
	if cfg.SeedCompanies {
		if err := companyapi.Seed(ctx, db); err != nil {
			return err
		}
	}

	unobserve := queue.ObserveDepth(db)
	defer unobserve()

	// The workers and the scheduler use the store, so they stop before it closes.
	workCtx, stopWork := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		stopWork()
		workers.Wait()
	}()
	atsClient := &ats.Client{
		BaseURL:    "https://boards-api.greenhouse.io",
		LeverURL:   "https://api.lever.co",
		LeverEUURL: "https://api.eu.lever.co",
		AshbyURL:   "https://api.ashbyhq.com",
		// The ats package puts the slug of the board in the place of {slug}.
		PersonioURL:        "https://{slug}.jobs.personio.de",
		WorkableURL:        "https://apply.workable.com",
		SmartRecruitersURL: "https://api.smartrecruiters.com",
		// These need many requests for a board, or limit them hard.
		Pace: map[string]time.Duration{
			"careers":         2 * time.Second,
			"workable":        5 * time.Second,
			"smartrecruiters": 500 * time.Millisecond,
		},
	}
	startWorkers(workCtx, &workers, cfg, db, atsClient)
	clusters := clusterService(cfg, db)
	if clusters != nil {
		workers.Go(func() { clusters.Run(workCtx) })
	}
	workers.Go(func() { backups.Run(workCtx, db.Snapshot) })
	assessor, err := assessService(cfg, db)
	if err != nil {
		return err
	}
	if assessor != nil {
		runner := assessRunner(db, assessor)
		workers.Go(func() { _ = runner.Run(workCtx) })
	}
	if cfg.Embeddings {
		embeddings := embedService(cfg, db)
		workers.Go(func() { embeddings.Run(workCtx) })
	}

	// The log gives the address in use, which differs from the setting when the port is 0.
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	// The Host check needs the address in use: a name can resolve to loopback.
	handler := telemetry.Handler(localonly.Handler(listener.Addr().String(), routes(cfg, db, atsClient, clusters, assessor, local)))
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	slog.Info("listening", "addr", listener.Addr().String())
	if cfg.AccessToken == "" && !localonly.IsLoopback(listener.Addr().String()) {
		slog.Warn("no access token is set: everyone who can reach this address can read and change all data")
	}

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// routes serves the Connect services and the MCP endpoint, which need the token
// when one is set, and the web UI.
func routes(
	cfg config.Config, db *store.Store, atsClient *ats.Client, clusters *cluster.Service, assessor *assess.Service,
	local *store.TelemetryDB,
) http.Handler {
	var systemOptions []system.Option
	var jobOptions []jobapi.Option
	if cfg.Embeddings {
		systemOptions = append(systemOptions, system.WithEmbeddings())
		jobOptions = append(jobOptions, jobapi.WithEmbeddings(bge.ID), jobapi.WithClusters(clusters))
	}
	if assessor != nil {
		systemOptions = append(systemOptions, system.WithAssessment())
	}
	if local != nil {
		systemOptions = append(systemOptions, system.WithTelemetry())
	}
	// The similarity Rules of a Rule Set need the model of the vectors.
	model := ""
	if cfg.Embeddings {
		model = bge.ID
	}
	api := http.NewServeMux()
	api.Handle(assessapi.Handler(db, assessor, jobapi.RuleSetResult(db, model)))
	api.Handle(system.Handler(version, db, systemOptions...))
	api.Handle(companyapi.Handler(db, atsClient))
	api.Handle(jobapi.Handler(db, jobOptions...))
	api.Handle(rulesetapi.Handler(db))
	api.Handle(pipelineapi.Handler(db))
	if local != nil {
		api.Handle(telemetryapi.Handler(local, time.Now))
	}
	if cfg.MCP {
		api.Handle(mcpapi.Handler(db, api, version))
	}
	return access.Handler(cfg.AccessToken, api, webui.Handler(webui.Files()))
}

// assessService asks the configured LLM about Jobs. It is nil without one, so
// that there is no work and no call.
func assessService(cfg config.Config, db *store.Store) (*assess.Service, error) {
	if !cfg.Assessment() {
		return nil, nil
	}
	settings := assess.ProviderConfig{APIKey: cfg.LLMAPIKey, Model: cfg.LLMModel, BaseURL: cfg.LLMBaseURL}
	var provider assess.Provider
	switch cfg.LLMProvider {
	case "openai":
		provider = assess.NewOpenAI(settings)
	case "claude-cli":
		var err error
		if provider, err = assess.NewClaudeCLI(cfg.LLMModel); err != nil {
			return nil, err
		}
	default:
		provider = assess.NewAnthropic(settings)
	}
	return &assess.Service{
		Store:    db,
		Provider: provider,
		ModelKey: cfg.LLMProvider + "/" + cfg.LLMModel,
		RunCap:   cfg.LLMRunCap,
		Now:      time.Now,
	}, nil
}

// assessRunner has one worker of its own: a call to an LLM can take minutes,
// and must not hold up the Polls.
func assessRunner(db *store.Store, assessor *assess.Service) *queue.Runner {
	runner := queue.New(db, queue.Config{Workers: 1})
	runner.Handle(store.AssessKind, assessor.Handle, nil)
	return runner
}

// clusterService groups similar Jobs. It is nil when embeddings are off, so
// that there is no clustering work.
func clusterService(cfg config.Config, db *store.Store) *cluster.Service {
	if !cfg.Embeddings {
		return nil
	}
	return &cluster.Service{
		Store:         db,
		Model:         bge.ID,
		Result:        jobapi.DefaultResult(db, bge.ID),
		MinSimilarity: cfg.ClusterSimilarity,
		MinSize:       cfg.ClusterMinSize,
	}
}

// embedService embeds the Jobs with the local model, which it downloads first
// if it is not there.
func embedService(cfg config.Config, db *store.Store) *embed.Service {
	dir := cfg.ModelPath
	if dir == "" {
		dir = filepath.Join(filepath.Dir(cfg.DBPath), "models", "bge-small-en-v1.5")
	}
	return &embed.Service{
		Store: db,
		Model: bge.ID,
		Load: func(ctx context.Context) (embed.Embedder, error) {
			model, err := bge.Load(ctx, dir)
			if err != nil {
				return nil, err
			}
			return model, nil
		},
	}
}

// startWorkers runs the queue workers and the poll scheduler until ctx ends.
func startWorkers(ctx context.Context, wg *sync.WaitGroup, cfg config.Config, db *store.Store, atsClient *ats.Client) {
	poller := poll.NewPoller(db, atsClient)
	runner := queue.New(db, queue.Config{Workers: max(2, cfg.PerHostLimit), PerHost: cfg.PerHostLimit})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("detail", poller.HandleDetail, poller.HostOf)
	normalizer := &normalize.Normalizer{Store: db}
	runner.Handle("normalize", normalizer.Handle, func(store.WorkItem) string { return "" })
	scheduler := queue.NewScheduler(db, queue.ScheduleConfig{
		DefaultInterval: cfg.PollInterval,
		Jitter:          10 * time.Minute,
		Rand:            rand.Float64,
		Now:             time.Now,
	})

	wg.Go(func() { _ = runner.Run(ctx) })
	wg.Go(func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if _, err := scheduler.Tick(ctx); err != nil && ctx.Err() == nil {
				slog.Error("schedule polls", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}
