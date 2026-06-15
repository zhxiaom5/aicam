package workers

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/aicam/internal/db"
)

// TestParseFileTimeRegex verifies the filename time extraction regex.
// TC-009: Video filename parsing
func TestParseFileTimeRegex(t *testing.T) {
	tests := []struct {
		filename string
		want     string // expected time in RFC3339
	}{
		{
			filename: "正常-梅州摄像头1-20251025-231609-1761405369.mp4",
			want:     "2025-10-25T23:16:09Z",
		},
		{
			filename: "客厅摄像头-20251101-083015-1234567890.mp4",
			want:     "2025-11-01T08:30:15Z",
		},
		{
			filename: "no-timestamp.mp4",
			want:     "",
		},
		{
			filename: "short.mp4",
			want:     "",
		},
	}

	database, _ := db.Open(":memory:")
	defer database.Close()

	s := NewScanner(database, "/tmp", []string{".mp4"})

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			got := s.ParseFileTime(tt.filename)
			if got != tt.want {
				t.Errorf("parseFileTime(%q) = %q, want %q", tt.filename, got, tt.want)
			}
		})
	}
}

// TestScanDiscoversCameras verifies the scanner discovers cameras from directory structure.
// TC-008: @TimeLapse directory scanning
func TestScanDiscoversCameras(t *testing.T) {
	// Create temp @TimeLapse structure
	root := t.TempDir()

	// Create camera directories with video files
	camDirs := []string{"客厅摄像头", "梅州摄像头1", "陌生人-cam"}
	for _, cam := range camDirs {
		dateDir := filepath.Join(root, cam, "20251025AM")
		if err := os.MkdirAll(dateDir, 0755); err != nil {
			t.Fatal(err)
		}

		// Create a dummy video file for each camera
		vfPath := filepath.Join(dateDir, cam+"-20251025-231609-1761405369.mp4")
		if err := os.WriteFile(vfPath, []byte("dummy mp4"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Create @SSRECMETA dir (should be ignored)
	os.MkdirAll(filepath.Join(root, "@SSRECMETA", "sub"), 0755)

	database, _ := db.Open(":memory:")
	defer database.Close()

	s := NewScanner(database, root, []string{".mp4"})
	result := s.ScanWithRequest(ScanRequest{Mode: "history"})

	if result.CamerasFound != 3 {
		t.Errorf("expected 3 cameras, got %d", result.CamerasFound)
	}
	if result.NewVideos != 3 {
		t.Errorf("expected 3 new videos, got %d", result.NewVideos)
	}
	if len(result.Errors) > 0 {
		t.Errorf("unexpected errors: %v", result.Errors)
	}

	// Verify cameras were registered in DB
	cams, err := database.GetCameras()
	if err != nil {
		t.Fatal(err)
	}
	if len(cams) != 3 {
		t.Errorf("expected 3 cameras in DB, got %d", len(cams))
	}
}

// TestScanIdempotent verifies scanning twice doesn't double-insert videos.
func TestScanIdempotent(t *testing.T) {
	root := t.TempDir()

	camDir := filepath.Join(root, "test-cam", "20251025AM")
	os.MkdirAll(camDir, 0755)
	os.WriteFile(filepath.Join(camDir, "test-cam-20251025-231609-123.mp4"), []byte("dummy"), 0644)

	database, _ := db.Open(":memory:")
	defer database.Close()

	s := NewScanner(database, root, []string{".mp4"})

	r1 := s.Scan()
	r2 := s.Scan()

	if r1.NewVideos != 1 {
		t.Errorf("first scan: expected 1 new video, got %d", r1.NewVideos)
	}
	if r2.NewVideos != 0 {
		t.Errorf("second scan: expected 0 new videos, got %d", r2.NewVideos)
	}
}

func TestScanRequeuesExistingPendingVideoWithoutTask(t *testing.T) {
	root := t.TempDir()
	camDir := filepath.Join(root, "山东老家天井2", "20260321AM")
	if err := os.MkdirAll(camDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(camDir, "正常-山东老家天井2-20260321-043838-1774039118.mp4")
	if err := os.WriteFile(videoPath, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	database, _ := db.Open(":memory:")
	defer database.Close()
	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "Root A", "path": root, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}
	roots, err := database.ListVideoRoots()
	if err != nil || len(roots) != 1 {
		t.Fatalf("expected 1 video root, got %d err=%v", len(roots), err)
	}
	rootID := roots[0].ID

	cam, err := database.FindOrCreateCamera(rootID, "山东老家天井2", filepath.Join(root, "山东老家天井2"))
	if err != nil {
		t.Fatal(err)
	}
	existing := &db.VideoFile{
		RootID:    rootID,
		CameraID:  cam.ID,
		FilePath:  videoPath,
		FileName:  filepath.Base(videoPath),
		StartTime: "2026-03-21T04:38:38Z",
		Status:    "pending",
	}
	if err := database.InsertVideoFile(existing); err != nil {
		t.Fatal(err)
	}

	s := NewScanner(database, root, []string{".mp4"})
	result := s.Scan()
	if result.TotalVideos != 1 {
		t.Fatalf("expected 1 total video, got %d", result.TotalVideos)
	}
	if result.NewVideos != 0 {
		t.Fatalf("expected no new videos, got %d", result.NewVideos)
	}

	tasks, err := database.GetAnalysisTasks(cam.ID, "pending", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected 1 pending task to be recreated, got %d result=%+v", len(tasks), result)
	}
	found, err := database.FindVideoFileByPath(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	if found.CameraID != cam.ID || found.RootID != rootID {
		t.Fatalf("expected existing video to be remapped to camera=%d root=%d, got camera=%d root=%d", cam.ID, rootID, found.CameraID, found.RootID)
	}
}

// TestNextJPEG verifies the JPEG frame reader extracts frames correctly.
// Related to: TC-033 (resume)
func TestNextJPEG(t *testing.T) {
	// Create a synthetic JPEG
	frame1 := createTestJPEG(10, 10, color.RGBA{255, 0, 0, 255})
	frame2 := createTestJPEG(10, 10, color.RGBA{0, 255, 0, 255})

	// Simulate ffmpeg pipe output: two JPEGs concatenated
	pipeData := append(frame1, frame2...)
	reader := bytes.NewReader(pipeData)

	// Read first frame
	f1, err := nextJPEG(reader)
	if err != nil {
		t.Fatalf("first frame: %v", err)
	}
	if len(f1) < 100 {
		t.Errorf("first frame too small: %d bytes", len(f1))
	}

	// Read second frame
	f2, err := nextJPEG(reader)
	if err != nil {
		t.Fatalf("second frame: %v", err)
	}
	if len(f2) < 100 {
		t.Errorf("second frame too small: %d bytes", len(f2))
	}

	// Should be EOF now
	_, err = nextJPEG(reader)
	if err == nil {
		t.Error("expected EOF after reading all frames")
	}
}

// TestNextJPEGInvalidData verifies the reader handles non-JPEG data gracefully.
func TestNextJPEGInvalidData(t *testing.T) {
	reader := bytes.NewReader([]byte{0x00, 0x01, 0x02, 0x03})
	_, err := nextJPEG(reader)
	if err == nil {
		t.Error("expected error for invalid JPEG data")
	}
}

func createTestJPEG(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 50})
	return buf.Bytes()
}

func TestFrameTimestampUsesVideoStartTime(t *testing.T) {
	got := frameTimestamp("2026-04-01T19:36:44Z", 15.0)
	if got != "2026-04-01T19:36:59Z" {
		t.Fatalf("expected video-relative timestamp, got %s", got)
	}
}
