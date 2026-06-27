package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/zhxiaom5/aicam/fnos-aicam-proxy/internal/proxy"
)

func main() {
	configPath := flag.String("config", envOrDefault("AICAM_PROXY_CONFIG", ""), "path to YAML config")
	flag.Parse()

	cfg, err := proxy.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	listener, err := net.Listen("tcp", cfg.ListenAddr())
	if err != nil {
		log.Fatalf("listen %s: %v", cfg.ListenAddr(), err)
	}
	defer listener.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := proxy.NewServer(cfg, log.Default())
	log.Printf("fnos-aicam-proxy listening on %s, forwarding to %s", cfg.ListenAddr(), cfg.UpstreamAddr())
	if err := server.Serve(ctx, listener); err != nil {
		log.Fatalf("proxy stopped: %v", err)
	}
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
