package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"flightscan/apps/api/internal/app"
	"flightscan/apps/api/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("create app: %v", err)
	}

	log.Printf("flightscan api listening on %s", cfg.HTTPAddress)
	if err := application.Run(ctx); err != nil {
		log.Fatalf("run app: %v", err)
	}
}
