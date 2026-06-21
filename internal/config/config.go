package config

import (
	"net"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Surveillance SurveillanceConfig `yaml:"surveillance"`
	Analysis     AnalysisConfig     `yaml:"analysis"`
	Summary      SummaryConfig      `yaml:"summary"`
	Sidecar      SidecarConfig      `yaml:"sidecar"`
	Cameras      []CameraCfg        `yaml:"cameras"`
	Web          WebConfig          `yaml:"web"`
	Storage      StorageConfig      `yaml:"storage"`
}

type SurveillanceConfig struct {
	VideoRoot      string   `yaml:"video_root"`
	FileExtensions []string `yaml:"file_extensions"`
}

type AnalysisConfig struct {
	FPS                          int     `yaml:"fps"`
	FrameIntervalSec             float64 `yaml:"frame_interval_sec"`
	FrameExtractionMode          string  `yaml:"frame_extraction_mode"`
	SeekBatchSize                int     `yaml:"seek_batch_size"`
	DetectionConfidence          float64 `yaml:"detection_confidence"`
	FaceConfidence               float64 `yaml:"face_confidence"`
	FaceMinClusterSamples        int     `yaml:"face_min_cluster_samples"`
	FaceClusterDistanceThreshold float64 `yaml:"face_cluster_distance_threshold"`
	MaxGPUWorkers                int     `yaml:"max_gpu_workers"`
}

type SummaryConfig struct {
	ScheduleTime string `yaml:"schedule_time"`
	LookbackDays int    `yaml:"lookback_days"`
}

type CameraCfg struct {
	ID          int          `yaml:"id"`
	Name        string       `yaml:"name"`
	SSCameraID  int          `yaml:"ss_camera_id"`
	Enabled     bool         `yaml:"enabled"`
	DangerZones []DangerZone `yaml:"danger_zones"`
}

type DangerZone struct {
	Name    string      `yaml:"name"`
	Polygon [][]float64 `yaml:"polygon"`
}

type WebConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
}

type SidecarConfig struct {
	Host              string `yaml:"host"`
	Port              int    `yaml:"port"`
	VenvPath          string `yaml:"venv_path"`
	PythonBin         string `yaml:"python_bin"`
	BackendMode       string `yaml:"backend_mode"`
	GPUDeviceID       string `yaml:"gpu_device_id"`
	AutoInstall       bool   `yaml:"auto_install"`
	StartupTimeoutSec int    `yaml:"startup_timeout_sec"`
	MaxRestarts       int    `yaml:"max_restarts"`
}

type StorageConfig struct {
	DBPath        string `yaml:"db_path"`
	ThumbnailDir  string `yaml:"thumbnail_dir"`
	SnapshotDir   string `yaml:"snapshot_dir"`
	RetentionDays int    `yaml:"retention_days"`
}

func DefaultConfig() *Config {
	return &Config{
		Surveillance: SurveillanceConfig{
			VideoRoot:      "/Users/ted/mnt/disk_for_cam/@TimeLapse",
			FileExtensions: []string{".mp4", ".avi", ".h264"},
		},
		Analysis: AnalysisConfig{
			FPS:                          1,
			FrameIntervalSec:             1,
			FrameExtractionMode:          "fps",
			SeekBatchSize:                4,
			DetectionConfidence:          0.5,
			FaceConfidence:               0.65,
			FaceMinClusterSamples:        5,
			FaceClusterDistanceThreshold: 0.42,
			MaxGPUWorkers:                1,
		},
		Summary: SummaryConfig{
			ScheduleTime: "08:00",
			LookbackDays: 1,
		},
		Cameras: []CameraCfg{
			{ID: 1, Name: "客厅", SSCameraID: 1, Enabled: true},
			{ID: 2, Name: "儿童房", SSCameraID: 2, Enabled: true},
		},
		Web: WebConfig{
			Host: "127.0.0.1",
			Port: 8080,
		},
		Sidecar: SidecarConfig{
			Host:              "127.0.0.1",
			Port:              9090,
			VenvPath:          "pyserver/venv",
			PythonBin:         "",
			BackendMode:       "auto",
			GPUDeviceID:       "",
			AutoInstall:       true,
			StartupTimeoutSec: 30,
			MaxRestarts:       3,
		},
		Storage: StorageConfig{
			DBPath:        "data/db/index.db",
			ThumbnailDir:  "data/thumbnails",
			SnapshotDir:   "data/snapshots",
			RetentionDays: 90,
		},
	}
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cfg := DefaultConfig()
	if err := yaml.NewDecoder(f).Decode(cfg); err != nil {
		return nil, err
	}
	ApplyEnvOverrides(cfg)
	return cfg, nil
}

func ApplyEnvOverrides(cfg *Config) {
	if cfg == nil {
		return
	}
	if password := os.Getenv("AICAM_PASSWORD"); password != "" {
		cfg.Web.Password = password
	}
}

func ValidateSafeWebExposure(cfg *Config) error {
	return nil
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" || host == "localhost" {
		return true
	}
	if strings.Contains(host, ":") {
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
