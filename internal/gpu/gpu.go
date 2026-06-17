package gpu

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	UUID          string `json:"uuid,omitempty"`
	Type          string `json:"type"`
	Backend       string `json:"backend"`
	MemoryTotalMB int    `json:"memory_total_mb,omitempty"`
	MemoryFreeMB  int    `json:"memory_free_mb,omitempty"`
}

type DeviceResponse struct {
	Platform            string   `json:"platform"`
	RecommendedBackend  string   `json:"recommended_backend"`
	RecommendedDeviceID string   `json:"recommended_device_id"`
	Devices             []Device `json:"devices"`
}

type NvidiaSMIRunner func() (string, error)

func DefaultNvidiaSMIRunner() (string, error) {
	cmd := exec.Command("nvidia-smi", "--query-gpu=index,name,uuid,memory.total,memory.free", "--format=csv,noheader,nounits")
	out, err := cmd.Output()
	return string(out), err
}

func DetectDevices() DeviceResponse {
	return BuildDeviceResponse(DefaultNvidiaSMIRunner)
}

func BuildDeviceResponse(runNvidiaSMI NvidiaSMIRunner) DeviceResponse {
	return buildDeviceResponse(runNvidiaSMI, runtime.GOOS, runtime.GOARCH)
}

func buildDeviceResponse(runNvidiaSMI NvidiaSMIRunner, goos, goarch string) DeviceResponse {
	resp := DeviceResponse{Platform: goos + "/" + goarch}
	if goos == "darwin" {
		resp.Devices = []Device{{
			ID:      "coreml",
			Name:    "Apple Silicon GPU/CoreML",
			Type:    "apple",
			Backend: "mac_coreml",
		}}
		resp.RecommendedBackend = "mac_coreml"
		resp.RecommendedDeviceID = "coreml"
		return resp
	}
	if runNvidiaSMI != nil {
		if out, err := runNvidiaSMI(); err == nil {
			devices := parseNvidiaSMI(out)
			if len(devices) > 0 {
				resp.Devices = devices
				resp.RecommendedBackend = "nvidia_cuda"
				if rec := recommendNvidiaDevice(devices); rec != nil {
					resp.RecommendedDeviceID = rec.ID
				}
				return resp
			}
		}
	}
	resp.RecommendedBackend = "unavailable"
	return resp
}

func parseNvidiaSMI(output string) []Device {
	devices := make([]Device, 0)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 5 {
			continue
		}
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		total, _ := strconv.Atoi(parts[3])
		free, _ := strconv.Atoi(parts[4])
		devices = append(devices, Device{
			ID:            parts[0],
			Name:          parts[1],
			UUID:          parts[2],
			Type:          "nvidia",
			Backend:       "nvidia_cuda",
			MemoryTotalMB: total,
			MemoryFreeMB:  free,
		})
	}
	return devices
}

func recommendNvidiaDevice(devices []Device) *Device {
	if len(devices) == 0 {
		return nil
	}
	best := devices[0]
	for _, dev := range devices[1:] {
		if dev.MemoryTotalMB > best.MemoryTotalMB {
			best = dev
			continue
		}
		if dev.MemoryTotalMB == best.MemoryTotalMB && dev.MemoryFreeMB > best.MemoryFreeMB {
			best = dev
		}
	}
	return &best
}
