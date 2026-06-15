package runtimeports

import (
	"net"
	"path/filepath"
	"testing"
)

func TestSuggestedOffsetForMainWorkspace(t *testing.T) {
	offset := SuggestedOffsetForCWD("/Users/ted/Documents/AiCam")
	if offset != 0 {
		t.Fatalf("expected main workspace offset 0, got %d", offset)
	}
}

func TestSuggestedOffsetForWorktreeIsStableAndNonZero(t *testing.T) {
	cwd := filepath.ToSlash("/Users/ted/.codex/worktrees/c474/AiCam")
	first := SuggestedOffsetForCWD(cwd)
	second := SuggestedOffsetForCWD(cwd)
	if first == 0 {
		t.Fatalf("expected non-zero offset for worktree")
	}
	if first != second {
		t.Fatalf("expected stable offset, got %d and %d", first, second)
	}
}

func TestFindOpenPortSkipsOccupiedPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen occupied: %v", err)
	}
	defer occupied.Close()

	port := occupied.Addr().(*net.TCPAddr).Port
	got, err := FindOpenPort("127.0.0.1", port, 0, 5)
	if err != nil {
		t.Fatalf("FindOpenPort: %v", err)
	}
	if got == port {
		t.Fatalf("expected occupied port %d to be skipped", port)
	}
}

func TestListenWithFallbackPrefersBaseWhenFree(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("probe listen: %v", err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	ln, got, err := ListenWithFallback("127.0.0.1", port, 0, 3)
	if err != nil {
		t.Fatalf("ListenWithFallback: %v", err)
	}
	defer ln.Close()
	if got != port {
		t.Fatalf("expected free base port %d, got %d", port, got)
	}
}
