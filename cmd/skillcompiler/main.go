// Command skillcompiler runs the web application.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
	"github.com/scoutmkd/skillcompiler/internal/web"
)

const (
	modelTimeout = 45 * time.Second
	// Must exceed modelTimeout, or the page would be cut off while waiting.
	writeTimeout = modelTimeout + 30*time.Second
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// run does the work so that deferred cleanup happens before the process exits.
func run(log *slog.Logger) error {
	// Cancelled on Ctrl+C or a termination signal.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	addr := env("SKILLCOMPILER_ADDR", "127.0.0.1:8080")
	fault, err := llm.ParseFault(os.Getenv("SKILLCOMPILER_LLM_FAULT"))
	if err != nil {
		return err
	}
	maxCalls, err := strconv.Atoi(env("SKILLCOMPILER_LLM_MAX_CALLS", "50"))
	if err != nil || maxCalls < 1 {
		return errors.New("SKILLCOMPILER_LLM_MAX_CALLS must be a positive number")
	}

	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, env("SKILLCOMPILER_DB", "skillcompiler.db"))
	if err != nil {
		return err
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Error("close database", "error", err)
		}
	}()

	// live stays a nil interface when no model is configured.
	var live app.Extractor
	mode := web.Mode{Fault: fault}
	// The key is only ever handed to the client; never log it.
	if key := os.Getenv("GROQ_API_KEY"); key != "" || fault != llm.FaultNone {
		client := llm.New(llm.Config{
			APIKey:    key,
			Model:     os.Getenv("SKILLCOMPILER_MODEL"),
			Transport: fault.Transport(), // nil means the normal network
			MaxCalls:  maxCalls,
		})
		live = client
		mode.Live, mode.Model = true, client.Model()
	}

	svc := app.New(st, tax, live, modelTimeout, log)
	if v := os.Getenv("SKILLCOMPILER_ESTIMATE_RANGE"); v != "" {
		p, err := learning.ParsePolicy(v)
		if err != nil {
			return fmt.Errorf("SKILLCOMPILER_ESTIMATE_RANGE: %w", err)
		}
		if err := svc.SetEstimatePolicy(p); err != nil {
			return fmt.Errorf("SKILLCOMPILER_ESTIMATE_RANGE: %w", err)
		}
	}
	ui, err := web.New(svc, mode, allowedHosts(addr), log)
	if err != nil {
		return err
	}
	handler, err := ui.Handler()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       60 * time.Second,
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	// In fault mode the client only simulates failures: no live model is used.
	log.Info("listening", "url", "http://"+listener.Addr().String(),
		"live_model", mode.Live && fault == llm.FaultNone, "model", mode.Model, "simulated_fault", string(fault))
	if host, _, err := net.SplitHostPort(addr); err == nil && !isLoopback(host) {
		log.Warn("there is no authentication; anyone who can reach this address can read and change data")
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(listener) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		// Wait as long as a request may run, so that an answer being judged by the
		// model is still stored (M7 review R5).
		log.Info("shutting down; waiting for requests in progress", "at_most", writeTimeout.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), writeTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shut down: %w", err)
		}
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// allowedHosts lists the host names, besides the loopback ones, that the server
// answers to: the host it was told to listen on, if specific, and any names in
// SKILLCOMPILER_ALLOWED_HOSTS (comma separated). Anything else in a Host header
// is refused, which blocks DNS rebinding.
func allowedHosts(addr string) []string {
	var hosts []string
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsUnspecified() {
			hosts = append(hosts, host)
		}
	}
	for _, h := range strings.Split(os.Getenv("SKILLCOMPILER_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
