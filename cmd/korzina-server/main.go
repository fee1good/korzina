package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/web"
)

const shutdownTimeout = 30 * time.Second

type options struct {
	addr       string
	paths      dataset.Paths
	timeout    time.Duration
	workers    int
	solveLimit time.Duration
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(ctx, os.Args[1:], os.Stderr, log); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		log.Error("server stopped", "error", err)
		stop()
		os.Exit(1)
	}
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("korzina-server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	defaults := dataset.DefaultPaths()
	fs.StringVar(&opts.addr, "addr", ":8080", "listen address")
	fs.StringVar(&opts.paths.Catalog, "catalog", defaults.Catalog, "catalog path")
	fs.StringVar(&opts.paths.Nutrients, "nutrients", defaults.Nutrients, "nutrients path")
	fs.StringVar(&opts.paths.Norms, "norms", defaults.Norms, "norms path")
	fs.StringVar(&opts.paths.Recipes, "recipes", defaults.Recipes, "recipes path")
	fs.DurationVar(&opts.timeout, "timeout", web.DefaultTimeout,
		"max time to wait for one basket, including the queue")
	fs.IntVar(&opts.workers, "workers", web.DefaultWorkers,
		"baskets solved at the same time")
	fs.DurationVar(&opts.solveLimit, "solve-limit", 0,
		"solver time budget for one basket, 0 keeps the built-in default")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if opts.workers < 1 {
		return options{}, fmt.Errorf("--workers must be at least 1, got %d", opts.workers)
	}
	if opts.solveLimit < 0 {
		return options{}, fmt.Errorf("--solve-limit must not be negative, got %v", opts.solveLimit)
	}
	if opts.solveLimit >= opts.timeout {
		return options{}, fmt.Errorf("--solve-limit %v must be less than --timeout %v",
			opts.solveLimit, opts.timeout)
	}
	return opts, nil
}

func newServer(ctx context.Context, opts options, log *slog.Logger) (*web.Server, error) {
	data, err := dataset.Load(ctx, opts.paths)
	if err != nil {
		return nil, err
	}
	planner, err := data.Planner()
	if err != nil {
		return nil, err
	}
	planner.SetTimeLimit(opts.solveLimit)
	return web.New(web.Config{
		Data:    data,
		Planner: planner,
		Timeout: opts.timeout,
		Workers: opts.workers,
		Logger:  log,
	})
}

func run(ctx context.Context, args []string, stderr io.Writer, log *slog.Logger) error {
	opts, err := parseArgs(args, stderr)
	if err != nil {
		return err
	}
	srv, err := newServer(ctx, opts, log)
	if err != nil {
		return err
	}
	hs := &http.Server{
		Addr:              opts.addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      web.BatchTimeout(opts.timeout) + 30*time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", opts.addr)
		errc <- hs.ListenAndServe()
	}()
	go func() {
		if err := srv.Warm(ctx); err != nil {
			log.Warn("failed to warm example basket", "error", err)
			return
		}
		log.Info("example basket warmed")
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := hs.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
