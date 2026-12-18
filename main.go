package main

import (
	"context"
	"log/slog"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"simple-service/internal/analytics"
	"simple-service/internal/handlers"
	prommw "simple-service/internal/metrics"
	"simple-service/internal/pipeline"
	"simple-service/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if os.Getenv("ENABLE_PPROF") == "1" {
		go func() {
			if err := http.ListenAndServe("127.0.0.1:6060", nil); err != nil {
				log.Error("pprof server failed", "err", err)
			}
		}()
	}

	window := envInt("ANALYTICS_WINDOW", 50)
	zThresh := envFloat("Z_THRESHOLD", 2)
	redisAddr := store.AddrFromEnv(os.Getenv("REDIS_HOST"), os.Getenv("REDIS_PORT"))
	redisPass := os.Getenv("REDIS_PASSWORD")

	engine := analytics.NewEngine(window, zThresh)
	var rdb *store.Redis
	if os.Getenv("DISABLE_REDIS_CACHE") != "1" {
		rdb = store.NewRedis(redisAddr, redisPass, envInt("REDIS_DB", 0))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := rdb.Ping(ctx); err != nil {
			log.Warn("redis not ready at startup, cache may fail until redis is up",
				"addr", redisAddr, "err", err)
		} else {
			log.Info("redis connected", "addr", redisAddr)
		}
		cancel()
	}

	pipe := pipeline.New(engine, rdb, log, 8192, 4)
	api := handlers.New(pipe, rdb)

	router := mux.NewRouter()
	router.Use(prommw.Middleware)
	router.HandleFunc("/health", api.Health).Methods(http.MethodGet)
	router.Handle("/metrics", promhttp.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/api/v1/metrics", api.Ingest).Methods(http.MethodPost)
	router.HandleFunc("/api/v1/analyze", api.Analyze).Methods(http.MethodGet)
	router.HandleFunc("/analyze", api.Analyze).Methods(http.MethodGet)
	router.HandleFunc("/api/v1/metrics/latest", api.Latest).Methods(http.MethodGet)

	addr := ":" + envStr("PORT", "8080")
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("server listening", "addr", addr, "window", window, "z_threshold", zThresh)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	pipe.Shutdown(shCtx)
	if rdb != nil {
		_ = rdb.Close()
	}
	_ = srv.Shutdown(shCtx)
	log.Info("shutdown complete")
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}
