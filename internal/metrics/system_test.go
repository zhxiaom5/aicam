package metrics

import (
	"testing"
	"time"
)

func TestParseDarwinTopCPU(t *testing.T) {
	raw := "CPU usage: 7.54% user, 5.66% sys, 86.78% idle"
	if got := parseDarwinTopCPU(raw); got != 13.2 {
		t.Fatalf("expected 13.2, got %.2f", got)
	}
}

func TestParseLinuxTopCPU(t *testing.T) {
	raw := "%Cpu(s):  3.0 us,  2.5 sy,  0.0 ni, 94.0 id"
	if got := parseLinuxTopCPU(raw); got != 5.5 {
		t.Fatalf("expected 5.5, got %.2f", got)
	}
}

func TestParseNvidiaSMI(t *testing.T) {
	util, used, total, ok := parseNvidiaSMI("23, 1843, 6144\n")
	if !ok {
		t.Fatal("expected parse success")
	}
	if util != 23 || used != 1843 || total != 6144 {
		t.Fatalf("unexpected values util=%.0f used=%.0f total=%.0f", util, used, total)
	}
}

func TestShouldUseCached(t *testing.T) {
	now := time.Date(2026, 6, 15, 1, 30, 0, 0, time.UTC)
	if !shouldUseCached(now.Add(-time.Second), now, 2*time.Second) {
		t.Fatal("expected fresh snapshot to use cache")
	}
	if shouldUseCached(now.Add(-3*time.Second), now, 2*time.Second) {
		t.Fatal("expected stale snapshot to miss cache")
	}
	if shouldUseCached(time.Time{}, now, 2*time.Second) {
		t.Fatal("expected zero timestamp to miss cache")
	}
}
