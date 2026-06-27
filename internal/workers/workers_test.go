package workers

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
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

func TestWatcherOnlyRegistersRootAndCameraDirs(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, "正常-客厅摄像头2", "20260623PM"),
		filepath.Join(root, "正常-山东老家天井2", "20260623AM"),
		filepath.Join(root, "正常-客厅摄像头2.bak", "20260623PM"),
		filepath.Join(root, ".snapshot", "20260623AM"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	scanner := NewScanner(database, root, []string{".mp4"})
	watcher, err := NewRootWatcher(database, scanner, []string{".mp4"})
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Stop()

	if err := watcher.addRootAndCameraDirs(root); err != nil {
		t.Fatal(err)
	}

	status := watcher.Status()
	if status.WatchedRoots != 3 {
		t.Fatalf("expected root plus 2 camera dirs to be watched, got %d paths=%v", status.WatchedRoots, status.WatchedPaths)
	}
	for _, path := range status.WatchedPaths {
		base := filepath.Base(path)
		if shouldSkipSystemDir(base) {
			t.Fatalf("system or backup dir should not be watched: %s", path)
		}
		if base == "20260623PM" || base == "20260623AM" {
			t.Fatalf("date dir should not be watched: %s", path)
		}
	}
}

func TestScanCandidatesSkipSystemDirs(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "@eaDir", "20260618AM"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "正常-客厅摄像头2.bak", "20260618AM"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "正常-客厅摄像头2", "20260618AM"), 0o755); err != nil {
		t.Fatal(err)
	}

	database, _ := db.Open(":memory:")
	defer database.Close()

	s := NewScanner(database, root, []string{".mp4"})
	candidates, err := s.GetScanCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates.VideoRoots) != 1 {
		t.Fatalf("expected 1 root, got %d", len(candidates.VideoRoots))
	}
	if got := len(candidates.VideoRoots[0].Cameras); got != 1 {
		t.Fatalf("expected only the real camera candidate, got %d: %+v", got, candidates.VideoRoots[0].Cameras)
	}
	if candidates.VideoRoots[0].Cameras[0].Name != "正常-客厅摄像头2" {
		t.Fatalf("unexpected camera candidate: %+v", candidates.VideoRoots[0].Cameras[0])
	}
}

func TestScanRequestDecodesSnakeCaseFilters(t *testing.T) {
	var req ScanRequest
	if err := json.Unmarshal([]byte(`{"root_ids":[1],"camera_ids":[6],"dates":["20260618AM"],"mode":"history"}`), &req); err != nil {
		t.Fatal(err)
	}
	if len(req.RootIDs) != 1 || req.RootIDs[0] != 1 {
		t.Fatalf("expected root_ids to decode, got %+v", req.RootIDs)
	}
	if len(req.CameraIDs) != 1 || req.CameraIDs[0] != 6 {
		t.Fatalf("expected camera_ids to decode, got %+v", req.CameraIDs)
	}
	if len(req.Dates) != 1 || req.Dates[0] != "20260618AM" || req.Mode != "history" {
		t.Fatalf("unexpected decoded request: %+v", req)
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
	if r2.ExistingVideos != 1 || r2.TotalVideos != 1 {
		t.Errorf("second scan: expected 1 existing/total video, got existing=%d total=%d", r2.ExistingVideos, r2.TotalVideos)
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

func TestIndexFileDoesNotDuplicateExistingAnalysisTask(t *testing.T) {
	root := t.TempDir()
	camDir := filepath.Join(root, "正常-客厅摄像头2", "20260623PM")
	if err := os.MkdirAll(camDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(camDir, "正常-客厅摄像头2-20260623-200922-1782270562073.mp4")
	if err := os.WriteFile(videoPath, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	database, _ := db.Open(":memory:")
	defer database.Close()
	rootRows, err := database.UpsertVideoRoots([]db.VideoRoot{{
		Name:         "Root A",
		Path:         root,
		Enabled:      true,
		WatchEnabled: true,
	}})
	if err != nil {
		t.Fatal(err)
	}

	s := NewScanner(database, root, []string{".mp4"})
	if err := s.IndexFile(rootRows[0], videoPath); err != nil {
		t.Fatal(err)
	}
	if err := s.IndexFile(rootRows[0], videoPath); err != nil {
		t.Fatalf("second index should be idempotent, got %v", err)
	}

	cam, err := database.FindOrCreateCamera(rootRows[0].ID, "正常-客厅摄像头2", filepath.Join(root, "正常-客厅摄像头2"))
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := database.GetAnalysisTasks(cam.ID, "pending", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected exactly one pending task, got %d", len(tasks))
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

func TestFrameReaderBuffersUnderlyingPipeReads(t *testing.T) {
	frame1 := createTestJPEG(80, 80, color.RGBA{255, 0, 0, 255})
	frame2 := createTestJPEG(80, 80, color.RGBA{0, 255, 0, 255})
	pipeData := append(frame1, frame2...)
	counting := &countingReader{reader: bytes.NewReader(pipeData)}
	reader := newFrameReader(counting)

	if _, err := nextJPEG(reader); err != nil {
		t.Fatalf("first frame: %v", err)
	}
	if _, err := nextJPEG(reader); err != nil {
		t.Fatalf("second frame: %v", err)
	}
	if counting.reads >= len(pipeData)/8 {
		t.Fatalf("expected buffered pipe reads, got %d reads for %d bytes", counting.reads, len(pipeData))
	}
}

func TestStreamJPEGFramesDrainsAhead(t *testing.T) {
	frame1 := createTestJPEG(80, 80, color.RGBA{255, 0, 0, 255})
	frame2 := createTestJPEG(80, 80, color.RGBA{0, 255, 0, 255})
	frame3 := createTestJPEG(80, 80, color.RGBA{0, 0, 255, 255})
	pipeData := append(append(frame1, frame2...), frame3...)
	stream := streamJPEGFrames(newFrameReader(bytes.NewReader(pipeData)), 4)

	deadline := time.Now().Add(500 * time.Millisecond)
	for len(stream) < 4 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := len(stream); got < 4 {
		t.Fatalf("expected reader goroutine to drain frames and EOF before consumption, queued=%d", got)
	}

	var frames int
	for item := range stream {
		if item.Err != nil {
			if item.Err != io.EOF {
				t.Fatalf("unexpected stream error: %v", item.Err)
			}
			break
		}
		if len(item.JPEGData) < 100 {
			t.Fatalf("expected JPEG payload, got %d bytes", len(item.JPEGData))
		}
		if item.ReadDuration <= 0 {
			t.Fatalf("expected read duration to be recorded")
		}
		frames++
	}
	if frames != 3 {
		t.Fatalf("expected 3 frames, got %d", frames)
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

type countingReader struct {
	reader *bytes.Reader
	reads  int
}

func (r *countingReader) Read(p []byte) (int, error) {
	r.reads++
	return r.reader.Read(p)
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

func TestBuildFFmpegFrameArgsUsesFrameInterval(t *testing.T) {
	args := strings.Join(buildFFmpegFrameArgs("/tmp/video.mp4", 0, 2, "fps"), " ")
	if !strings.Contains(args, "-vf fps=0.5,scale=1280:720") {
		t.Fatalf("expected fps=0.5 filter, got %s", args)
	}
	if strings.Contains(args, "-skip_frame nokey") {
		t.Fatalf("fps mode should not skip non-key frames: %s", args)
	}
	if got := frameOffsetForMode("fps", 3, 6, nil); got != 6 {
		t.Fatalf("expected sequential offset 6, got %f", got)
	}
}

func TestBuildFFmpegFrameArgsUsesKeyframes(t *testing.T) {
	args := strings.Join(buildFFmpegFrameArgs("/tmp/video.mp4", 0, 1, "keyframe"), " ")
	if !strings.Contains(args, "-skip_frame nokey") {
		t.Fatalf("expected keyframe mode to skip non-key frames, got %s", args)
	}
	if !strings.Contains(args, "-vf scale=1280:720,setpts=N/TB") {
		t.Fatalf("expected keyframe filter without fps, got %s", args)
	}
	offsets := []float64{0, 2.5, 5}
	if got := frameOffsetForMode("keyframe", 1, 1, offsets); got != 2.5 {
		t.Fatalf("expected keyframe offset 2.5, got %f", got)
	}
}

func TestSeekFrameOffsetUsesExtractedOffset(t *testing.T) {
	frame := ffmpegFrame{FrameOffset: 42.5, HasOffset: true}
	if got := frameOffsetForFrame(frame, "seek", 0, 0, nil); got != 42.5 {
		t.Fatalf("expected seek frame offset 42.5, got %f", got)
	}
}

func TestSeekOffsetBatches(t *testing.T) {
	var got [][]float64
	for batch := range seekOffsetBatches(0, 7, 2, 4) {
		got = append(got, batch)
	}
	want := [][]float64{{0, 2, 4, 6}}
	if len(got) != len(want) {
		t.Fatalf("expected %d batches, got %d: %#v", len(want), len(got), got)
	}
	for i := range want[0] {
		if got[0][i] != want[0][i] {
			t.Fatalf("unexpected offsets: %#v", got)
		}
	}

	got = nil
	for batch := range seekOffsetBatches(1, 10, 2, 3) {
		got = append(got, batch)
	}
	if len(got) != 2 || len(got[0]) != 3 || len(got[1]) != 2 {
		t.Fatalf("expected batches [1 3 5] [7 9], got %#v", got)
	}
}

func TestBuildSeekBatchArgsUsesMultipleSeekInputs(t *testing.T) {
	args := buildSeekBatchArgs("/tmp/video.mp4", []float64{0, 2, 4, 6}, []string{
		"/tmp/000.jpg",
		"/tmp/001.jpg",
		"/tmp/002.jpg",
		"/tmp/003.jpg",
	})
	joined := strings.Join(args, " ")
	if strings.Count(joined, "-ss") != 4 {
		t.Fatalf("expected 4 seek inputs, got %s", joined)
	}
	if strings.Count(joined, "/tmp/video.mp4") != 4 {
		t.Fatalf("expected file path once per input, got %s", joined)
	}
	if strings.Count(joined, "-map") != 4 || strings.Count(joined, "-frames:v 1") != 4 {
		t.Fatalf("expected each output to map one input and one frame, got %s", joined)
	}
	for _, output := range []string{"/tmp/000.jpg", "/tmp/001.jpg", "/tmp/002.jpg", "/tmp/003.jpg"} {
		if !strings.Contains(joined, output) {
			t.Fatalf("expected output %s in args, got %s", output, joined)
		}
	}
}

func TestSeekBatchSizeSettingClampsRange(t *testing.T) {
	if got := seekBatchSizeSetting(map[string]interface{}{"seek_batch_size": 8}); got != 8 {
		t.Fatalf("expected seek batch size 8, got %d", got)
	}
	if got := seekBatchSizeSetting(map[string]interface{}{"seek_batch_size": 0}); got != 1 {
		t.Fatalf("expected seek batch size to clamp to 1, got %d", got)
	}
	if got := seekBatchSizeSetting(map[string]interface{}{"seek_batch_size": 99}); got != 16 {
		t.Fatalf("expected seek batch size to clamp to 16, got %d", got)
	}
}

func TestIsTolerableFFmpegTerminalError(t *testing.T) {
	for _, message := range []string{
		"Cannot determine format of input stream 0:0 after EOF",
		"Error marking filters as finished",
		"cannot determine format of input stream 0:0 after eof error marking filters as finished",
	} {
		if !isTolerableFFmpegTerminalError(message) {
			t.Fatalf("expected tolerable ffmpeg terminal error for %q", message)
		}
	}
	if isTolerableFFmpegTerminalError("Invalid data found when processing input") {
		t.Fatalf("expected unrelated ffmpeg error to remain fatal")
	}
	if isTolerableFFmpegTerminalError("") {
		t.Fatalf("expected empty ffmpeg stderr to remain fatal")
	}
}

func TestSidecarDetectClientBatchDetect(t *testing.T) {
	var seenMultipart bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/batch-detect" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		seenMultipart = len(r.MultipartForm.File["frames"]) == 2
		_ = json.NewEncoder(w).Encode(batchDetectResponse{
			Frames: []detectFrameResponse{
				{FrameID: 7, detectResponse: detectResponse{Counts: map[string]int{"persons": 1}}},
				{FrameID: 8, detectResponse: detectResponse{Counts: map[string]int{"persons": 1}}},
			},
			Timings: map[string]float64{"total_ms": 12.3},
		})
	}))
	defer server.Close()

	client := NewSidecarDetectClient(server.URL)
	frames, timings, err := client.BatchDetect([]detectFrameRequest{
		{FrameID: 7, JPEGData: []byte{0xff, 0xd8, 0xff, 0xd9}},
		{FrameID: 8, JPEGData: []byte{0xff, 0xd8, 0xff, 0xd9}},
	})
	if err != nil {
		t.Fatalf("BatchDetect: %v", err)
	}
	if !seenMultipart {
		t.Fatalf("expected multipart frames")
	}
	if len(frames) != 2 || frames[0].FrameID != 7 || timings["total_ms"] != 12.3 {
		t.Fatalf("unexpected batch result frames=%#v timings=%#v", frames, timings)
	}
}

func TestSidecarDetectClientBatchRecognize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/batch-recognize" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := len(r.MultipartForm.File["crops"]); got != 2 {
			t.Fatalf("expected 2 crops, got %d", got)
		}
		_ = json.NewEncoder(w).Encode(batchRecognizeResponse{
			Crops: []recognizeCropResponse{
				{CropID: 1, Embedding: []float32{0.1, 0.2}},
				{CropID: 2, Embedding: []float32{0.3, 0.4}},
			},
			Timings: map[string]float64{"total_ms": 4.5},
		})
	}))
	defer server.Close()

	client := NewSidecarDetectClient(server.URL)
	results, timings, err := client.BatchRecognize([]recognizeRequest{
		{CropID: 1, JPEGData: []byte{0xff, 0xd8, 0xff, 0xd9}},
		{CropID: 2, JPEGData: []byte{0xff, 0xd8, 0xff, 0xd9}},
	})
	if err != nil {
		t.Fatalf("BatchRecognize: %v", err)
	}
	if len(results) != 2 || len(results[1].Embedding) != 2 || timings["total_ms"] != 4.5 {
		t.Fatalf("unexpected batch recognize result=%#v timings=%#v", results, timings)
	}
}
