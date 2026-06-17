package gpu

import "testing"

func TestParseNvidiaSMIRecommendsLargestMemoryGPU(t *testing.T) {
	output := `0, NVIDIA GeForce RTX 2060, GPU-2060, 6144, 4096
1, NVIDIA GeForce RTX 3060, GPU-3060, 12288, 10000
2, NVIDIA GeForce GTX 1060, GPU-1060, 6144, 5000`

	devices := parseNvidiaSMI(output)
	if len(devices) != 3 {
		t.Fatalf("expected 3 devices, got %d", len(devices))
	}
	rec := recommendNvidiaDevice(devices)
	if rec == nil {
		t.Fatal("expected a recommended device")
	}
	if rec.ID != "1" || rec.Name != "NVIDIA GeForce RTX 3060" {
		t.Fatalf("expected RTX 3060 id=1, got %#v", rec)
	}
}

func TestBuildDeviceResponseUsesNvidiaWhenAvailable(t *testing.T) {
	output := `0, NVIDIA GeForce GTX 1060, GPU-1060, 6144, 5000`
	resp := buildDeviceResponse(func() (string, error) {
		return output, nil
	}, "windows", "amd64")
	if resp.RecommendedBackend != "nvidia_cuda" {
		t.Fatalf("expected nvidia_cuda, got %s", resp.RecommendedBackend)
	}
	if resp.RecommendedDeviceID != "0" {
		t.Fatalf("expected device id 0, got %s", resp.RecommendedDeviceID)
	}
}
