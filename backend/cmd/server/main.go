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
	"sync"
	"syscall"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/localonly"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/pipelineapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rulesetapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/system"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/webui"
)

// release-please rewrites this line, which keeps it in step with version.txt.
var version = "0.1.0" // x-release-please-version

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	dbPath := flag.String("db", "rexxar.db", "path of the SQLite database")
	flag.Parse()

	if err := run(*addr, *dbPath); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(addr, dbPath string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, dbPath)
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
	}
	startWorkers(workCtx, &workers, db, atsClient)

	mux := http.NewServeMux()
	mux.Handle(system.Handler(version, db))
	mux.Handle(companyapi.Handler(db, atsClient))
	mux.Handle(jobapi.Handler(db))
	mux.Handle(rulesetapi.Handler(db))
	mux.Handle(pipelineapi.Handler(db))
	mux.Handle("/", webui.Handler(webui.Files()))

	// The log gives the address in use, which differs from addr when the port is 0.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &http.Server{Handler: localonly.Handler(addr, mux), ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	slog.Info("listening", "addr", listener.Addr().String())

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

// startWorkers runs the queue workers and the poll scheduler until ctx ends.
func startWorkers(ctx context.Context, wg *sync.WaitGroup, db *store.Store, atsClient *ats.Client) {
	poller := poll.NewPoller(db, atsClient)
	runner := queue.New(db, queue.Config{Workers: 2, PerHost: 1})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("detail", poller.HandleDetail, poller.HostOf)
	normalizer := &normalize.Normalizer{Store: db}
	runner.Handle("normalize", normalizer.Handle, func(store.WorkItem) string { return "" })
	scheduler := queue.NewScheduler(db, queue.ScheduleConfig{
		DefaultInterval: 6 * time.Hour,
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
