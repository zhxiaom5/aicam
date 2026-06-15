package metrics

import (
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	CPUUtilization    float64
	GPUUtilization    float64
	GPUMemoryUsed     float64
	GPUMemoryTotal    float64
	GPUStatsAvailable bool
	GPUStatsNote      string
}

var (
	cacheMu        sync.Mutex
	cachedSnapshot Snapshot
	cachedAt       time.Time
	snapshotTTL    = 2 * time.Second
	nowFunc        = time.Now
)

func Capture() Snapshot {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if shouldUseCached(cachedAt, nowFunc(), snapshotTTL) {
		return cachedSnapshot
	}
	cachedSnapshot = captureUncached()
	cachedAt = nowFunc()
	return cachedSnapshot
}

func captureUncached() Snapshot {
	snapshot := Snapshot{
		CPUUtilization:    captureCPUUtilization(),
		GPUStatsAvailable: false,
		GPUStatsNote:      defaultGPUNote(),
	}
	if gpu, ok := captureNvidiaGPU(); ok {
		snapshot.GPUUtilization = gpu.GPUUtilization
		snapshot.GPUMemoryUsed = gpu.GPUMemoryUsed
		snapshot.GPUMemoryTotal = gpu.GPUMemoryTotal
		snapshot.GPUStatsAvailable = true
		snapshot.GPUStatsNote = ""
	}
	return snapshot
}

func shouldUseCached(cachedAt, current time.Time, ttl time.Duration) bool {
	return !cachedAt.IsZero() && current.Sub(cachedAt) < ttl
}

func defaultGPUNote() string {
	if runtime.GOOS == "darwin" {
		return "当前 Apple Silicon / CoreML 路径未暴露实时 GPU 与显存指标"
	}
	return "当前环境未探测到可用 GPU 实时指标"
}

func captureCPUUtilization() float64 {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("top", "-l", "1", "-n", "0").Output()
		if err != nil {
			return 0
		}
		return parseDarwinTopCPU(string(out))
	case "linux":
		out, err := exec.Command("top", "-bn1").Output()
		if err != nil {
			return 0
		}
		return parseLinuxTopCPU(string(out))
	default:
		return 0
	}
}

func captureNvidiaGPU() (Snapshot, bool) {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return Snapshot{}, false
	}
	out, err := exec.Command("nvidia-smi", "--query-gpu=utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return Snapshot{}, false
	}
	util, used, total, ok := parseNvidiaSMI(string(out))
	if !ok {
		return Snapshot{}, false
	}
	return Snapshot{
		GPUUtilization: util,
		GPUMemoryUsed:  used / 1024,
		GPUMemoryTotal: total / 1024,
	}, true
}

var darwinCPURe = regexp.MustCompile(`CPU usage:\s*([0-9.]+)% user,\s*([0-9.]+)% sys`)
var linuxCPURe = regexp.MustCompile(`%Cpu\(s\):\s*([0-9.]+)\s*us,\s*([0-9.]+)\s*sy`)

func parseDarwinTopCPU(raw string) float64 {
	match := darwinCPURe.FindStringSubmatch(raw)
	if len(match) != 3 {
		return 0
	}
	user, err1 := strconv.ParseFloat(match[1], 64)
	sys, err2 := strconv.ParseFloat(match[2], 64)
	if err1 != nil || err2 != nil {
		return 0
	}
	return user + sys
}

func parseLinuxTopCPU(raw string) float64 {
	match := linuxCPURe.FindStringSubmatch(raw)
	if len(match) != 3 {
		return 0
	}
	user, err1 := strconv.ParseFloat(match[1], 64)
	sys, err2 := strconv.ParseFloat(match[2], 64)
	if err1 != nil || err2 != nil {
		return 0
	}
	return user + sys
}

func parseNvidiaSMI(raw string) (utilization, memoryUsedMB, memoryTotalMB float64, ok bool) {
	line := strings.TrimSpace(strings.Split(strings.TrimSpace(raw), "\n")[0])
	parts := strings.Split(line, ",")
	if len(parts) < 3 {
		return 0, 0, 0, false
	}
	utilization, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	memoryUsedMB, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	memoryTotalMB, err3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return utilization, memoryUsedMB, memoryTotalMB, true
}
