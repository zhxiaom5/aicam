package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/zhxiaom5/aicam/internal/api"
	"github.com/zhxiaom5/aicam/internal/config"
	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/runtimepaths"
	"github.com/zhxiaom5/aicam/internal/runtimeports"
	"github.com/zhxiaom5/aicam/internal/sidecar"
	"github.com/zhxiaom5/aicam/internal/workers"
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
		config.ApplyEnvOverrides(cfg)
	}
	if err := config.ValidateSafeWebExposure(cfg); err != nil {
		log.Fatalf("unsafe web configuration: %v", err)
	}
	cwd, cwdErr := os.Getwd()
	if cwdErr != nil {
		log.Printf("warning: getwd failed: %v", cwdErr)
		cwd = "."
	}
	portOffset := runtimeports.SuggestedOffsetForCWD(cwd)
	storagePlan, err := runtimepaths.BuildStoragePlan(cwd, cfg.Storage.DBPath, cfg.Storage.ThumbnailDir, cfg.Storage.SnapshotDir)
	if err != nil {
		log.Fatalf("failed to resolve runtime storage paths: %v", err)
	}
	cfg.Storage.DBPath = storagePlan.ResolvedDBPath
	cfg.Storage.ThumbnailDir = storagePlan.ResolvedThumbnailDir
	cfg.Storage.SnapshotDir = storagePlan.ResolvedSnapshotDir

	webListener, webPort, err := runtimeports.ListenWithFallback(cfg.Web.Host, cfg.Web.Port, portOffset, 50)
	if err != nil {
		log.Fatalf("failed to reserve web port: %v", err)
	}
	cfg.Web.Port = webPort

	sidecarPort, err := runtimeports.FindOpenPort(cfg.Sidecar.Host, cfg.Sidecar.Port, portOffset, 50)
	if err != nil {
		_ = webListener.Close()
		log.Fatalf("failed to select sidecar port: %v", err)
	}
	cfg.Sidecar.Port = sidecarPort
	log.Printf("instance cwd=%s", filepath.Clean(cwd))
	log.Printf("port selection: worktree_offset=%d web=http://%s:%d sidecar=http://%s:%d", portOffset, cfg.Web.Host, cfg.Web.Port, cfg.Sidecar.Host, cfg.Sidecar.Port)
	if storagePlan.IsWorktree && storagePlan.CanonicalDBPath != "" {
		if _, err := os.Stat(cfg.Storage.DBPath); os.IsNotExist(err) {
			if _, sourceErr := os.Stat(storagePlan.CanonicalDBPath); sourceErr == nil {
				if err := db.CloneSnapshot(storagePlan.CanonicalDBPath, cfg.Storage.DBPath); err != nil {
					_ = webListener.Close()
					log.Fatalf("failed to initialize worktree database from %s: %v", storagePlan.CanonicalDBPath, err)
				}
				storagePlan.InitializedFrom = storagePlan.CanonicalDBPath
			}
		} else if err != nil {
			_ = webListener.Close()
			log.Fatalf("failed to stat runtime database path %s: %v", cfg.Storage.DBPath, err)
		}
	}
	log.Printf("storage paths: db=%s thumbnails=%s snapshots=%s", cfg.Storage.DBPath, cfg.Storage.ThumbnailDir, cfg.Storage.SnapshotDir)
	if storagePlan.InitializedFrom != "" {
		log.Printf("worktree database initialized from snapshot source=%s", storagePlan.InitializedFrom)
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
	if settings, err := database.GetSettings(); err == nil {
		if mode, ok := settings["inference_backend_mode"].(string); ok && mode != "" {
			sidecarCfg.BackendMode = mode
		}
		if deviceID, ok := settings["inference_gpu_device_id"].(string); ok {
			sidecarCfg.GPUDeviceID = deviceID
		}
	}
	lifecycleCfg := sidecar.LifecycleConfig{
		Host:           sidecarCfg.Host,
		Port:           sidecarCfg.Port,
		VenvPath:       sidecarCfg.VenvPath,
		PythonBin:      sidecarCfg.PythonBin,
		MaxRestart:     sidecarCfg.MaxRestarts,
		StartupTimeout: time.Duration(sidecarCfg.StartupTimeoutSec) * time.Second,
		BackendMode:    sidecarCfg.BackendMode,
		GPUDeviceID:    sidecarCfg.GPUDeviceID,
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
		if err := lifecycleMgr.Client().WaitReady(time.Duration(sidecarCfg.StartupTimeoutSec) * time.Second); err != nil {
			log.Printf("initial scan delayed: sidecar not ready: %v", err)
			return
		}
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
	log.Fatal(http.Serve(webListener, router))
}
