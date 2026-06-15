package config

import (
	"os"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg == nil {
		t.Fatal("DefaultConfig() returned nil")
	}
	if cfg.Web.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Web.Port)
	}
	if cfg.Web.Host != "127.0.0.1" {
		t.Errorf("expected host 127.0.0.1, got %s", cfg.Web.Host)
	}
	if cfg.Surveillance.VideoRoot != "/Users/ted/mnt/disk_for_cam/@TimeLapse" {
		t.Errorf("unexpected video_root: %s", cfg.Surveillance.VideoRoot)
	}
	if cfg.Storage.DBPath != "data/db/index.db" {
		t.Errorf("unexpected db_path: %s", cfg.Storage.DBPath)
	}
	if cfg.Analysis.FPS != 1 {
		t.Errorf("expected fps 1, got %d", cfg.Analysis.FPS)
	}
	if cfg.Sidecar.Port != 9090 {
		t.Errorf("expected sidecar port 9090, got %d", cfg.Sidecar.Port)
	}
	if cfg.Sidecar.MaxRestarts != 3 {
		t.Errorf("expected max_restarts 3, got %d", cfg.Sidecar.MaxRestarts)
	}
}

func TestLoadConfig(t *testing.T) {
	// Write a test config
	tmpFile := t.TempDir() + "/test_config.yaml"
	yaml := []byte(`
web:
  host: "0.0.0.0"
  port: 9000
surveillance:
  video_root: "/custom/path"
analysis:
  fps: 5
sidecar:
  port: 9091
  max_restarts: 5
storage:
  db_path: "/custom/db.sqlite"
`)
	if err := os.WriteFile(tmpFile, yaml, 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if cfg.Web.Port != 9000 {
		t.Errorf("expected port 9000, got %d", cfg.Web.Port)
	}
	if cfg.Web.Host != "0.0.0.0" {
		t.Errorf("expected host 0.0.0.0, got %s", cfg.Web.Host)
	}
	if cfg.Analysis.FPS != 5 {
		t.Errorf("expected fps 5, got %d", cfg.Analysis.FPS)
	}
	if cfg.Sidecar.Port != 9091 {
		t.Errorf("expected sidecar port 9091, got %d", cfg.Sidecar.Port)
	}
	if cfg.Sidecar.MaxRestarts != 5 {
		t.Errorf("expected max_restarts 5, got %d", cfg.Sidecar.MaxRestarts)
	}
	// Non-config values should still use defaults
	if cfg.Analysis.DetectionConfidence != 0.5 {
		t.Errorf("expected default detection_confidence 0.5, got %f", cfg.Analysis.DetectionConfidence)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("expected error for missing config file")
	}
}
