package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"cloud-atlas/apps/api/internal/audit"
	"cloud-atlas/apps/api/internal/bootstrap"
	"cloud-atlas/apps/api/internal/config"
	"cloud-atlas/apps/api/internal/httpserver"
	"cloud-atlas/apps/api/internal/observation"
	"cloud-atlas/apps/api/internal/registry"
	"cloud-atlas/apps/api/internal/repository"
	"cloud-atlas/apps/api/internal/secret"
	"cloud-atlas/apps/api/internal/security"
	"cloud-atlas/apps/api/internal/session"
)

func main() {
	ctx := context.Background()

	cfg, err := config.LoadFromEnv(nil)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	masterKey, err := security.ParseMasterKey(cfg.MasterKeyHex)
	if err != nil {
		log.Fatalf("parse master key: %v", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		log.Fatalf("prepare data dir: %v", err)
	}

	store := repository.NewFileAdminStore(filepath.Join(cfg.DataDir, "admin.json"))
	auditService, err := audit.NewService(
		audit.NewFileSink(filepath.Join(cfg.DataDir, "audit.log")),
		time.Now,
	)
	if err != nil {
		log.Fatalf("setup audit service: %v", err)
	}

	created, err := bootstrap.EnsureAdmin(
		ctx,
		store,
		bootstrap.BootstrapInput{
			Username: cfg.AdminUsername,
			Password: cfg.AdminPassword,
		},
		time.Now,
	)
	if err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}

	if created {
		log.Printf("admin account initialized for user %q", cfg.AdminUsername)
	} else {
		log.Printf("admin account already exists, skipping bootstrap")
	}

	log.Printf("cloud-atlas api listening on %s", cfg.HTTPAddr)
	registryStore := registry.NewMemoryStore(time.Now)
	observationStore := observation.NewMemoryStore(registryStore, nil, time.Now)

	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := observationStore.RunHealthChecks(context.Background()); err != nil {
				log.Printf("health-check scheduler run failed: %v", err)
			}
		}
	}()

	handler := httpserver.NewHandler(httpserver.Options{
		AdminSource:  store,
		Sessions:     session.NewStore(time.Now),
		Audit:        auditService,
		Registry:     registryStore,
		Secrets:      secret.NewMemoryStore(masterKey, time.Now),
		Observations: observationStore,
	})
	if err := http.ListenAndServe(cfg.HTTPAddr, handler); err != nil {
		log.Fatalf("http serve: %v", err)
	}
}
