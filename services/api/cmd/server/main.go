package main

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rosschiu/swimming/services/api/internal/app"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func withWebSPA(webDir string, apiHandler http.Handler) http.Handler {
	cleanDir := filepath.Clean(webDir)
	indexPath := filepath.Join(cleanDir, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		rel := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), "/")
		if rel != "" && rel != "." {
			target := filepath.Join(cleanDir, rel)
			if info, err := os.Stat(target); err == nil && !info.IsDir() {
				if strings.HasPrefix(rel, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				http.ServeFile(w, r, target)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, indexPath)
	})
}

func main() {
	cfg, err := app.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.MediaDir != "" {
		if err = os.MkdirAll(cfg.MediaDir, 0o700); err != nil {
			log.Fatal(err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = db.Ping(ctx); err != nil {
		log.Fatal("database unavailable")
	}
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); app.RunNotificationWorker(ctx, cfg, db) }()
	expiryDone := make(chan struct{})
	go func() { defer close(expiryDone); app.RunCreditExpiryWorker(ctx, cfg, db) }()
	reminderDone := make(chan struct{})
	go func() { defer close(reminderDone); app.RunReminderWorker(ctx, cfg, db) }()
	mediaDone := make(chan struct{})
	go func() { defer close(mediaDone); app.RunMediaCleanup(ctx, cfg, db) }()
	defer func() { stop(); <-workerDone; <-expiryDone; <-reminderDone; <-mediaDone }()
	var handler http.Handler = app.New(cfg, db)
	if webDir := strings.TrimSpace(os.Getenv("WEB_DIR")); webDir != "" {
		handler = withWebSPA(webDir, handler)
	}
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Printf("API listening on %s", cfg.Addr)
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdownDone
}
