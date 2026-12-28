package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	host := strings.TrimSpace(os.Getenv("HOST"))
	if host == "" {
		host = "0.0.0.0"
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	storage, err := NewStorageBackendFromEnv()
	if err != nil {
		log.Fatalf("[gcp-org-admin-ui] storage initialization failed: %v", err)
	}

	app := NewAppServer(AppServerOptions{
		Storage:           storage,
		GeminiAPIKey:      strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:       strings.TrimSpace(os.Getenv("GEMINI_MODEL")),
		AllowSelfApproval: strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_SELF_APPROVAL")), "true"),
	})

	srv := &http.Server{
		Addr:              host + ":" + port,
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		info := storage.GetInfo()
		if info.GitHubRepo != "" {
			log.Printf("[gcp-org-admin-ui] Listening on http://%s:%s (storage=%s, repo=%s)", host, port, info.Mode, info.GitHubRepo)
		} else {
			log.Printf("[gcp-org-admin-ui] Listening on http://%s:%s (storage=%s)", host, port, info.Mode)
		}
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[gcp-org-admin-ui] server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[gcp-org-admin-ui] graceful shutdown error: %v", err)
	}
}
