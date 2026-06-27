package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhxiaom5/aicam/internal/api"
	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/sidecar"
	"github.com/zhxiaom5/aicam/internal/workers"
)

const realShandongRootEnv = "AICAM_E2E_VIDEO_ROOT"
const realShandongCamera = "山东老家天井2"
const realShandongDate = "20260321AM"

func TestFEAT012_SettingsVideoRootsPersistence(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	handler := &api.Handler{DB: database}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	body := map[string]any{
		"fps": 1,
		"video_roots": []map[string]any{
			{"name": "Root A", "path": "/tmp/root-a", "enabled": true, "watch_enabled": false},
			{"name": "Root B", "path": "/tmp/root-b", "enabled": true, "watch_enabled": true},
		},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	getResp, err := http.Get(srv.URL + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	var got map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}

	roots, ok := got["video_roots"].([]any)
	if !ok {
		t.Fatalf("expected video_roots array, got %#v", got["video_roots"])
	}
	if len(roots) != 2 {
		t.Fatalf("expected 2 video roots, got %d", len(roots))
	}
}

func TestFEAT012_ValidatePathEndpoint(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	handler := &api.Handler{DB: database}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	validDir := t.TempDir()
	invalidFile := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(invalidFile, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "dir", path: validDir, want: true},
		{name: "file", path: invalidFile, want: false},
		{name: "missing", path: filepath.Join(t.TempDir(), "missing"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]string{"path": tt.path})
			resp, err := http.Post(srv.URL+"/api/system/validate-path", "application/json", bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var got map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if valid, _ := got["valid"].(bool); valid != tt.want {
				t.Fatalf("valid=%v want %v body=%v", valid, tt.want, got)
			}
		})
	}
}

func TestFEAT012_ScanCandidatesAndFilteredRescan(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()

	makeVideo := func(root, cam, date, file string) {
		dir := filepath.Join(root, cam, date)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("dummy"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	makeVideo(rootA, "Cam-A", "20250101AM", "Cam-A-20250101-010101-1.mp4")
	makeVideo(rootA, "Cam-A", "20250102PM", "Cam-A-20250102-020202-2.mp4")
	makeVideo(rootB, "Cam-B", "20250103AM", "Cam-B-20250103-030303-3.mp4")

	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "A", "path": rootA, "enabled": true, "watch_enabled": false},
			{"name": "B", "path": rootB, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, rootA, []string{".mp4"})
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(sidecar.StatusResult{
			Ready: true,
			GPU:   true,
			Mode:  "mps/coreml",
		})
	})
	mockSidecar := httptest.NewServer(mux)
	defer mockSidecar.Close()
	client := sidecar.NewClient("127.0.0.1", 0)
	client.BaseURL = mockSidecar.URL

	handler := &api.Handler{DB: database, Scanner: scanner, SidecarClient: client}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	candidatesResp, err := http.Get(srv.URL + "/api/system/scan-candidates")
	if err != nil {
		t.Fatal(err)
	}
	defer candidatesResp.Body.Close()
	var candidates map[string]any
	if err := json.NewDecoder(candidatesResp.Body).Decode(&candidates); err != nil {
		t.Fatal(err)
	}
	if candidates["video_roots"] == nil {
		t.Fatalf("expected video_roots in candidates response")
	}

	var roots []db.VideoRoot
	if err := json.Unmarshal(mustJSON(database.MustListVideoRoots()), &roots); err != nil {
		t.Fatal(err)
	}
	if len(roots) != 2 {
		t.Fatalf("expected 2 roots, got %d", len(roots))
	}

	raw, _ := json.Marshal(map[string]any{
		"root_ids": []int{roots[0].ID},
		"dates":    []string{"20250101AM"},
		"mode":     "history",
	})
	resp, err := http.Post(srv.URL+"/api/system/rescan", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	var count int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM video_files").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 scanned video, got %d", count)
	}
}

func TestFEAT012_WatcherIndexesStableFile(t *testing.T) {
	root := t.TempDir()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "Watch Root", "path": root, "enabled": true, "watch_enabled": true},
		},
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, root, []string{".mp4"})
	watcher, err := workers.NewRootWatcher(database, scanner, []string{".mp4"})
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Stop()
	if err := watcher.Start(); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(root, "WatchCam", "20250104AM")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "WatchCam-20250104-040404-4.mp4")
	if err := os.WriteFile(path, []byte("stable-data"), 0644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		if err := database.Conn().QueryRow("SELECT COUNT(*) FROM video_files WHERE file_path = ?", path).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 1 {
			var tasks int
			if err := database.Conn().QueryRow("SELECT COUNT(*) FROM analysis_tasks").Scan(&tasks); err != nil {
				t.Fatal(err)
			}
			if tasks == 0 {
				t.Fatalf("expected analysis task for watched file")
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatal("watcher did not index file in time")
}

func TestFEAT012_RealScanCandidatesForShandongCamera(t *testing.T) {
	realShandongRoot := os.Getenv(realShandongRootEnv)
	if realShandongRoot == "" {
		t.Skipf("%s not set", realShandongRootEnv)
	}
	if _, err := os.Stat(filepath.Join(realShandongRoot, realShandongCamera)); err != nil {
		t.Skipf("real camera directory not available: %v", err)
	}

	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "@TimeLapse", "path": realShandongRoot, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, realShandongRoot, []string{".mp4"})
	handler := &api.Handler{DB: database, Scanner: scanner}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/system/scan-candidates")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var payload struct {
		VideoRoots []struct {
			Cameras []struct {
				Name  string   `json:"name"`
				Dates []string `json:"dates"`
			} `json:"cameras"`
		} `json:"video_roots"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}

	foundCamera := false
	foundDate := false
	for _, root := range payload.VideoRoots {
		for _, camera := range root.Cameras {
			if camera.Name != realShandongCamera {
				continue
			}
			foundCamera = true
			for _, date := range camera.Dates {
				if date == realShandongDate {
					foundDate = true
				}
			}
		}
	}

	if !foundCamera {
		t.Fatalf("expected camera %s in scan candidates", realShandongCamera)
	}
	if !foundDate {
		t.Fatalf("expected date %s for camera %s", realShandongDate, realShandongCamera)
	}
}

func TestFEAT012_RealRescanForShandongCameraCreatesTask(t *testing.T) {
	realShandongRoot := os.Getenv(realShandongRootEnv)
	if realShandongRoot == "" {
		t.Skipf("%s not set", realShandongRootEnv)
	}
	if _, err := os.Stat(filepath.Join(realShandongRoot, realShandongCamera)); err != nil {
		t.Skipf("real camera directory not available: %v", err)
	}

	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "@TimeLapse", "path": realShandongRoot, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, realShandongRoot, []string{".mp4"})
	result := scanner.ScanWithRequest(workers.ScanRequest{Dates: []string{realShandongDate}, Mode: "history"})
	if len(result.Errors) > 0 {
		t.Fatalf("scan errors: %v", result.Errors)
	}

	cameras, err := database.GetCameras()
	if err != nil {
		t.Fatal(err)
	}

	var cameraID int
	for _, camera := range cameras {
		if camera.Name == realShandongCamera {
			cameraID = camera.ID
			break
		}
	}
	if cameraID == 0 {
		t.Fatalf("camera %s not discovered", realShandongCamera)
	}

	var videos int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM video_files WHERE camera_id = ?", cameraID).Scan(&videos); err != nil {
		t.Fatal(err)
	}
	if videos == 0 {
		t.Fatal("expected real rescan to index at least one video")
	}

	var tasks int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM analysis_tasks").Scan(&tasks); err != nil {
		t.Fatal(err)
	}
	if tasks == 0 {
		t.Fatal("expected real rescan to create analysis task")
	}
}

func mustJSON(v any, err error) []byte {
	if err != nil {
		panic(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}
