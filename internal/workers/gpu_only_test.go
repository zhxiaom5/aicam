package workers

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/sidecar"
)

type fakeStatusClient struct {
	status *sidecar.StatusResult
	err    error
}

func (f fakeStatusClient) Status() (*sidecar.StatusResult, error) {
	return f.status, f.err
}

func TestSchedulerMarksTaskErrorWhenGPUUnavailable(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	cam, err := database.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	if err != nil {
		t.Fatal(err)
	}
	vf := &db.VideoFile{
		RootID:    1,
		CameraID:  cam.ID,
		FilePath:  "/tmp/test.mp4",
		FileName:  "test.mp4",
		StartTime: "2026-04-01T19:36:44Z",
		Status:    "pending",
	}
	if err := database.InsertVideoFile(vf); err != nil {
		t.Fatal(err)
	}
	if err := database.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
		t.Fatal(err)
	}

	scheduler := NewScheduler(
		database,
		nil,
		nil,
		fakeStatusClient{status: &sidecar.StatusResult{
			Ready: false,
			GPU:   false,
			Mode:  "unavailable",
			Error: "person detector not on mps",
		}},
		30*time.Second,
	)

	scheduler.processPending()

	tasks, err := database.GetAnalysisTasks(vf.CameraID, "error", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected 1 error task, got %d", len(tasks))
	}
	if !strings.HasPrefix(tasks[0].ErrorMessage, "GPU-only mode") {
		t.Fatalf("expected GPU-only error message, got %q", tasks[0].ErrorMessage)
	}
}

func TestScannerRejectsNewTasksWhenAnalysisGateFails(t *testing.T) {
	root := t.TempDir()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if err := database.SaveSettings(map[string]any{
		"video_roots": []map[string]any{
			{"name": "Root A", "path": root, "enabled": true, "watch_enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}

	dir := root + "/Cam-A/20250101AM"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/Cam-A-20250101-010101-1.mp4", []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	scanner := NewScanner(database, root, []string{".mp4"})
	scanner.SetAnalysisGate(func() error {
		return errGPUOnly("test unavailable")
	})
	result := scanner.Scan()
	if len(result.Errors) == 0 {
		t.Fatalf("expected scan errors when analysis gate fails")
	}

	var videos int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM video_files").Scan(&videos); err != nil {
		t.Fatal(err)
	}
	if videos != 0 {
		t.Fatalf("expected no videos indexed when gate fails, got %d", videos)
	}
}

func TestValidateGPUOnlyAcceptsCUDA(t *testing.T) {
	err := ValidateGPUOnly(fakeStatusClient{status: &sidecar.StatusResult{
		Ready: true,
		GPU:   true,
		Mode:  "cuda",
		Models: map[string]sidecar.ModelStatus{
			"person_detector": {Ready: true, GPU: true, Mode: "cuda", Backend: "cuda", DeviceID: "1"},
		},
	}})
	if err != nil {
		t.Fatalf("expected CUDA status to pass GPU-only gate, got %v", err)
	}
}

func TestSchedulerRecoversSingleTaskPanicAndContinues(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	cam, err := database.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bad.mp4", "next.mp4"} {
		vf := &db.VideoFile{
			RootID:    1,
			CameraID:  cam.ID,
			FilePath:  "/tmp/" + name,
			FileName:  name,
			StartTime: "2026-04-01T19:36:44Z",
			Status:    "pending",
		}
		if err := database.InsertVideoFile(vf); err != nil {
			t.Fatal(err)
		}
		if err := database.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
			t.Fatal(err)
		}
	}

	scheduler := NewScheduler(
		database,
		nil,
		nil,
		fakeStatusClient{status: &sidecar.StatusResult{
			Ready: true,
			GPU:   true,
			Mode:  "cuda",
		}},
		30*time.Second,
	)

	scheduler.processPending()

	var errorTasks, doneTasks int
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'error'").Scan(&errorTasks); err != nil {
		t.Fatal(err)
	}
	if err := database.Conn().QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'done'").Scan(&doneTasks); err != nil {
		t.Fatal(err)
	}
	if errorTasks != 2 {
		t.Fatalf("expected both panicing tasks to be marked error, got %d", errorTasks)
	}
	if doneTasks != 0 {
		t.Fatalf("expected no done tasks when analyzer is nil, got %d", doneTasks)
	}

	rows, err := database.Conn().Query("SELECT error_message FROM analysis_tasks WHERE status = 'error' ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var count int
	for rows.Next() {
		var message string
		if err := rows.Scan(&message); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(message, "scheduler recovered panic during analyze") {
			t.Fatalf("expected panic recovery message, got %q", message)
		}
		count++
	}
	if count != 2 {
		t.Fatalf("expected 2 recovered error rows, got %d", count)
	}
}
