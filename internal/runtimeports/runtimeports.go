package runtimeports

import (
	"fmt"
	"hash/fnv"
	"net"
	"path/filepath"
	"strings"
)

const defaultAttempts = 50

func IsWorktreePath(cwd string) bool {
	clean := filepath.ToSlash(cwd)
	return strings.Contains(clean, "/.codex/worktrees/") || strings.Contains(clean, "/.agents/worktrees/")
}

func SuggestedOffsetForCWD(cwd string) int {
	if !IsWorktreePath(cwd) {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(filepath.ToSlash(cwd)))
	return int(h.Sum32()%200) + 1
}

func FindOpenPort(host string, basePort int, offset int, attempts int) (int, error) {
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	start := basePort + offset
	for i := 0; i < attempts; i++ {
		port := start + i
		ln, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return port, nil
	}
	return 0, fmt.Errorf("no available port found for %s starting at %d after %d attempts", host, start, attempts)
}

func ListenWithFallback(host string, basePort int, offset int, attempts int) (net.Listener, int, error) {
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	start := basePort + offset
	for i := 0; i < attempts; i++ {
		port := start + i
		ln, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
		if err != nil {
			continue
		}
		return ln, port, nil
	}
	return nil, 0, fmt.Errorf("no available listener found for %s starting at %d after %d attempts", host, start, attempts)
}
