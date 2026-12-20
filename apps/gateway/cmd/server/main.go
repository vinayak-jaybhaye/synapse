package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "github.com/joho/godotenv/autoload"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/gateway/internal/config"
	"github.com/synapse/gateway/internal/pubsub"
	"github.com/synapse/gateway/internal/websocket"
	"github.com/synapse/safelog"
)

func main() {
	safelog.Install(os.Stdout)
	redis.SetLogger(safelog.RedisLogger{})

	cfg := config.Load()

	// Redis client
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddress(),
	})
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		slog.Error("gateway: failed to connect to Redis", "err", err)
		os.Exit(1)
	}
	slog.Info("gateway: connected to Redis", "addr", cfg.RedisAddress())

	// Postgres client
	db, err := sql.Open("postgres", cfg.PostgresDSN())
	if err != nil {
		slog.Error("gateway: failed to open postgres connection", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		slog.Error("gateway: failed to ping postgres", "err", err)
		os.Exit(1)
	}
	slog.Info("gateway: connected to Postgres")

	// Hub — manages connections + guild-level broadcast
	hub := websocket.NewHub(db)
	go hub.RunPeriodicReconciliation(ctx, 30*time.Second)

	// Redis pub/sub subscriber — bridges API events to WS clients
	sub := pubsub.New(rdb, hub)
	go sub.Run(ctx)

	// HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		websocket.ServeWS(hub, db, rdb, cfg.SessionCookieName, cfg.AllowedOrigins, w, r)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	certFile := os.Getenv("TLS_CERT_FILE")
	keyFile := os.Getenv("TLS_KEY_FILE")
	if certFile != "" && keyFile != "" {
		slog.Info("gateway: WSS server starting", "port", cfg.Port)
		if err := http.ListenAndServeTLS(":"+cfg.Port, certFile, keyFile, mux); err != nil {
			slog.Error("gateway: server failed TLS", "err", err)
			os.Exit(1)
		}
		return
	}

	slog.Info("gateway: WebSocket server starting", "port", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		slog.Error("gateway: server failed", "err", err)
		os.Exit(1)
	}
}
