package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhxiaom5/aicam/internal/api"
	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/sidecar"
	"github.com/zhxiaom5/aicam/internal/workers"
)

func setupTestDB(t *testing.T) *db.Database {
	t.Helper()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	// seed test data
	database.Conn().Exec("INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅', 1, 1)")
	database.Conn().Exec("INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (2, '儿童房', 2, 1)")
	database.Conn().Exec("INSERT INTO persons (id, label, category) VALUES (1, '小豆', 'child')")
	database.Conn().Exec("INSERT INTO persons (id, label, category) VALUES (2, '妈妈', 'family')")
	database.Conn().Exec("INSERT INTO persons (id, label, category) VALUES (3, '爸爸', 'family')")
	database.Conn().Exec("INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status) VALUES (1, 1, 1, '/videos/living-room.mp4', 'living-room.mp4', '2026-06-08T09:15:00', 60, 1024, 'done')")
	database.Conn().Exec("INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id, pose_keypoints, thumbnail_path) VALUES (1, 1, 1, '2026-06-08T09:15:00', 12, 'face', '[1,2,3,4]', 0.87, 1, '', '')")
	database.Conn().Exec("INSERT INTO analysis_tasks (id, video_file_id, task_type, status, priority, retry_count, error_message) VALUES (1, 1, 'analyze', 'processing', 0, 0, '')")
	database.Conn().Exec("INSERT INTO events (id, video_file_id, camera_id, event_type, severity, start_time, confidence) VALUES (1, 1, 1, 'climbing', 'high', '2026-06-08T09:15:00', 0.87)")
	database.Conn().Exec("INSERT INTO events (id, video_file_id, camera_id, event_type, severity, start_time, confidence) VALUES (2, 1, 1, 'danger_zone', 'high', '2026-06-08T10:30:00', 0.92)")
	if err := database.RebuildIdentityAppearancesForVideo(1, 10); err != nil {
		t.Fatalf("seed appearances: %v", err)
	}
	return database
}

func newTestServer(database *db.Database) *httptest.Server {
	handler := &api.Handler{DB: database}
	router := api.NewRouter(handler)
	return httptest.NewServer(router)
}

func TestSystemStatusEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/system/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var status db.SystemStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if status.CamerasTotal == 0 {
		t.Error("cameras_total should not be 0")
	}
	if status.TotalEvents == 0 {
		t.Error("total_events should not be 0")
	}
	if status.TotalFaceAppearances == 0 {
		t.Error("total_face_appearances should not be 0")
	}
	t.Logf("system status: cameras=%d events=%d", status.CamerasTotal, status.TotalEvents)
}

func TestGetCamerasEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/system/cameras")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var cams []db.Camera
	if err := json.NewDecoder(resp.Body).Decode(&cams); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(cams) != 2 {
		t.Errorf("expected 2 cameras, got %d", len(cams))
	}
	for _, c := range cams {
		if c.Name != "客厅" && c.Name != "儿童房" {
			t.Errorf("unexpected camera name: %s", c.Name)
		}
	}
}

func TestGetPersonsEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/persons")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var persons []db.Person
	if err := json.NewDecoder(resp.Body).Decode(&persons); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(persons) != 3 {
		t.Errorf("expected 3 persons, got %d", len(persons))
	}
}

func TestGetEventsEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/search/events")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var page struct {
		Total   int              `json:"total"`
		Results []db.EventResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(page.Results) != 2 || page.Total != 2 {
		t.Errorf("expected 2 events, got total=%d len=%d", page.Total, len(page.Results))
	}
}

func TestPersonsFilterByCategory(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/persons?category=child")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var persons []db.Person
	if err := json.NewDecoder(resp.Body).Decode(&persons); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(persons) != 1 || persons[0].Label != "小豆" {
		t.Errorf("child filter failed, got %d persons", len(persons))
	}
}

func TestRescanEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/system/rescan", "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	var result map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Without a scanner configured, rescan returns an error status
	if result["status"] == "" {
		t.Error("expected a status field in response")
	}
}

func TestRescanEndpointRejectsWhenGPUUnavailable(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	root := t.TempDir()
	videoDir := filepath.Join(root, "Cam-A", "20250101AM")
	if err := os.MkdirAll(videoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(videoDir, "Cam-A-20250101-010101-1.mp4"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "A", "path": root, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, root, []string{".mp4"})

	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(sidecar.StatusResult{
			Ready: false,
			GPU:   false,
			Mode:  "unavailable",
			Error: "GPU-only mode: person detector not on mps",
		})
	})
	mockSidecar := httptest.NewServer(mux)
	defer mockSidecar.Close()

	client := sidecar.NewClient("127.0.0.1", 0)
	client.BaseURL = mockSidecar.URL

	handler := &api.Handler{DB: database, Scanner: scanner, SidecarClient: client}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	raw, _ := json.Marshal(map[string]any{"mode": "history"})
	resp, err := http.Post(srv.URL+"/api/system/rescan", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", resp.StatusCode)
	}

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result["message"].(string), "GPU-only mode") {
		t.Fatalf("expected GPU-only message, got %v", result)
	}
}

func TestRescanEndpointBackfillsSummariesForHistoryMode(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	root := t.TempDir()
	videoDir := filepath.Join(root, "山东老家天井2", "20260321AM")
	if err := os.MkdirAll(videoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(videoDir, "正常-山东老家天井2-20260321-043838-1774039118.mp4")
	if err := os.WriteFile(videoPath, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "@TimeLapse", "path": root, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}
	roots, err := database.ListVideoRoots()
	if err != nil || len(roots) != 1 {
		t.Fatalf("list roots: %v len=%d", err, len(roots))
	}
	cam, err := database.FindOrCreateCamera(roots[0].ID, "山东老家天井2", filepath.Join(root, "山东老家天井2"))
	if err != nil {
		t.Fatal(err)
	}
	vf := &db.VideoFile{
		RootID:    roots[0].ID,
		CameraID:  cam.ID,
		FilePath:  videoPath,
		FileName:  filepath.Base(videoPath),
		StartTime: "2026-03-21T04:38:38Z",
		Status:    "done",
	}
	if err := database.InsertVideoFile(vf); err != nil {
		t.Fatal(err)
	}
	if err := database.InsertDetection(&db.Detection{
		VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-03-21T04:38:39Z", FrameOffsetSec: 1, DetectionType: "person", BBox: "[0,0,10,10]", Confidence: 0.9,
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.InsertEvent(&db.Event{
		CameraID: cam.ID, EventType: "danger_zone", Severity: "medium", StartTime: "2026-03-21T04:38:39Z", EndTime: "2026-03-21T04:38:40Z", Confidence: 0.8,
	}); err != nil {
		t.Fatal(err)
	}

	scanner := workers.NewScanner(database, root, []string{".mp4"})
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(sidecar.StatusResult{Ready: true, GPU: true, Mode: "coreml"})
	})
	mockSidecar := httptest.NewServer(mux)
	defer mockSidecar.Close()
	client := sidecar.NewClient("127.0.0.1", 0)
	client.BaseURL = mockSidecar.URL

	handler := &api.Handler{DB: database, Scanner: scanner, SidecarClient: client, SummaryWorker: workers.NewSummaryWorker(database)}
	srv := httptest.NewServer(api.NewRouter(handler))
	defer srv.Close()

	raw, _ := json.Marshal(map[string]any{
		"mode": "history", "root_ids": []int{roots[0].ID}, "camera_ids": []int{cam.ID}, "dates": []string{"20260321AM"},
	})
	resp, err := http.Post(srv.URL+"/api/system/rescan", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	summaries, err := database.GetSummaries("2026-03-21", &cam.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary backfilled, got %d", len(summaries))
	}
}

func TestUpdatePersonEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	req, _ := http.NewRequest("PUT", srv.URL+"/api/persons/1", strings.NewReader(`{"label":"小豆","category":"child"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT: %v", err)
	}
	defer resp.Body.Close()

	var result map[string]string
	json.NewDecoder(resp.Body).Decode(&result)

	if result["status"] != "ok" {
		t.Errorf("expected status ok, got %s", result["status"])
	}
}

func TestGetTasksEndpoint(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/tasks?status=processing")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var page map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatalf("decode: %v", err)
	}

	items, ok := page["items"].([]any)
	if !ok {
		t.Fatalf("expected items array, got %#v", page["items"])
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 task, got %d", len(items))
	}
	task, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("expected task object, got %#v", items[0])
	}
	if task["camera_name"] != "客厅" {
		t.Fatalf("expected camera_name 客厅, got %#v", task["camera_name"])
	}
}

func TestSearchFacesAllowsCameraOnlyQuery(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	srv := newTestServer(database)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/search/faces?camera_id=1")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var payload struct {
		Results []db.SearchResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(payload.Results) == 0 {
		t.Fatal("expected camera-only search to return real results")
	}
	if payload.Results[0].CameraName != "客厅" {
		t.Fatalf("expected camera 客厅, got %s", payload.Results[0].CameraName)
	}
}
