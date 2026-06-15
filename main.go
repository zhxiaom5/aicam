package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/aicam/internal/api"
	"github.com/aicam/internal/config"
	"github.com/aicam/internal/db"
	"github.com/aicam/internal/sidecar"
	"github.com/aicam/internal/workers"
)

func main() {
	configPath := "config.yaml"
	if envPath := os.Getenv("AICAM_CONFIG"); envPath != "" {
		configPath = envPath
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		log.Printf("no %s found, using defaults: %v", configPath, err)
		cfg = config.DefaultConfig()
	}

	// Database
	database, err := db.Open(cfg.Storage.DBPath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()
	go func() {
		if err := database.RebuildAllIdentityAppearances(10); err != nil {
			log.Printf("WARNING: identity appearance backfill failed: %v", err)
		}
	}()

	// Python sidecar
	sidecarCfg := cfg.Sidecar
	lifecycleCfg := sidecar.LifecycleConfig{
		Host:           sidecarCfg.Host,
		Port:           sidecarCfg.Port,
		VenvPath:       sidecarCfg.VenvPath,
		PythonBin:      sidecarCfg.PythonBin,
		MaxRestart:     sidecarCfg.MaxRestarts,
		StartupTimeout: time.Duration(sidecarCfg.StartupTimeoutSec) * time.Second,
	}
	lifecycleMgr := sidecar.NewLifecycleManager(lifecycleCfg)

	// Start sidecar (non-fatal)
	go func() {
		if err := lifecycleMgr.Start(); err != nil {
			log.Printf("WARNING: sidecar not started: %v (inference disabled)", err)
		} else {
			log.Printf("sidecar ready on %s:%d", sidecarCfg.Host, sidecarCfg.Port)
		}
	}()

	// Scanner
	scanner := workers.NewScanner(database, cfg.Surveillance.VideoRoot, cfg.Surveillance.FileExtensions)
	scanner.SetAnalysisGate(func() error {
		return workers.ValidateGPUOnly(lifecycleMgr.Client())
	})
	watcher, err := workers.NewRootWatcher(database, scanner, cfg.Surveillance.FileExtensions)
	if err != nil {
		log.Printf("WARNING: watcher not started: %v", err)
	}
	// Run initial scan
	go func() {
		result := scanner.Scan()
		log.Printf("initial scan: %d cameras, %d new videos", result.CamerasFound, result.NewVideos)
		if len(result.Errors) > 0 {
			for _, e := range result.Errors {
				log.Printf("  scan error: %s", e)
			}
		}
	}()
	if watcher != nil {
		go func() {
			if err := watcher.Start(); err != nil {
				log.Printf("WARNING: root watcher not started: %v", err)
			}
		}()
	}

	summaryWorker := workers.NewSummaryWorker(database)

	// Analyzer & Scheduler
	analyzer := workers.NewAnalyzer(database, fmt.Sprintf("http://%s:%d", cfg.Sidecar.Host, cfg.Sidecar.Port),
		cfg.Analysis.FPS, cfg.Storage.ThumbnailDir, workers.NewSidecarDetectClient(fmt.Sprintf("http://%s:%d", cfg.Sidecar.Host, cfg.Sidecar.Port)))
	scheduler := workers.NewScheduler(database, analyzer, summaryWorker, lifecycleMgr.Client(), 30*time.Second)
	scheduler.Start()
	defer scheduler.Stop()

	// API handler
	handler := &api.Handler{
		DB:            database,
		SidecarClient: lifecycleMgr.Client(),
		Scanner:       scanner,
		Watcher:       watcher,
		SummaryWorker: summaryWorker,
		Password:      cfg.Web.Password,
		ThumbnailDir:  cfg.Storage.ThumbnailDir,
		FrontendFS:    getFrontendHandler(),
	}
	router := api.NewRouter(handler)

	addr := fmt.Sprintf("%s:%d", cfg.Web.Host, cfg.Web.Port)
	log.Printf("AiCam server starting on %s", addr)
	log.Fatal(http.ListenAndServe(addr, router))
}
