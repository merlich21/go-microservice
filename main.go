package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"go-microservice/handlers"
	"go-microservice/metrics"
	"go-microservice/services"
	"go-microservice/utils"
)

func main() {
	utils.SetupLogger()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	integration, err := services.NewIntegrationService(
		ctx,
		getEnv("MINIO_ENDPOINT", "localhost:9000"),
		getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		getEnv("MINIO_SECRET_KEY", "minioadmin"),
		getEnv("MINIO_BUCKET", "audit"),
		getEnv("MINIO_USE_SSL", "false") == "true",
	)
	if err != nil {
		log.Fatalf("MinIO initialization failed: %v", err)
	}
	integration.Start()

	users := services.NewUserService()
	userHandler := handlers.NewUserHandler(users, integration)
	integrationHandler := handlers.NewIntegrationHandler(integration)

	router := mux.NewRouter()
	router.Use(metrics.Middleware)
	router.Use(utils.RateLimitMiddleware(getFloatEnv("RATE_LIMIT", 1000), getIntEnv("RATE_BURST", 5000)))
	router.HandleFunc("/api/users", userHandler.List).Methods(http.MethodGet)
	router.HandleFunc("/api/users", userHandler.Create).Methods(http.MethodPost)
	router.HandleFunc("/api/users/{id}", userHandler.Get).Methods(http.MethodGet)
	router.HandleFunc("/api/users/{id}", userHandler.Update).Methods(http.MethodPut)
	router.HandleFunc("/api/users/{id}", userHandler.Delete).Methods(http.MethodDelete)
	router.HandleFunc("/api/integrations/audit", integrationHandler.ListAudit).Methods(http.MethodGet)
	router.Handle("/metrics", promhttp.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}).Methods(http.MethodGet)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverError := make(chan error, 1)
	go func() {
		log.Printf("server started on %s", server.Addr)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
		}
		log.Println("server stopped")
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getFloatEnv(key string, fallback float64) float64 {
	value, err := strconv.ParseFloat(os.Getenv(key), 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func getIntEnv(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
