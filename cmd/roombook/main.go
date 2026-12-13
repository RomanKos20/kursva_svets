// Команда roombook запускає HTTP-сервіс бронювання переговорних кімнат.
//
// Налаштування через змінні середовища:
//
//	ADDR          адреса прослуховування (типово :8080)
//	DATABASE_URL  рядок підключення PostgreSQL; якщо порожній - сховище в пам'яті
//	APP_ENV       назва середовища (local, staging, production)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RomanKos20/kursva_svets/internal/booking"
	"github.com/RomanKos20/kursva_svets/internal/httpapi"
)

// Заповнюються під час збирання: -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "local"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "перевірити /healthz запущеного сервісу і вийти (для HEALTHCHECK у Docker)")
	showVersion := flag.Bool("version", false, "вивести версію і вийти")
	flag.Parse()

	addr := env("ADDR", ":8080")
	if *showVersion {
		fmt.Printf("roombook %s (%s)\n", version, commit)
		return
	}
	if *healthcheck {
		os.Exit(probe("http://127.0.0.1" + portOf(addr) + "/healthz"))
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store booking.Store
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pg, err := booking.NewPostgresStore(ctx, dsn, 60*time.Second)
		if err != nil {
			log.Error("database", "err", err)
			os.Exit(1)
		}
		defer pg.Close()
		store = pg
		log.Info("storage: postgres")
	} else {
		store = booking.NewMemoryStore()
		log.Info("storage: memory")
	}

	info := httpapi.Info{Version: version, Commit: commit, Environment: env("APP_ENV", "local")}
	srv := &http.Server{
		Addr:              addr,
		Handler:           logRequests(log, httpapi.New(booking.NewService(store, nil), info)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Info("listening", "addr", addr, "version", version, "commit", commit, "env", info.Environment)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	// Плавна зупинка: Docker надсилає SIGTERM і чекає stop_grace_period.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	log.Info("shutting down")
	_ = srv.Shutdown(shutdownCtx)
}

func portOf(addr string) string {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i:]
		}
	}
	return ":8080"
}

func probe(url string) int {
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/metrics" && r.URL.Path != "/healthz" {
			log.Info("request", "method", r.Method, "path", r.URL.Path, "dur_ms", time.Since(start).Milliseconds())
		}
	})
}
