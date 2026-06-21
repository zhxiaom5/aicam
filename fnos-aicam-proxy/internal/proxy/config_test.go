package proxy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if got, want := cfg.ListenAddr(), "0.0.0.0:9087"; got != want {
		t.Fatalf("ListenAddr() = %q, want %q", got, want)
	}
	if got, want := cfg.UpstreamAddr(), "192.168.50.157:9087"; got != want {
		t.Fatalf("UpstreamAddr() = %q, want %q", got, want)
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("listen_host: 127.0.0.1\nlisten_port: 18080\nupstream_host: 192.168.50.20\nupstream_port: 8080\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig returned error: %v", err)
	}
	if got, want := cfg.ListenAddr(), "127.0.0.1:18080"; got != want {
		t.Fatalf("ListenAddr() = %q, want %q", got, want)
	}
	if got, want := cfg.UpstreamAddr(), "192.168.50.20:8080"; got != want {
		t.Fatalf("UpstreamAddr() = %q, want %q", got, want)
	}
}

func TestInvalidConfigFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("listen_host: ''\nlisten_port: 0\nupstream_host: ''\nupstream_port: 70000\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig returned nil error for invalid config")
	}
}
