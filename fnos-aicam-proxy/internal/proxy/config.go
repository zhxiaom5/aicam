package proxy

import (
	"fmt"
	"net"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

const (
	defaultListenHost   = "0.0.0.0"
	defaultListenPort   = 9087
	defaultUpstreamHost = "192.168.50.157"
	defaultUpstreamPort = 9087
)

type Config struct {
	ListenHost   string `yaml:"listen_host"`
	ListenPort   int    `yaml:"listen_port"`
	UpstreamHost string `yaml:"upstream_host"`
	UpstreamPort int    `yaml:"upstream_port"`
}

func DefaultConfig() Config {
	return Config{
		ListenHost:   defaultListenHost,
		ListenPort:   defaultListenPort,
		UpstreamHost: defaultUpstreamHost,
		UpstreamPort: defaultUpstreamPort,
	}
}

func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		return cfg, cfg.Validate()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return Config{}, err
		}
	}
	return cfg, cfg.Validate()
}

func (c Config) ListenAddr() string {
	return net.JoinHostPort(c.ListenHost, strconv.Itoa(c.ListenPort))
}

func (c Config) UpstreamAddr() string {
	return net.JoinHostPort(c.UpstreamHost, strconv.Itoa(c.UpstreamPort))
}

func (c Config) Validate() error {
	if c.ListenHost == "" {
		return fmt.Errorf("listen_host is required")
	}
	if c.UpstreamHost == "" {
		return fmt.Errorf("upstream_host is required")
	}
	if !validPort(c.ListenPort) {
		return fmt.Errorf("listen_port must be between 1 and 65535")
	}
	if !validPort(c.UpstreamPort) {
		return fmt.Errorf("upstream_port must be between 1 and 65535")
	}
	return nil
}

func validPort(port int) bool {
	return port >= 1 && port <= 65535
}
