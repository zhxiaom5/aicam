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
	return database
}

func TestPasswordAuthenticationIsDisabled(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	frontend := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>AiCam</html>"))
	})
	srv := httptest.NewServer(NewRouter(&Handler{DB: database, Password: "ted", FrontendFS: frontend}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET frontend: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected frontend 200, got %d body=%s", resp.StatusCode, string(body))
	}
	if !bytes.Contains(body, []byte("AiCam")) {
		t.Fatalf("expected frontend body, got %s", string(body))
	}

	apiResp, err := http.Get(srv.URL + "/api/system/status")
	if err != nil {
		t.Fatalf("GET api: %v", err)
	}
	defer apiResp.Body.Close()
	if apiResp.StatusCode != http.StatusOK {
		t.Fatalf("expected unauthenticated api 200 because auth is disabled, got %d", apiResp.StatusCode)
	}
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

func TestDeleteCameraEndpointCascade(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	videoPath := filepath.Join(t.TempDir(), "camera.mp4")
	if err := os.WriteFile(videoPath, []byte("real-video"), 0644); err != nil {
		t.Fatalf("write real video: %v", err)
	}
	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, root_id, name, source_path, ss_camera_id, enabled, config)
		VALUES (1, 1, '删除摄像头', '/videos/delete', 0, 1, '{}');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (11, 1, 1, ?, 'camera.mp4', '2026-06-17T10:00:00Z', 60, 12, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status)
		VALUES (101, 11, 'analyze', 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence)
		VALUES (1001, 11, 1, '2026-06-17T10:00:01Z', 1, 'face', 0.9);
		INSERT INTO identity_appearances (id, identity_type, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count)
		VALUES (301, 'face', 11, 1, '2026-06-17T10:00:01Z', '2026-06-17T10:00:02Z', 1, 2, 1);
		INSERT INTO events (id, video_file_id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence)
		VALUES (501, 11, 1, 'fall', 'medium', '2026-06-17T10:00:03Z', '2026-06-17T10:00:04Z', '[1001]', 0.8);
		INSERT INTO summaries (id, date, camera_id, content)
		VALUES (601, '2026-06-17', 1, '{}')`, videoPath); err != nil {
		t.Fatalf("seed camera data: %v", err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	req, err := http.NewRequest(http.MethodDelete, srv.URL+"/api/system/cameras/1", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE /api/system/cameras/1: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(body))
	}
	var payload struct {
		Status  string `json:"status"`
		Deleted struct {
			VideoFiles  int `json:"video_files"`
			Tasks       int `json:"tasks"`
			Detections  int `json:"detections"`
			Appearances int `json:"appearances"`
			Events      int `json:"events"`
			Summaries   int `json:"summaries"`
		} `json:"deleted"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Status != "ok" || payload.Deleted.VideoFiles != 1 || payload.Deleted.Tasks != 1 || payload.Deleted.Detections != 1 || payload.Deleted.Appearances != 1 || payload.Deleted.Events != 1 || payload.Deleted.Summaries != 1 {
		t.Fatalf("unexpected delete response: %+v", payload)
	}
	if _, err := os.Stat(videoPath); err != nil {
		t.Fatalf("real video file should remain: %v", err)
	}
}

func TestDeleteCameraEndpointMissingAndProcessing(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, root_id, name, source_path, ss_camera_id, enabled, config)
		VALUES (1, 1, '正在分析摄像头', '/videos/processing', 0, 1, '{}');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (11, 1, 1, '/tmp/processing.mp4', 'processing.mp4', '2026-06-17T10:00:00Z', 60, 12, 'processing');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status)
		VALUES (101, 11, 'analyze', 'processing')`); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/system/cameras/404", http.StatusNotFound},
		{"/api/system/cameras/1", http.StatusConflict},
	} {
		req, err := http.NewRequest(http.MethodDelete, srv.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("DELETE %s: %v", tc.path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("DELETE %s expected %d, got %d", tc.path, tc.want, resp.StatusCode)
		}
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

func TestGetVideoOverlayReturnsFaceFrames(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '山东老家天井2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/sample.mp4', 'sample.mp4', '2026-04-15T17:04:42Z', 600, 1, 'done');
		INSERT INTO persons (id, label, category, thumbnail_path, face_count) VALUES (7, '阿姨', 'family', '', 2);
		INSERT INTO identity_appearances (id, identity_type, person_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count)
		VALUES (51, 'face', 7, 18, 1, '2026-04-15T17:07:42Z', '2026-04-15T17:07:45Z', 180, 182, 2);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id)
		VALUES
		  (81, 18, 1, '2026-04-15T17:07:42Z', 180, 'face', '[100,120,200,260]', 0.91, 7),
		  (82, 18, 1, '2026-04-15T17:07:44Z', 182, 'face', '[180,200,320,360]', 0.95, 7)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=face&appearance_id=51")
	if err != nil {
		t.Fatalf("GET overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode overlay: %v", err)
	}
	if payload["mode"] != "face" {
		t.Fatalf("expected face mode, got %#v", payload["mode"])
	}
	if payload["coordinate_width"] != float64(1280) || payload["coordinate_height"] != float64(720) {
		t.Fatalf("expected overlay coordinate space 1280x720, got %vx%v", payload["coordinate_width"], payload["coordinate_height"])
	}
	frames, ok := payload["frames"].([]any)
	if !ok || len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %#v", payload["frames"])
	}
	firstFrame := frames[0].(map[string]any)
	boxes := firstFrame["boxes"].([]any)
	firstBox := boxes[0].(map[string]any)
	if firstBox["label"] != "阿姨" {
		t.Fatalf("expected label 阿姨, got %#v", firstBox["label"])
	}
	if firstBox["type"] != "face" {
		t.Fatalf("expected face box, got %#v", firstBox["type"])
	}
}

func TestMergePersonsAPIUsesTargetIDAndRejectsInvalidTarget(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, 'cam', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/sample.mp4', 'sample.mp4', '2026-06-17T10:00:00Z', 60, 1, 'done');
		INSERT INTO persons (id, label, category, face_count, is_merged) VALUES (1, 'A', 'unknown', 1, 0), (2, 'B', 'unknown', 1, 0);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id)
		VALUES (81, 18, 1, '2026-06-17T10:00:01Z', 1, 'face', '[0,0,10,10]', 0.8, 1),
		       (82, 18, 1, '2026-06-17T10:00:02Z', 2, 'face', '[0,0,10,10]', 0.9, 2)`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	invalidBody := bytes.NewBufferString(`{"person_ids":[1,2],"target_id":99,"target_label":"B"}`)
	invalidResp, err := http.Post(srv.URL+"/api/persons/merge", "application/json", invalidBody)
	if err != nil {
		t.Fatalf("POST invalid merge: %v", err)
	}
	defer invalidResp.Body.Close()
	if invalidResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid target to return 400, got %d", invalidResp.StatusCode)
	}

	validBody := bytes.NewBufferString(`{"person_ids":[1,2],"target_id":2,"target_label":"B"}`)
	validResp, err := http.Post(srv.URL+"/api/persons/merge", "application/json", validBody)
	if err != nil {
		t.Fatalf("POST valid merge: %v", err)
	}
	defer validResp.Body.Close()
	if validResp.StatusCode != http.StatusOK {
		t.Fatalf("expected valid merge 200, got %d", validResp.StatusCode)
	}
	var targetDetections int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM detections WHERE person_id = 2").Scan(&targetDetections); err != nil {
		t.Fatalf("query target detections: %v", err)
	}
	if targetDetections != 2 {
		t.Fatalf("expected detections to move to target 2, got %d", targetDetections)
	}
}

func TestGetVideoOverlayReturnsUnknownFaceFramesByTimeRange(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '正常-山东老家天井2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/sample.mp4', 'sample.mp4', '2026-06-17T14:57:33Z', 180, 1, 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id)
		VALUES
		  (81, 18, 1, '2026-06-17T14:58:33Z', 60, 'face', '[396,309,419,338]', 0.79, NULL),
		  (82, 18, 1, '2026-06-17T14:58:35Z', 62, 'face', '[382,484,423,527]', 0.73, NULL),
		  (83, 18, 1, '2026-06-17T14:59:00Z', 87, 'face', '[10,10,20,20]', 0.55, NULL)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=face&start_offset_sec=60&end_offset_sec=62")
	if err != nil {
		t.Fatalf("GET unknown face overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode overlay: %v", err)
	}
	frames := payload["frames"].([]any)
	if len(frames) != 2 {
		t.Fatalf("expected 2 unknown face frames, got %#v", payload["frames"])
	}
	firstBox := frames[0].(map[string]any)["boxes"].([]any)[0].(map[string]any)
	if firstBox["label"] != "未识别人脸" || firstBox["type"] != "face" {
		t.Fatalf("expected unknown face box, got %#v", firstBox)
	}
}

func TestGetVideoOverlayReturnsUnknownBodyFramesByTimeRange(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '正常-山东老家天井2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/sample.mp4', 'sample.mp4', '2026-06-17T14:57:33Z', 180, 1, 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, body_identity_id)
		VALUES
		  (91, 18, 1, '2026-06-17T14:58:33Z', 60, 'person', '[356,302,466,555]', 0.78, NULL),
		  (92, 18, 1, '2026-06-17T14:58:35Z', 62, 'person', '[346,450,477,702]', 0.86, NULL),
		  (93, 18, 1, '2026-06-17T14:59:00Z', 87, 'person', '[10,10,20,20]', 0.55, NULL)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=body&start_offset_sec=60&end_offset_sec=62")
	if err != nil {
		t.Fatalf("GET unknown body overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode overlay: %v", err)
	}
	frames := payload["frames"].([]any)
	if len(frames) != 2 {
		t.Fatalf("expected 2 unknown body frames, got %#v", payload["frames"])
	}
	firstBox := frames[0].(map[string]any)["boxes"].([]any)[0].(map[string]any)
	if firstBox["label"] != "未识别人形" || firstBox["type"] != "body" {
		t.Fatalf("expected unknown body box, got %#v", firstBox)
	}
}

func TestGetVideoOverlayReturnsWholeVideoIdentityTrack(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '正常-客厅摄像头2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/sample.mp4', 'sample.mp4', '2026-06-14T19:33:34Z', 360, 1, 'done');
		INSERT INTO persons (id, label, category, thumbnail_path, face_count) VALUES (7, '阿姨', 'family', '', 2);
		INSERT INTO identity_appearances (id, identity_type, person_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count)
		VALUES
		  (51, 'face', 7, 18, 1, '2026-06-14T19:34:34Z', '2026-06-14T19:34:38Z', 60, 64, 2),
		  (52, 'face', 7, 18, 1, '2026-06-14T19:35:34Z', '2026-06-14T19:35:34Z', 120, 120, 1);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id)
		VALUES
		  (81, 18, 1, '2026-06-14T19:34:34Z', 60, 'face', '[100,120,200,260]', 0.91, 7),
		  (82, 18, 1, '2026-06-14T19:34:38Z', 64, 'face', '[180,200,320,360]', 0.95, 7),
		  (83, 18, 1, '2026-06-14T19:35:34Z', 120, 'face', '[300,220,360,290]', 0.79, 7)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=face&appearance_id=52&scope=video")
	if err != nil {
		t.Fatalf("GET overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode overlay: %v", err)
	}
	frames := payload["frames"].([]any)
	if len(frames) != 3 {
		t.Fatalf("expected whole-video identity track with 3 frames, got %#v", payload["frames"])
	}
	firstFrame := frames[0].(map[string]any)
	if firstFrame["frame_offset_sec"] != float64(60) {
		t.Fatalf("expected first frame at 60s, got %#v", firstFrame["frame_offset_sec"])
	}
}

func TestGetVideoOverlayFallsBackForEventWithoutDetectionIDs(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '正常-客厅摄像头2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/event.mp4', 'event.mp4', '2026-06-15T03:33:00Z', 120, 1, 'done');
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence)
		VALUES (7, 1, 'fall', 'medium', '2026-06-15T03:34:00Z', '2026-06-15T03:34:02Z', '[]', 0.65);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence)
		VALUES
		  (101, 18, 1, '2026-06-15T03:34:00Z', 60, 'person', '[200,100,320,300]', 0.66),
		  (102, 18, 1, '2026-06-15T03:34:02Z', 62, 'person', '[210,110,330,310]', 0.67)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=event&event_id=7&start_offset_sec=60&end_offset_sec=62")
	if err != nil {
		t.Fatalf("GET event overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode event overlay: %v", err)
	}
	frames, ok := payload["frames"].([]any)
	if !ok || len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %#v", payload["frames"])
	}
	firstFrame := frames[0].(map[string]any)
	boxes := firstFrame["boxes"].([]any)
	firstBox := boxes[0].(map[string]any)
	if firstBox["type"] != "event-person" {
		t.Fatalf("expected event-person box, got %#v", firstBox["type"])
	}
	if firstBox["label"] != "跌倒/躺倒" {
		t.Fatalf("expected fall label, got %#v", firstBox["label"])
	}
}

func TestGetVideoOverlayUsesEventDetectionIDsBeforeStaticBBox(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '正常-客厅摄像头2', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/tmp/event.mp4', 'event.mp4', '2026-06-16T04:55:12Z', 127, 1, 'done');
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, detection_ids, bbox, confidence)
		VALUES (7, 1, 'fall', 'medium', '2026-06-16T04:56:46Z', '2026-06-16T04:56:46Z', '[101]', '[817.75,453.25,885.25,693.75]', 0.65);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence)
		VALUES
		  (101, 18, 1, '2026-06-16T04:56:46Z', 94, 'person', '[200,100,320,300]', 0.66)`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/videos/18/overlay?mode=event&event_id=7&start_offset_sec=94&end_offset_sec=94")
	if err != nil {
		t.Fatalf("GET event overlay: %v", err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode event overlay: %v", err)
	}
	frames := payload["frames"].([]any)
	firstFrame := frames[0].(map[string]any)
	boxes := firstFrame["boxes"].([]any)
	firstBox := boxes[0].(map[string]any)
	bbox := firstBox["bbox"].([]any)
	if bbox[0].(float64) != 200 || bbox[1].(float64) != 100 || bbox[2].(float64) != 320 || bbox[3].(float64) != 300 {
		t.Fatalf("expected detection bbox, got %#v", firstBox["bbox"])
	}
}

func TestGetTasksReturnsPerformance(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (21, 1, 1, '/tmp/perf.mp4', 'perf.mp4', '2026-06-16T00:00:00Z', 60, 1, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status, performance_json)
		VALUES (31, 21, 'analyze', 'done', '{"frames":30,"slowest_stage":"sidecar_detect_ms"}')`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("GET /api/tasks: %v", err)
	}
	defer resp.Body.Close()

	var page map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatalf("decode tasks: %v", err)
	}
	if page["total"] != float64(1) || page["limit"] != float64(50) || page["offset"] != float64(0) {
		t.Fatalf("unexpected page metadata: %#v", page)
	}
	tasks, ok := page["items"].([]any)
	if !ok {
		t.Fatalf("expected items array, got %#v", page["items"])
	}
	if len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(tasks))
	}
	task, ok := tasks[0].(map[string]any)
	if !ok {
		t.Fatalf("expected task object, got %#v", tasks[0])
	}
	perf, ok := task["performance"].(map[string]any)
	if !ok {
		t.Fatalf("expected performance object, got %#v", task["performance"])
	}
	if perf["slowest_stage"] != "sidecar_detect_ms" {
		t.Fatalf("unexpected performance: %#v", perf)
	}
}

func TestGetTasksFiltersByVideoDate(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status) VALUES
		  (21, 1, 1, '/tmp/a.mp4', 'a.mp4', '2026-06-16T00:00:00Z', 60, 1, 'done'),
		  (22, 1, 1, '/tmp/b.mp4', 'b.mp4', '2026-06-15T00:00:00Z', 60, 1, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status) VALUES
		  (31, 21, 'analyze', 'done'),
		  (32, 22, 'analyze', 'done')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/tasks?date=2026-06-16")
	if err != nil {
		t.Fatalf("GET /api/tasks?date=...: %v", err)
	}
	defer resp.Body.Close()

	var page map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	if page["total"] != float64(1) {
		t.Fatalf("expected one task for date filter, got %#v", page)
	}
	items := page["items"].([]any)
	item := items[0].(map[string]any)
	if item["file_name"] != "a.mp4" {
		t.Fatalf("expected only a.mp4, got %#v", item)
	}
}

func TestPostRerunTaskRequeuesVideo(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status, analyzed_frames, last_analyzed_offset)
		VALUES (21, 1, 1, '/tmp/rerun.mp4', 'rerun.mp4', '2026-06-16T00:00:00Z', 0, 1, 'done', 60, 59);
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status, performance_json)
		VALUES (31, 21, 'analyze', 'done', '{"frames":60}');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence)
		VALUES
		  (41, 21, 1, '2026-06-16T00:00:02Z', 2, 'face', 0.9),
		  (42, 21, 1, '2026-06-16T00:00:05Z', 5, 'person', 0.8);
		INSERT INTO identity_appearances (id, identity_type, person_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count)
		VALUES (51, 'face', 1, 21, 1, '2026-06-16T00:00:02Z', '2026-06-16T00:00:03Z', 2, 3, 1);
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence)
		VALUES (61, 1, 'fall', 'medium', '2026-06-16T00:00:02Z', '2026-06-16T00:00:03Z', '[41]', 0.8);
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence)
		VALUES (62, 1, 'fall', 'medium', '2026-06-16T00:00:04Z', '2026-06-16T00:00:05Z', '[]', 0.7);
		INSERT INTO summaries (id, date, camera_id, content) VALUES (71, '2026-06-16', 1, '{}')`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/tasks/31/rerun", "application/json", bytes.NewBufferString("{}"))
	if err != nil {
		t.Fatalf("POST /api/tasks/31/rerun: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(body))
	}

	var status string
	var frames int
	var offset float64
	if err := database.Conn().QueryRow("SELECT status, analyzed_frames, last_analyzed_offset FROM video_files WHERE id = 21").Scan(&status, &frames, &offset); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || frames != 0 || offset != 0 {
		t.Fatalf("expected video reset to pending/0/0, got %s/%d/%f", status, frames, offset)
	}
	for _, table := range []string{"detections", "identity_appearances", "events", "summaries"} {
		var count int
		query := "SELECT COUNT(*) FROM " + table
		if err := database.Conn().QueryRow(query).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("expected %s cleared, got %d rows", table, count)
		}
	}
	var taskCount int
	var newStatus string
	if err := database.Conn().QueryRow("SELECT COUNT(*), COALESCE(MAX(status), '') FROM analysis_tasks WHERE video_file_id = 21").Scan(&taskCount, &newStatus); err != nil {
		t.Fatal(err)
	}
	if taskCount != 1 || newStatus != "pending" {
		t.Fatalf("expected one pending task, got count=%d status=%s", taskCount, newStatus)
	}
}

func TestPostReaggregateTaskRebuildsClustersWithoutClearingDetections(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if err := database.SaveSettings(map[string]interface{}{
		"face_confidence":                 0.65,
		"face_min_cluster_samples":        2,
		"face_cluster_distance_threshold": 0.42,
		"body_confidence":                 0.45,
		"body_min_cluster_samples":        2,
		"body_cluster_distance_threshold": 0.28,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status, analyzed_frames, last_analyzed_offset)
		VALUES (21, 1, 1, '/tmp/reaggregate.mp4', 'reaggregate.mp4', '2026-06-16T00:00:00Z', 60, 1, 'done', 60, 59);
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status, performance_json)
		VALUES (31, 21, 'analyze', 'done', '{"frames":60}');
		INSERT INTO persons (id, label, category, face_count, is_merged) VALUES (1, 'old-face', 'unknown', 1, 0);
		INSERT INTO body_identities (id, label, category, appearance_count, link_status, is_merged) VALUES (1, 'old-body', 'unknown', 1, 'unlinked', 0);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence, thumbnail_path, face_embedding, body_embedding)
		VALUES
		  (41, 21, 1, '2026-06-16T00:00:02Z', 2, 'face', 0.92, '/tmp/face-a.jpg', x'0000803f0000803f', NULL),
		  (42, 21, 1, '2026-06-16T00:00:04Z', 4, 'face', 0.93, '/tmp/face-b.jpg', x'0000803f0000803f', NULL),
		  (43, 21, 1, '2026-06-16T00:00:02Z', 2, 'person', 0.88, '/tmp/body-a.jpg', NULL, x'0000803f0000803f'),
		  (44, 21, 1, '2026-06-16T00:00:05Z', 5, 'person', 0.89, '/tmp/body-b.jpg', NULL, x'0000803f0000803f');
		INSERT INTO identity_appearances (id, identity_type, person_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count)
		VALUES (51, 'face', 1, 21, 1, '2026-06-16T00:00:02Z', '2026-06-16T00:00:03Z', 2, 3, 1);
		INSERT INTO events (id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence)
		VALUES (61, 1, 'fall', 'medium', '2026-06-16T00:00:02Z', '2026-06-16T00:00:03Z', '[43]', 0.8);
		INSERT INTO summaries (id, date, camera_id, content) VALUES (71, '2026-06-16', 1, '{}')`); err != nil {
		t.Fatal(err)
	}

	h := &Handler{DB: database, SummaryWorker: workers.NewSummaryWorker(database)}
	srv := httptest.NewServer(NewRouter(h))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/tasks/31/reaggregate", "application/json", bytes.NewBufferString("{}"))
	if err != nil {
		t.Fatalf("POST /api/tasks/31/reaggregate: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(body))
	}

	var detectionCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM detections WHERE video_file_id = 21").Scan(&detectionCount); err != nil {
		t.Fatal(err)
	}
	if detectionCount != 4 {
		t.Fatalf("expected detections preserved, got %d", detectionCount)
	}

	var faceAppearanceCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE video_file_id = 21 AND identity_type = 'face'").Scan(&faceAppearanceCount); err != nil {
		t.Fatal(err)
	}
	if faceAppearanceCount == 0 {
		t.Fatal("expected face identity appearances rebuilt")
	}

	var bodyAppearanceCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE video_file_id = 21 AND identity_type = 'body'").Scan(&bodyAppearanceCount); err != nil {
		t.Fatal(err)
	}
	if bodyAppearanceCount == 0 {
		t.Fatal("expected body identity appearances rebuilt")
	}

	var eventCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM events WHERE id = 61").Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("expected existing events preserved, got %d", eventCount)
	}

	var summaryCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM summaries WHERE date = '2026-06-16' AND camera_id = 1").Scan(&summaryCount); err != nil {
		t.Fatal(err)
	}
	if summaryCount != 1 {
		t.Fatalf("expected summary regenerated, got %d", summaryCount)
	}
}

func TestPostBatchRerunTasks(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status) VALUES
		  (21, 1, 1, '/tmp/r1.mp4', 'r1.mp4', '2026-06-16T00:00:00Z', 60, 1, 'done'),
		  (22, 1, 1, '/tmp/r2.mp4', 'r2.mp4', '2026-06-16T01:00:00Z', 60, 1, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status) VALUES
		  (31, 21, 'analyze', 'done'),
		  (32, 22, 'analyze', 'done')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/tasks/batch/rerun", "application/json", bytes.NewBufferString(`{"camera_ids":[1],"dates":["2026-06-16"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var pending int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'pending'").Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 2 {
		t.Fatalf("expected 2 pending rerun tasks, got %d", pending)
	}
}

func TestPostBatchReaggregateTasks(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()
	if err := database.SaveSettings(map[string]interface{}{
		"face_confidence":                 0.65,
		"face_min_cluster_samples":        2,
		"face_cluster_distance_threshold": 0.42,
		"body_confidence":                 0.45,
		"body_min_cluster_samples":        2,
		"body_cluster_distance_threshold": 0.28,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, '客厅摄像头', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status) VALUES
		  (21, 1, 1, '/tmp/r1.mp4', 'r1.mp4', '2026-06-16T00:00:00Z', 60, 1, 'done'),
		  (22, 1, 1, '/tmp/r2.mp4', 'r2.mp4', '2026-06-16T01:00:00Z', 60, 1, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status) VALUES
		  (31, 21, 'analyze', 'done'),
		  (32, 22, 'analyze', 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence, thumbnail_path, face_embedding, body_embedding) VALUES
		  (41, 21, 1, '2026-06-16T00:00:02Z', 2, 'face', 0.92, '/tmp/face-a.jpg', x'0000803f0000803f', NULL),
		  (42, 21, 1, '2026-06-16T00:00:04Z', 4, 'face', 0.93, '/tmp/face-b.jpg', x'0000803f0000803f', NULL),
		  (43, 21, 1, '2026-06-16T00:00:02Z', 2, 'person', 0.88, '/tmp/body-a.jpg', NULL, x'0000803f0000803f'),
		  (44, 21, 1, '2026-06-16T00:00:05Z', 5, 'person', 0.89, '/tmp/body-b.jpg', NULL, x'0000803f0000803f'),
		  (45, 22, 1, '2026-06-16T01:00:02Z', 2, 'face', 0.92, '/tmp/face-c.jpg', x'0000803f0000803f', NULL),
		  (46, 22, 1, '2026-06-16T01:00:04Z', 4, 'face', 0.93, '/tmp/face-d.jpg', x'0000803f0000803f', NULL),
		  (47, 22, 1, '2026-06-16T01:00:02Z', 2, 'person', 0.88, '/tmp/body-c.jpg', NULL, x'0000803f0000803f'),
		  (48, 22, 1, '2026-06-16T01:00:05Z', 5, 'person', 0.89, '/tmp/body-d.jpg', NULL, x'0000803f0000803f')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database, SummaryWorker: workers.NewSummaryWorker(database)}))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/tasks/batch/reaggregate", "application/json", bytes.NewBufferString(`{"camera_ids":[1],"dates":["2026-06-16"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var appearanceCount int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM identity_appearances").Scan(&appearanceCount); err != nil {
		t.Fatal(err)
	}
	if appearanceCount == 0 {
		t.Fatal("expected batch reaggregate to rebuild appearances")
	}
}

func TestSettingsRejectsInvalidFaceRecognitionThresholds(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	validBody := `{"frame_extraction_mode":"seek","frame_interval_sec":2,"seek_batch_size":4,"face_confidence":0.65,"face_min_cluster_samples":5,"face_cluster_distance_threshold":0.42,"body_confidence":0.45,"body_min_cluster_samples":4,"body_cluster_distance_threshold":0.28,"danger_zone_confidence":0.85,"fall_aspect_ratio_threshold":1.5,"fall_confidence":0.65,"child_alone_confidence":0.8,"stranger_near_child_distance_ratio":0.15,"stranger_near_child_confidence":0.7,"identity_categories":[{"value":"child","label":"儿童","builtin":true},{"value":"family","label":"家人","builtin":true},{"value":"stranger","label":"陌生人","builtin":true},{"value":"unknown","label":"未分类","builtin":true},{"value":"visitor","label":"访客","builtin":false}]}`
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
	if saved["frame_extraction_mode"] != "seek" || saved["frame_interval_sec"] != float64(2) || saved["seek_batch_size"] != float64(4) {
		t.Fatalf("expected seek extraction settings, got %#v", saved)
	}
	if saved["danger_zone_confidence"] != float64(0.85) || saved["fall_aspect_ratio_threshold"] != float64(1.5) || saved["stranger_near_child_distance_ratio"] != float64(0.15) {
		t.Fatalf("expected danger rule settings to persist, got %#v", saved)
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

	invalidDangerRule := `{"stranger_near_child_distance_ratio":1.5}`
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(invalidDangerRule))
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
		t.Fatalf("expected invalid danger rule settings to return 400, got %d", resp.StatusCode)
	}

	invalidMode := `{"frame_extraction_mode":"turbo"}`
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(invalidMode))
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
		t.Fatalf("expected invalid extraction mode to return 400, got %d", resp.StatusCode)
	}

	invalidSeekBatch := `{"seek_batch_size":17}`
	req, err = http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(invalidSeekBatch))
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
		t.Fatalf("expected invalid seek_batch_size to return 400, got %d", resp.StatusCode)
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

func TestSettingsSaveInferenceBackend(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	body := `{"inference_backend_mode":"nvidia_cuda","inference_gpu_device_id":"1","inference_gpu_device_name":"NVIDIA GeForce RTX 3060"}`
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected valid inference settings to save, got %d", resp.StatusCode)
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
	if saved["inference_backend_mode"] != "nvidia_cuda" {
		t.Fatalf("expected nvidia_cuda, got %#v", saved["inference_backend_mode"])
	}

	invalidReq, err := http.NewRequest(http.MethodPut, srv.URL+"/api/settings", bytes.NewBufferString(`{"inference_backend_mode":"cpu"}`))
	if err != nil {
		t.Fatal(err)
	}
	invalidResp, err := http.DefaultClient.Do(invalidReq)
	if err != nil {
		t.Fatal(err)
	}
	defer invalidResp.Body.Close()
	if invalidResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid inference backend to return 400, got %d", invalidResp.StatusCode)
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

	var page struct {
		Total   int              `json:"total"`
		Results []map[string]any `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Results) != 1 {
		t.Fatalf("expected 1 event, got total=%d len=%d", page.Total, len(page.Results))
	}

	item := page.Results[0]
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

func TestSearchRawViewsReturnDetectionEvidence(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, root_id, name, ss_camera_id, enabled, config) VALUES (1, 1, 'cam', 1, 1, '{}');
		INSERT INTO persons (id, label, category, face_count) VALUES (9, '阿姨', 'family', 1);
		INSERT INTO body_identities (id, label, category, appearance_count, link_status) VALUES (11, 'Body-A', 'unknown', 1, 'unlinked');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, end_time, duration_sec, file_size, status)
		VALUES (18, 1, 1, '/videos/a.mp4', 'a.mp4', '2026-06-15T03:34:00Z', '2026-06-15T03:35:00Z', 60, 1234, 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, thumbnail_path, person_id, body_identity_id)
		VALUES
		  (101, 18, 1, '2026-06-15T03:34:21Z', 21, 'face', '[1,2,3,4]', 0.91, 'face-101.jpg', 9, NULL),
		  (102, 18, 1, '2026-06-15T03:34:22Z', 22, 'person', '[10,20,30,40]', 0.81, 'body-102.jpg', NULL, 11);
		INSERT INTO events (id, video_file_id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence, reviewed)
		VALUES (7, 18, 1, 'fall', 'medium', '2026-06-15T03:34:22Z', '2026-06-15T03:34:25Z', '[102]', 0.65, 0)`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	for _, tc := range []struct {
		name      string
		path      string
		wantType  string
		wantRawID float64
		wantLabel string
		wantEvent bool
	}{
		{name: "face", path: "/api/search/faces?view=raw", wantType: "face", wantRawID: 101, wantLabel: "阿姨"},
		{name: "body", path: "/api/search/bodies?view=raw", wantType: "body", wantRawID: 102, wantLabel: "Body-A"},
		{name: "event", path: "/api/search/events?view=raw", wantType: "event", wantRawID: 102, wantLabel: "跌倒/躺倒", wantEvent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Get(srv.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var payload struct {
				Total   int              `json:"total"`
				Results []map[string]any `json:"results"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Total != 1 || len(payload.Results) != 1 {
				t.Fatalf("expected one raw result, got %+v", payload)
			}
			got := payload.Results[0]
			if got["raw_detection_id"] != tc.wantRawID || got["identity_type"] != tc.wantType || got["identity_label"] != tc.wantLabel {
				t.Fatalf("unexpected raw result: %#v", got)
			}
			if got["raw"] != true {
				t.Fatalf("expected raw=true, got %#v", got["raw"])
			}
			if tc.wantEvent && got["event_id"] != float64(7) {
				t.Fatalf("expected event_id 7, got %#v", got["event_id"])
			}
		})
	}
}

func TestGetSearchBodiesIncludesUnknownAppearances(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	if _, err := database.Conn().Exec(`
		INSERT INTO cameras (id, root_id, name, ss_camera_id, enabled, config) VALUES (33, 1, '正常-客厅摄像头2', 1, 1, '{}');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, end_time, duration_sec, file_size, status)
		VALUES (18, 1, 33, '/videos/a.mp4', 'a.mp4', '2026-06-16T04:55:12Z', '2026-06-16T04:57:00Z', 108, 1234, 'done');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence, thumbnail_path)
		VALUES
		  (1, 18, 33, '2026-06-16T04:55:46Z', 34, 'person', 0.56, 'body-a.jpg'),
		  (2, 18, 33, '2026-06-16T04:56:46Z', 94, 'person', 0.65, 'body-b.jpg'),
		  (3, 18, 33, '2026-06-16T04:57:00Z', 108, 'person', 0.63, 'body-c.jpg')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewRouter(&Handler{DB: database}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/search/bodies?camera_id=33&date_from=2026-06-16&date_to=2026-06-16")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var payload struct {
		Results []map[string]any `json:"results"`
		Total   int              `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Total == 0 || len(payload.Results) == 0 {
		t.Fatalf("expected unknown body appearances, got %+v", payload)
	}
	if payload.Results[0]["identity_label"] != "未识别人形" {
		t.Fatalf("expected first identity_label to be 未识别人形, got %v", payload.Results[0]["identity_label"])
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
