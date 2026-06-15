package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/aicam/internal/db"
	"github.com/aicam/internal/sidecar"
)

func setupTestDB(t *testing.T) *db.Database {
	t.Helper()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	return database
}

func TestGetInferenceStatusNilClient(t *testing.T) {
	// TC related: inference status with no sidecar
	database := setupTestDB(t)
	defer database.Close()

	h := &Handler{DB: database, SidecarClient: nil}
	router := NewRouter(h)
	srv := httptest.NewServer(router)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/system/inference-status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if result["ready"] != false {
		t.Errorf("expected ready=false when sidecar is nil, got %v", result["ready"])
	}
	if result["error"] == nil {
		t.Error("expected error message when sidecar is nil")
	}
}

func TestGetInferenceStatusWithClient(t *testing.T) {
	// Create a mock HTTP server mimicking the sidecar
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(sidecar.StatusResult{
			Ready: true,
			GPU:   true,
			Mode:  "mps",
			Models: map[string]sidecar.ModelStatus{
				"person_detector": {Ready: true, GPU: true, Mode: "mps", Device: "mps"},
			},
			Uptime: 1.5,
		})
	})
	mockSidecar := httptest.NewServer(mux)
	defer mockSidecar.Close()

	database := setupTestDB(t)
	defer database.Close()

	// Create a sidecar client pointing to the mock
	client := sidecar.NewClient("127.0.0.1", 0)
	client.BaseURL = mockSidecar.URL // Need to check if this field exists

	// Try with a client that may work
	h := &Handler{DB: database, SidecarClient: client}
	router := NewRouter(h)
	srv := httptest.NewServer(router)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/system/inference-status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	t.Logf("inference status: %v", result)
	if result["mode"] != "mps" {
		t.Fatalf("expected mode mps, got %v", result["mode"])
	}
}

func TestGetVideoStream(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	videoDir := t.TempDir()
	videoPath := filepath.Join(videoDir, "sample.mp4")
	videoBytes := []byte("fake-mp4-content")
	if err := os.WriteFile(videoPath, videoBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '山东老家天井2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, ?, 'sample.mp4', '2026-04-15T17:04:42', 600, ?, 'done')`,
		videoPath, len(videoBytes)); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/videos/18/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-3")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("expected Accept-Ranges bytes, got %q", got)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fake" {
		t.Fatalf("expected first 4 bytes, got %q", string(body))
	}
}

func TestSettingsRejectsInvalidFaceRecognitionThresholds(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	validBody := `{"face_confidence":0.65,"face_min_cluster_samples":5,"face_cluster_distance_threshold":0.42,"body_confidence":0.45,"body_min_cluster_samples":4,"body_cluster_distance_threshold":0.28,"identity_categories":[{"value":"child","label":"儿童","builtin":true},{"value":"family","label":"家人","builtin":true},{"value":"stranger","label":"陌生人","builtin":true},{"value":"unknown","label":"未分类","builtin":true},{"value":"visitor","label":"访客","builtin":false}]}`
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(validBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected valid settings to save, got %d", resp.StatusCode)
	}
	getResp, err := http.Get(srv.URL + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	var saved map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	rawCategories, ok := saved["identity_categories"].([]any)
	if !ok || len(rawCategories) != 5 {
		t.Fatalf("expected 5 identity categories, got %#v", saved["identity_categories"])
	}

	invalidBody := `{"face_confidence":0.65,"face_min_cluster_samples":5,"face_cluster_distance_threshold":0.42,"body_confidence":1.5,"body_min_cluster_samples":4,"body_cluster_distance_threshold":0.28}`
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(invalidBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid settings to return 400, got %d", resp.StatusCode)
	}

	invalidCategories := `{"identity_categories":[{"value":"family","label":"家人","builtin":true},{"value":"stranger","label":"陌生人","builtin":true},{"value":"unknown","label":"未分类","builtin":true}]}`
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(invalidCategories))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected missing reserved category to return 400, got %d", resp.StatusCode)
	}
}

func TestBodyRoutes(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO persons (id, label, category, face_count) VALUES (1, '张三', 'family', 1);
		INSERT INTO body_identities (id, label, category, appearance_count, linked_face_person_id, link_status)
		VALUES (1, 'Body-1', 'unknown', 3, NULL, 'unlinked')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/bodies")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var bodies []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&bodies); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 {
		t.Fatalf("expected 1 body, got %d", len(bodies))
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/bodies/1/link-face", bytes.NewBufferString(`{"person_id":1}`))
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for link-face, got %d", resp2.StatusCode)
	}

	resp3, err := http.Get(srv.URL + "/api/bodies")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if err := json.NewDecoder(resp3.Body).Decode(&bodies); err != nil {
		t.Fatal(err)
	}
	if got := bodies[0]["linked_face_label"]; got != "张三" {
		t.Fatalf("expected linked_face_label 张三, got %v", got)
	}
}

func TestReviewEventRoute(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO events (id, camera_id, event_type, severity, start_time, confidence, reviewed)
		VALUES (7, 1, 'fall', 'medium', '2026-06-15T03:34:00Z', 0.65, 0)`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/events/7/review", bytes.NewBufferString(`{"reviewed":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var reviewed int
	if err := database.Conn().QueryRow("SELECT reviewed FROM events WHERE id = 7").Scan(&reviewed); err != nil {
		t.Fatal(err)
	}
	if reviewed != 1 {
		t.Fatalf("expected reviewed=1, got %d", reviewed)
	}
}

func TestGetSearchEventsReturnsRealDetailsAndFallbackSnapshot(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, root_id, name, ss_camera_id, enabled, config) VALUES (1, 1, '正常-客厅摄像头2', 1, 1, '{}');
		INSERT INTO persons (id, label, category, face_count) VALUES (9, '阿姨', 'family', 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, end_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/videos/a.mp4', 'a.mp4', '2026-06-15T03:34:00Z', '2026-06-15T03:35:00Z', 60, 1234, 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, thumbnail_path)
		VALUES (101, 18, 1, '2026-06-15T03:34:21Z', 21, 'face', '[]', 0.91, 'face-101.jpg');
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, person_ids, detection_ids, confidence, snapshot_path, reviewed)
		VALUES (7, 1, 'fall', 'medium', '2026-06-15T03:34:21Z', '2026-06-15T03:34:27Z', '[9]', '[101]', 0.65, '', 0)`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/search/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var events []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}

	item := events[0]
	if got := item["end_time"]; got != "2026-06-15T03:34:27Z" {
		t.Fatalf("expected end_time to be populated, got %v", got)
	}
	if got := item["snapshot_url"]; got != "face-101.jpg" {
		t.Fatalf("expected fallback snapshot from detection thumbnail, got %v", got)
	}
	personLabels, ok := item["person_labels"].([]any)
	if !ok || len(personLabels) != 1 || personLabels[0] != "阿姨" {
		t.Fatalf("expected resolved person labels, got %#v", item["person_labels"])
	}
	if got := item["video_file_id"]; got != float64(18) {
		t.Fatalf("expected video_file_id 18, got %v", got)
	}
	if got := item["frame_offset_sec"]; got != float64(21) {
		t.Fatalf("expected frame_offset_sec 21, got %v", got)
	}
}

func TestGetThumbnail(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	thumbDir := t.TempDir()
	thumbPath := filepath.Join(thumbDir, "body-1.jpg")
	if err := os.WriteFile(thumbPath, []byte("fake-jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database, ThumbnailDir: thumbDir}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/thumbnails?path=body-1.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fake-jpeg" {
		t.Fatalf("unexpected thumbnail body %q", string(body))
	}
}
