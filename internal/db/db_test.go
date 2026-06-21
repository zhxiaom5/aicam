package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenInMemory(t *testing.T) {
	// TC-032: database migration on empty database
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	defer db.Close()

	var tables int
	err = db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&tables)
	if err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if tables < 6 {
		t.Errorf("expected >=6 tables, got %d", tables)
	}

	var hasBodies int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='body_identities'").Scan(&hasBodies); err != nil {
		t.Fatalf("check body_identities table: %v", err)
	}
	if hasBodies != 1 {
		t.Fatalf("expected body_identities table to exist")
	}
	hasPerformance, err := db.hasColumn("analysis_tasks", "performance_json")
	if err != nil {
		t.Fatalf("check performance_json column: %v", err)
	}
	if !hasPerformance {
		t.Fatalf("expected analysis_tasks.performance_json column to exist")
	}
}

func TestMigrateOldDatabaseAddsReviewColumnsBeforeIndexes(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "old.db")
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	if _, err := conn.Exec(`
		CREATE TABLE cameras (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
		CREATE TABLE video_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			camera_id INTEGER NOT NULL,
			file_path TEXT NOT NULL,
			file_name TEXT NOT NULL
		);
		CREATE TABLE events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			camera_id INTEGER NOT NULL,
			event_type TEXT NOT NULL,
			severity TEXT DEFAULT 'low',
			start_time TEXT
		);
		CREATE TABLE analysis_tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			video_file_id INTEGER NOT NULL,
			task_type TEXT DEFAULT 'analyze',
			status TEXT DEFAULT 'pending'
		);
		INSERT INTO cameras (id, name) VALUES (1, 'cam');
		INSERT INTO video_files (camera_id, file_path, file_name) VALUES (1, '/videos/a.mp4', 'a.mp4');
		INSERT INTO video_files (camera_id, file_path, file_name) VALUES (1, '/videos/a.mp4', 'a.mp4');
		INSERT INTO events (camera_id, event_type, severity, start_time) VALUES (1, 'fall', 'medium', '2026-06-17T00:00:00Z');
		INSERT INTO analysis_tasks (video_file_id, task_type, status) VALUES (1, 'analyze', 'pending');
		INSERT INTO analysis_tasks (video_file_id, task_type, status) VALUES (2, 'analyze', 'pending');
	`); err != nil {
		t.Fatalf("seed old db: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close seed db: %v", err)
	}

	migrated, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open migrated db: %v", err)
	}
	defer migrated.Close()

	hasVideoFileID, err := migrated.hasColumn("events", "video_file_id")
	if err != nil {
		t.Fatalf("check events.video_file_id: %v", err)
	}
	if !hasVideoFileID {
		t.Fatalf("expected events.video_file_id to be added")
	}
	var duplicates int
	if err := migrated.conn.QueryRow(`
		SELECT COUNT(*)
		FROM (
			SELECT camera_id, file_path, COUNT(*) AS c
			FROM video_files
			GROUP BY camera_id, file_path
			HAVING c > 1
		)
	`).Scan(&duplicates); err != nil {
		t.Fatalf("count duplicate videos: %v", err)
	}
	if duplicates != 0 {
		t.Fatalf("expected duplicate video_files to be cleaned before unique index")
	}
	var activeTasks int
	if err := migrated.conn.QueryRow(`
		SELECT COUNT(*)
		FROM analysis_tasks
		WHERE video_file_id = 1 AND task_type = 'analyze' AND status IN ('pending', 'processing')
	`).Scan(&activeTasks); err != nil {
		t.Fatalf("count active tasks: %v", err)
	}
	if activeTasks != 1 {
		t.Fatalf("expected duplicate active tasks to be deduped after video remap, got %d", activeTasks)
	}
}

func TestCloneSnapshotCopiesDatabaseContent(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	targetPath := filepath.Join(t.TempDir(), "target.db")

	source, err := Open(sourcePath)
	if err != nil {
		t.Fatalf("Open(source): %v", err)
	}
	cam, err := source.FindOrCreateCamera(1, "snapshot-cam", "/tmp/root/snapshot-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	if err := source.InsertVideoFile(&VideoFile{
		CameraID:  cam.ID,
		FilePath:  "/tmp/snapshot.mp4",
		FileName:  "snapshot.mp4",
		StartTime: "2026-06-15T00:00:00Z",
		Status:    "done",
	}); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("Close(source): %v", err)
	}

	if err := CloneSnapshot(sourcePath, targetPath); err != nil {
		t.Fatalf("CloneSnapshot: %v", err)
	}

	cloned, err := Open(targetPath)
	if err != nil {
		t.Fatalf("Open(target): %v", err)
	}
	defer cloned.Close()

	found, err := cloned.FindVideoFileByPath("/tmp/snapshot.mp4")
	if err != nil {
		t.Fatalf("FindVideoFileByPath: %v", err)
	}
	if found.FileName != "snapshot.mp4" {
		t.Fatalf("expected snapshot.mp4, got %s", found.FileName)
	}
}

func TestCloneSnapshotKeepsExistingTargetUntouched(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	targetPath := filepath.Join(t.TempDir(), "target.db")

	source, err := Open(sourcePath)
	if err != nil {
		t.Fatalf("Open(source): %v", err)
	}
	sourceCam, err := source.FindOrCreateCamera(1, "source-cam", "/tmp/root/source-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera(source): %v", err)
	}
	if err := source.InsertVideoFile(&VideoFile{
		CameraID:  sourceCam.ID,
		FilePath:  "/tmp/from-source.mp4",
		FileName:  "from-source.mp4",
		StartTime: "2026-06-15T00:00:00Z",
		Status:    "done",
	}); err != nil {
		t.Fatalf("InsertVideoFile(source): %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("Close(source): %v", err)
	}

	target, err := Open(targetPath)
	if err != nil {
		t.Fatalf("Open(target): %v", err)
	}
	targetCam, err := target.FindOrCreateCamera(2, "target-cam", "/tmp/root/target-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera(target): %v", err)
	}
	if err := target.InsertVideoFile(&VideoFile{
		CameraID:  targetCam.ID,
		FilePath:  "/tmp/from-target.mp4",
		FileName:  "from-target.mp4",
		StartTime: "2026-06-15T00:00:00Z",
		Status:    "done",
	}); err != nil {
		t.Fatalf("InsertVideoFile(target): %v", err)
	}
	if err := target.Close(); err != nil {
		t.Fatalf("Close(target): %v", err)
	}

	if err := CloneSnapshot(sourcePath, targetPath); err != nil {
		t.Fatalf("CloneSnapshot: %v", err)
	}

	preserved, err := Open(targetPath)
	if err != nil {
		t.Fatalf("Open(preserved target): %v", err)
	}
	defer preserved.Close()

	if _, err := preserved.FindVideoFileByPath("/tmp/from-target.mp4"); err != nil {
		t.Fatalf("expected existing target row to remain: %v", err)
	}
	if _, err := preserved.FindVideoFileByPath("/tmp/from-source.mp4"); err == nil {
		t.Fatalf("expected source row not to overwrite existing target")
	}
}

func TestGetAnalysisTaskSummariesPageDoesNotDeadlockWithSingleConnection(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	for i := 0; i < 3; i++ {
		cam, err := db.FindOrCreateCamera(i+1, fmt.Sprintf("cam-%d", i+1), fmt.Sprintf("/videos/cam-%d", i+1))
		if err != nil {
			t.Fatalf("FindOrCreateCamera: %v", err)
		}
		for j := 0; j < 2; j++ {
			vf := &VideoFile{
				CameraID:  cam.ID,
				FilePath:  fmt.Sprintf("/videos/cam-%d/video-%d.mp4", i+1, j+1),
				FileName:  fmt.Sprintf("video-%d.mp4", j+1),
				StartTime: fmt.Sprintf("2026-06-1%dT0%d:00:00Z", i, j),
				Status:    "indexed",
			}
			if err := db.InsertVideoFile(vf); err != nil {
				t.Fatalf("InsertVideoFile: %v", err)
			}
			if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
				t.Fatalf("InsertAnalysisTask: %v", err)
			}
		}
	}

	done := make(chan error, 1)
	go func() {
		page, err := db.GetAnalysisTaskSummariesPage(0, "", "", 50, 0)
		if err == nil && (page == nil || len(page.Items) != 3) {
			err = fmt.Errorf("expected 3 camera summaries, got %#v", page)
		}
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("GetAnalysisTaskSummariesPage: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("GetAnalysisTaskSummariesPage deadlocked with a single SQLite connection")
	}
}

func TestFindOrCreateCamera(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	// First call: create
	cam, err := db.FindOrCreateCamera(1, "客厅摄像头", "/tmp/root/客厅摄像头")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	if cam.Name != "客厅摄像头" {
		t.Errorf("expected 客厅摄像头, got %s", cam.Name)
	}
	if cam.ID == 0 {
		t.Error("expected non-zero ID")
	}

	// Second call: find existing
	cam2, err := db.FindOrCreateCamera(1, "客厅摄像头", "/tmp/root/客厅摄像头")
	if err != nil {
		t.Fatalf("FindOrCreateCamera again: %v", err)
	}
	if cam2.ID != cam.ID {
		t.Errorf("expected same ID, got %d vs %d", cam2.ID, cam.ID)
	}
}

func TestInsertAndFindVideoFile(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")

	vf := &VideoFile{
		CameraID:  cam.ID,
		FilePath:  "/tmp/test.mp4",
		FileName:  "test.mp4",
		StartTime: "2025-10-25T23:16:09+08:00",
		FileSize:  1024,
		Status:    "pending",
	}

	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if vf.ID == 0 {
		t.Error("expected non-zero ID after insert")
	}

	// Find by path
	found, err := db.FindVideoFileByPath("/tmp/test.mp4")
	if err != nil {
		t.Fatalf("FindVideoFileByPath: %v", err)
	}
	if found.FileName != "test.mp4" {
		t.Errorf("expected test.mp4, got %s", found.FileName)
	}
	if found.CameraID != cam.ID {
		t.Errorf("expected camera %d, got %d", cam.ID, found.CameraID)
	}

	// Non-existent path should return error
	_, err = db.FindVideoFileByPath("/nonexistent.mp4")
	if err == nil {
		t.Error("expected error for non-existent path")
	}
}

func TestUpdateVideoFileStatus(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/status.mp4", FileName: "status.mp4", Status: "pending"}
	db.InsertVideoFile(vf)

	if err := db.UpdateVideoFileStatus(vf.ID, "processing"); err != nil {
		t.Fatalf("UpdateVideoFileStatus: %v", err)
	}
	if err := db.UpdateVideoFileStatus(vf.ID, "done"); err != nil {
		t.Fatalf("UpdateVideoFileStatus: %v", err)
	}
}

func TestUpdateVideoFileProgress(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/progress.mp4", FileName: "progress.mp4", Status: "processing"}
	db.InsertVideoFile(vf)

	if err := db.UpdateVideoFileProgress(vf.ID, 120.5); err != nil {
		t.Fatalf("UpdateVideoFileProgress: %v", err)
	}

	// Read back
	found, _ := db.FindVideoFileByPath("/tmp/progress.mp4")
	if found.LastAnalyzedOffset != 120.5 {
		t.Errorf("expected offset 120.5, got %f", found.LastAnalyzedOffset)
	}
}

func TestCompleteVideoFileAnalysis(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/complete.mp4", FileName: "complete.mp4", Status: "processing"}
	db.InsertVideoFile(vf)

	if err := db.CompleteVideoFileAnalysis(vf.ID, 272, 271.5); err != nil {
		t.Fatalf("CompleteVideoFileAnalysis: %v", err)
	}

	found, _ := db.FindVideoFileByPath("/tmp/complete.mp4")
	if found.Status != "done" || found.AnalyzedFrames != 272 || found.LastAnalyzedOffset != 271.5 || found.DurationSec != 271.5 {
		t.Fatalf("expected done/272/271.5/271.5, got %s/%d/%f/%f", found.Status, found.AnalyzedFrames, found.LastAnalyzedOffset, found.DurationSec)
	}
}

func TestInsertDetection(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/det.mp4", FileName: "det.mp4", Status: "done"}
	db.InsertVideoFile(vf)

	det := &Detection{
		VideoFileID:    vf.ID,
		CameraID:       cam.ID,
		FrameOffsetSec: 10.0,
		DetectionType:  "person",
		BBox:           "[100,200,300,400]",
		Confidence:     0.85,
	}
	if err := db.InsertDetection(det); err != nil {
		t.Fatalf("InsertDetection: %v", err)
	}

	var ts string
	if err := db.conn.QueryRow("SELECT timestamp FROM detections WHERE video_file_id = ?", vf.ID).Scan(&ts); err != nil {
		t.Fatalf("query detection timestamp: %v", err)
	}
	if ts != "" && ts[:10] == "2025-10-25" {
		t.Fatalf("expected default insert timestamp to reflect execution time, got %s", ts)
	}

	det.Timestamp = "2025-10-25T23:16:19Z"
	if err := db.InsertDetection(det); err != nil {
		t.Fatalf("InsertDetection with explicit timestamp: %v", err)
	}
	if err := db.conn.QueryRow("SELECT timestamp FROM detections WHERE id = 2").Scan(&ts); err != nil {
		t.Fatalf("query explicit detection timestamp: %v", err)
	}
	if ts != "2025-10-25T23:16:19Z" {
		t.Fatalf("expected explicit timestamp to be preserved, got %s", ts)
	}

	det.Timestamp = "2025-10-25T23:16:20Z"
	det.ThumbnailPath = "thumb-face-1.jpg"
	if err := db.InsertDetection(det); err != nil {
		t.Fatalf("InsertDetection with thumbnail: %v", err)
	}
	var thumb string
	if err := db.conn.QueryRow("SELECT thumbnail_path FROM detections WHERE id = 3").Scan(&thumb); err != nil {
		t.Fatalf("query detection thumbnail: %v", err)
	}
	if thumb != "thumb-face-1.jpg" {
		t.Fatalf("expected thumbnail path preserved, got %s", thumb)
	}

	det.Timestamp = "2025-10-25T23:16:21Z"
	det.DetectionType = "face"
	det.FaceEmbedding = encodeEmbeddingBlob([]float32{1, 0, 0})
	if err := db.InsertDetection(det); err != nil {
		t.Fatalf("InsertDetection with face embedding: %v", err)
	}
	var blob []byte
	if err := db.conn.QueryRow("SELECT face_embedding FROM detections WHERE id = 4").Scan(&blob); err != nil {
		t.Fatalf("query face embedding: %v", err)
	}
	if got := decodeEmbeddingBlob(blob); len(got) != 3 || got[0] != 1 {
		t.Fatalf("expected face embedding preserved, got %+v", got)
	}
}

func TestReclusterFacesForVideoCreatesSinglePersonForSimilarSamples(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/cluster-face.mp4", FileName: "cluster-face.mp4", StartTime: "2026-06-14T19:33:34Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T19:33:%02dZ", 34+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "face",
			Confidence:     0.8,
			FaceEmbedding:  encodeEmbeddingBlob([]float32{1, float32(i) * 0.01, 0}),
			ThumbnailPath:  fmt.Sprintf("face-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.ReclusterFacesForVideo(vf.ID, FaceClusterSettings{
		ConfidenceThreshold:      0.65,
		MinClusterSamples:        5,
		ClusterDistanceThreshold: 0.42,
	}); err != nil {
		t.Fatalf("ReclusterFacesForVideo: %v", err)
	}

	var personCount, assigned, appearances int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM persons").Scan(&personCount); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type='face' AND person_id IS NOT NULL").Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type='face'").Scan(&appearances); err != nil {
		t.Fatal(err)
	}
	if personCount != 1 || assigned != 5 || appearances != 1 {
		t.Fatalf("expected one clustered person with 5 assigned detections and 1 appearance, got persons=%d assigned=%d appearances=%d", personCount, assigned, appearances)
	}
}

func TestReclusterFacesForVideoCreatesCandidateForSparseSamples(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/sparse-face.mp4", FileName: "sparse-face.mp4", StartTime: "2026-06-14T19:33:34Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T19:33:%02dZ", 34+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "face",
			Confidence:     0.9,
			FaceEmbedding:  encodeEmbeddingBlob([]float32{1, float32(i) * 0.01, 0}),
			ThumbnailPath:  fmt.Sprintf("face-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.ReclusterFacesForVideo(vf.ID, FaceClusterSettings{
		ConfidenceThreshold:      0.65,
		MinClusterSamples:        5,
		ClusterDistanceThreshold: 0.42,
	}); err != nil {
		t.Fatalf("ReclusterFacesForVideo: %v", err)
	}

	var personCount, assigned, appearances int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM persons").Scan(&personCount); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type='face' AND person_id IS NOT NULL").Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type='face'").Scan(&appearances); err != nil {
		t.Fatal(err)
	}
	if personCount != 1 || assigned != 2 || appearances != 1 {
		t.Fatalf("expected sparse faces to create a manageable candidate, got persons=%d assigned=%d appearances=%d", personCount, assigned, appearances)
	}
}

func TestReclusterFacesForVideoHigherDistanceThresholdDoesNotCreateMorePersons(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/threshold-face.mp4", FileName: "threshold-face.mp4", StartTime: "2026-06-14T19:33:34Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	embeddings := [][]float32{
		{1, 0}, {1, 0}, {1, 0},
		{0.8, 0.6}, {0.8, 0.6}, {0.8, 0.6},
	}
	for i, emb := range embeddings {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T19:33:%02dZ", 34+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "face",
			Confidence:     0.9,
			FaceEmbedding:  encodeEmbeddingBlob(emb),
			ThumbnailPath:  fmt.Sprintf("face-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.ReclusterFacesForVideo(vf.ID, FaceClusterSettings{ConfidenceThreshold: 0.65, MinClusterSamples: 2, ClusterDistanceThreshold: 0.1}); err != nil {
		t.Fatalf("strict ReclusterFacesForVideo: %v", err)
	}
	var strictPersons int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM persons").Scan(&strictPersons); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn.Exec("DELETE FROM identity_appearances; DELETE FROM persons; UPDATE detections SET person_id = NULL"); err != nil {
		t.Fatal(err)
	}
	if err := db.ReclusterFacesForVideo(vf.ID, FaceClusterSettings{ConfidenceThreshold: 0.65, MinClusterSamples: 2, ClusterDistanceThreshold: 0.25}); err != nil {
		t.Fatalf("loose ReclusterFacesForVideo: %v", err)
	}
	var loosePersons int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM persons").Scan(&loosePersons); err != nil {
		t.Fatal(err)
	}
	if strictPersons != 2 || loosePersons != 1 {
		t.Fatalf("expected strict threshold to create 2 persons and loose threshold to create 1, got strict=%d loose=%d", strictPersons, loosePersons)
	}
}

func TestReclusterBodiesForVideoCreatesSingleIdentityForSimilarSamples(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/cluster-body.mp4", FileName: "cluster-body.mp4", StartTime: "2026-06-14T19:33:34Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T19:33:%02dZ", 34+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "person",
			Confidence:     0.8,
			BodyEmbedding:  encodeEmbeddingBlob([]float32{1, float32(i) * 0.01, 0}),
			ThumbnailPath:  fmt.Sprintf("body-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.ReclusterBodiesForVideo(vf.ID, BodyClusterSettings{
		ConfidenceThreshold:      0.45,
		MinClusterSamples:        4,
		ClusterDistanceThreshold: 0.28,
	}); err != nil {
		t.Fatalf("ReclusterBodiesForVideo: %v", err)
	}

	var bodyCount, assigned, appearances int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM body_identities").Scan(&bodyCount); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type='person' AND body_identity_id IS NOT NULL").Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type='body'").Scan(&appearances); err != nil {
		t.Fatal(err)
	}
	if bodyCount != 1 || assigned != 4 || appearances != 1 {
		t.Fatalf("expected one clustered body with 4 assigned detections and 1 appearance, got bodies=%d assigned=%d appearances=%d", bodyCount, assigned, appearances)
	}
}

func TestReclusterBodiesForVideoCreatesCandidateForSparseSamples(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/sparse-body.mp4", FileName: "sparse-body.mp4", StartTime: "2026-06-14T19:33:34Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T19:33:%02dZ", 34+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "person",
			Confidence:     0.8,
			BodyEmbedding:  encodeEmbeddingBlob([]float32{1, float32(i) * 0.01, 0}),
			ThumbnailPath:  fmt.Sprintf("body-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.ReclusterBodiesForVideo(vf.ID, BodyClusterSettings{
		ConfidenceThreshold:      0.45,
		MinClusterSamples:        4,
		ClusterDistanceThreshold: 0.28,
	}); err != nil {
		t.Fatalf("ReclusterBodiesForVideo: %v", err)
	}

	var bodyCount, assigned, appearances int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM body_identities").Scan(&bodyCount); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type='person' AND body_identity_id IS NOT NULL").Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type='body'").Scan(&appearances); err != nil {
		t.Fatal(err)
	}
	if bodyCount != 1 || assigned != 2 || appearances != 1 {
		t.Fatalf("expected sparse bodies to create a manageable candidate, got bodies=%d assigned=%d appearances=%d", bodyCount, assigned, appearances)
	}
}

func TestAnalysisTasks(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, err := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/task.mp4", FileName: "task.mp4", Status: "pending"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}

	// Insert task
	if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
		t.Fatalf("InsertAnalysisTask: %v", err)
	}

	// Query pending tasks
	tasks, err := db.GetAnalysisTasksByStatus("pending")
	if err != nil {
		t.Fatalf("GetAnalysisTasksByStatus: %v", err)
	}
	if len(tasks) < 1 {
		t.Errorf("expected at least 1 pending task, got %d", len(tasks))
	}

	// Update task status
	if err := db.UpdateAnalysisTaskStatus(tasks[0].ID, "done", ""); err != nil {
		t.Fatalf("UpdateAnalysisTaskStatus: %v", err)
	}
	tasks2, err := db.GetAnalysisTasksByStatus("pending")
	if err != nil {
		t.Fatalf("GetAnalysisTasksByStatus after update: %v", err)
	}
	if len(tasks2) != 0 {
		t.Errorf("expected 0 pending tasks after marking done")
	}
}

func TestAnalysisTaskPerformanceReturned(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "perf-cam", "/tmp/root/perf-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/perf.mp4", FileName: "perf.mp4", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
		t.Fatalf("InsertAnalysisTask: %v", err)
	}
	var taskID int
	if err := db.conn.QueryRow("SELECT id FROM analysis_tasks WHERE video_file_id = ?", vf.ID).Scan(&taskID); err != nil {
		t.Fatalf("query task id: %v", err)
	}
	if err := db.UpdateAnalysisTaskPerformance(taskID, `{"frames":12,"slowest_stage":"sidecar_detect_ms"}`); err != nil {
		t.Fatalf("UpdateAnalysisTaskPerformance: %v", err)
	}

	tasks, err := db.GetAnalysisTasks(0, "", 10)
	if err != nil {
		t.Fatalf("GetAnalysisTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(tasks))
	}
	perf, ok := tasks[0].Performance.(map[string]any)
	if !ok {
		t.Fatalf("expected performance map, got %#v", tasks[0].Performance)
	}
	if perf["slowest_stage"] != "sidecar_detect_ms" {
		t.Fatalf("unexpected performance payload: %#v", perf)
	}
}

func TestAnalysisTasksPageReturnsTotalAndOffset(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "page-cam", "/tmp/root/page-cam")
	for i := 0; i < 3; i++ {
		vf := &VideoFile{
			CameraID: cam.ID,
			FilePath: fmt.Sprintf("/tmp/page-%d.mp4", i),
			FileName: fmt.Sprintf("page-%d.mp4", i),
			Status:   "pending",
		}
		if err := db.InsertVideoFile(vf); err != nil {
			t.Fatalf("InsertVideoFile: %v", err)
		}
		if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
			t.Fatalf("InsertAnalysisTask: %v", err)
		}
	}

	page, err := db.GetAnalysisTasksPage(cam.ID, "pending", "", 2, 1)
	if err != nil {
		t.Fatalf("GetAnalysisTasksPage: %v", err)
	}
	if page.Total != 3 || page.Limit != 2 || page.Offset != 1 {
		t.Fatalf("unexpected page metadata: %#v", page)
	}
	if len(page.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(page.Items))
	}
	if page.Items[0].FileName != "page-1.mp4" || page.Items[1].FileName != "page-0.mp4" {
		t.Fatalf("unexpected page order: %#v", page.Items)
	}
}

func TestSearchFacesWithoutPersonFilterReturnsAppearances(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	vf := &VideoFile{
		CameraID:  cam.ID,
		FilePath:  "/tmp/face-search.mp4",
		FileName:  "face-search.mp4",
		StartTime: "2026-06-14T19:33:34Z",
		Status:    "done",
	}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if _, err := db.conn.Exec("INSERT INTO persons (id, label, category, thumbnail_path, face_count) VALUES (10, 'unknown-face', 'unknown', 'face-best.jpg', 1)"); err != nil {
		t.Fatalf("insert person: %v", err)
	}
	personID := 10
	for _, det := range []*Detection{
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T19:33:35Z", FrameOffsetSec: 1, DetectionType: "face", Confidence: 0.42, PersonID: &personID, ThumbnailPath: "face-low.jpg"},
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T19:33:40Z", FrameOffsetSec: 6, DetectionType: "face", Confidence: 0.91, PersonID: &personID, ThumbnailPath: "face-best.jpg"},
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T19:33:40Z", FrameOffsetSec: 6, DetectionType: "person", Confidence: 0.88},
	} {
		if err := db.InsertDetection(det); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}
	if err := db.RebuildIdentityAppearancesForVideo(vf.ID, 10); err != nil {
		t.Fatalf("RebuildIdentityAppearancesForVideo: %v", err)
	}

	results, total, err := db.SearchFaces(0, cam.ID, "", "", 1, 10)
	if err != nil {
		t.Fatalf("SearchFaces: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected 1 face appearance, got %d", total)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Confidence != 0.91 {
		t.Fatalf("expected best face confidence 0.91, got %.2f", results[0].Confidence)
	}
	if results[0].ThumbnailURL != "face-best.jpg" {
		t.Fatalf("expected real face thumbnail, got %q", results[0].ThumbnailURL)
	}
	if results[0].FrameOffsetSec != 1 || results[0].StartOffsetSec != 1 || results[0].EndOffsetSec != 6 {
		t.Fatalf("expected appearance offsets 1..6, got frame=%.1f start=%.1f end=%.1f", results[0].FrameOffsetSec, results[0].StartOffsetSec, results[0].EndOffsetSec)
	}
	if results[0].DetectionCount != 2 {
		t.Fatalf("expected 2 detections folded into one appearance, got %d", results[0].DetectionCount)
	}
	if results[0].IdentityLabel != "unknown-face" || results[0].IdentityType != "face" {
		t.Fatalf("expected face identity label/type, got %+v", results[0])
	}
}

func TestRebuildIdentityAppearancesMergesContinuousFaceForTwoHours(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "living-room", "/tmp/root/living-room")
	person := &Person{Label: "same-face", Category: "family", FaceEmbedding: []byte{1}, FaceCount: 7200}
	if err := db.InsertPerson(person); err != nil {
		t.Fatalf("InsertPerson: %v", err)
	}
	vf := &VideoFile{
		CameraID:  cam.ID,
		FilePath:  "/tmp/two-hour.mp4",
		FileName:  "two-hour.mp4",
		StartTime: "2026-06-14T10:00:00Z",
		Status:    "done",
	}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for i := 0; i < 7200; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T%02d:%02d:%02dZ", 10+i/3600, (i%3600)/60, i%60),
			FrameOffsetSec: float64(i),
			DetectionType:  "face",
			Confidence:     0.5 + float64(i%10)/100,
			PersonID:       &person.ID,
			ThumbnailPath:  fmt.Sprintf("face-%d.jpg", i),
		}); err != nil {
			t.Fatalf("InsertDetection %d: %v", i, err)
		}
	}

	if err := db.RebuildIdentityAppearancesForVideo(vf.ID, 10); err != nil {
		t.Fatalf("RebuildIdentityAppearancesForVideo: %v", err)
	}

	var appearances, detectionCount, faceCount int
	var startOffset, endOffset, duration float64
	if err := db.conn.QueryRow(`SELECT COUNT(*), COALESCE(MAX(detection_count),0), COALESCE(MIN(start_offset_sec),0),
		COALESCE(MAX(end_offset_sec),0), COALESCE(MAX(duration_sec),0)
		FROM identity_appearances WHERE identity_type = 'face' AND video_file_id = ?`, vf.ID).
		Scan(&appearances, &detectionCount, &startOffset, &endOffset, &duration); err != nil {
		t.Fatalf("query appearances: %v", err)
	}
	if appearances != 1 || detectionCount != 7200 {
		t.Fatalf("expected 1 appearance with 7200 detections, got appearances=%d detection_count=%d", appearances, detectionCount)
	}
	if startOffset != 0 || endOffset != 7199 || duration != 7199 {
		t.Fatalf("unexpected offsets/duration start=%.1f end=%.1f duration=%.1f", startOffset, endOffset, duration)
	}
	if err := db.conn.QueryRow("SELECT face_count FROM persons WHERE id = ?", person.ID).Scan(&faceCount); err != nil {
		t.Fatalf("query face_count: %v", err)
	}
	if faceCount != 1 {
		t.Fatalf("expected person face_count to equal appearance count 1, got %d", faceCount)
	}
}

func TestRebuildIdentityAppearancesSplitsWhenGapExceedsThreshold(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "yard", "/tmp/root/yard")
	person := &Person{Label: "gap-face", Category: "unknown", FaceEmbedding: []byte{2}}
	if err := db.InsertPerson(person); err != nil {
		t.Fatalf("InsertPerson: %v", err)
	}
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/gap.mp4", FileName: "gap.mp4", StartTime: "2026-06-14T11:00:00Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for _, offset := range []float64{0, 1, 2, 13, 14} {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-06-14T11:00:%02dZ", int(offset)),
			FrameOffsetSec: offset,
			DetectionType:  "face",
			Confidence:     0.8,
			PersonID:       &person.ID,
			ThumbnailPath:  "gap-face.jpg",
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.RebuildIdentityAppearancesForVideo(vf.ID, 10); err != nil {
		t.Fatalf("RebuildIdentityAppearancesForVideo: %v", err)
	}

	var appearances int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'face' AND video_file_id = ?", vf.ID).Scan(&appearances); err != nil {
		t.Fatalf("query appearances: %v", err)
	}
	if appearances != 2 {
		t.Fatalf("expected 2 appearances split by >10s gap, got %d", appearances)
	}
}

func TestRebuildIdentityAppearancesAggregatesBodyIdentities(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "yard", "/tmp/root/yard")
	if _, err := db.conn.Exec(`
		INSERT INTO body_identities (id, label, category, representative_embedding, thumbnail_path, appearance_count, link_status)
		VALUES (1, 'body-one', 'unknown', x'01', '', 99, 'unlinked'),
		       (2, 'body-two', 'unknown', x'02', '', 99, 'unlinked')`); err != nil {
		t.Fatalf("insert body identities: %v", err)
	}
	bodyOne, bodyTwo := 1, 2
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/body.mp4", FileName: "body.mp4", StartTime: "2026-06-14T12:00:00Z", Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	for _, det := range []*Detection{
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T12:00:00Z", FrameOffsetSec: 0, DetectionType: "person", Confidence: 0.8, BodyIdentityID: &bodyOne, ThumbnailPath: "body-1.jpg"},
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T12:00:01Z", FrameOffsetSec: 1, DetectionType: "person", Confidence: 0.9, BodyIdentityID: &bodyOne, ThumbnailPath: "body-2.jpg"},
		{VideoFileID: vf.ID, CameraID: cam.ID, Timestamp: "2026-06-14T12:00:01Z", FrameOffsetSec: 1, DetectionType: "person", Confidence: 0.7, BodyIdentityID: &bodyTwo, ThumbnailPath: "body-3.jpg"},
	} {
		if err := db.InsertDetection(det); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}

	if err := db.RebuildIdentityAppearancesForVideo(vf.ID, 10); err != nil {
		t.Fatalf("RebuildIdentityAppearancesForVideo: %v", err)
	}

	var total, bodyOneCount, bodyTwoCount int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'body' AND video_file_id = ?", vf.ID).Scan(&total); err != nil {
		t.Fatalf("query body appearances: %v", err)
	}
	if err := db.conn.QueryRow("SELECT appearance_count FROM body_identities WHERE id = 1").Scan(&bodyOneCount); err != nil {
		t.Fatalf("query body one count: %v", err)
	}
	if err := db.conn.QueryRow("SELECT appearance_count FROM body_identities WHERE id = 2").Scan(&bodyTwoCount); err != nil {
		t.Fatalf("query body two count: %v", err)
	}
	if total != 2 || bodyOneCount != 1 || bodyTwoCount != 1 {
		t.Fatalf("expected two independent body appearances and counts 1/1, got total=%d one=%d two=%d", total, bodyOneCount, bodyTwoCount)
	}
}

func TestEnsureAnalysisTask(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/ensure-task.mp4", FileName: "ensure-task.mp4", Status: "pending"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}

	created, err := db.EnsureAnalysisTask(vf.ID, "analyze")
	if err != nil {
		t.Fatalf("EnsureAnalysisTask first: %v", err)
	}
	if !created {
		t.Fatalf("expected first ensure to create task")
	}

	created, err = db.EnsureAnalysisTask(vf.ID, "analyze")
	if err != nil {
		t.Fatalf("EnsureAnalysisTask second: %v", err)
	}
	if created {
		t.Fatalf("expected second ensure to avoid duplicate pending task")
	}
}

func TestReassignCameraReferences(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	oldCam, _ := db.FindOrCreateCamera(0, "legacy-cam", "/legacy/legacy-cam")
	if _, err := db.conn.Exec("INSERT INTO cameras (root_id, name, source_path, ss_camera_id, enabled, config) VALUES (9, 'legacy-cam', '/new/legacy-cam', 0, 1, '{}')"); err != nil {
		t.Fatalf("insert new camera: %v", err)
	}
	var newCamID int
	if err := db.conn.QueryRow("SELECT id FROM cameras WHERE root_id = 9 AND name = 'legacy-cam'").Scan(&newCamID); err != nil {
		t.Fatalf("query new camera id: %v", err)
	}
	vf := &VideoFile{
		RootID:    0,
		CameraID:  oldCam.ID,
		FilePath:  "/tmp/legacy.mp4",
		FileName:  "legacy.mp4",
		StartTime: "2026-03-21T04:38:38Z",
		Status:    "done",
	}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := db.InsertDetection(&Detection{
		VideoFileID: vf.ID, CameraID: oldCam.ID, Timestamp: "2026-03-21T04:38:39Z", FrameOffsetSec: 1, DetectionType: "person", BBox: "[0,0,10,10]", Confidence: 0.9,
	}); err != nil {
		t.Fatalf("InsertDetection: %v", err)
	}
	if err := db.InsertEvent(&Event{
		CameraID: oldCam.ID, EventType: "danger_zone", Severity: "medium", StartTime: "2026-03-21T04:38:39Z", EndTime: "2026-03-21T04:38:40Z", Confidence: 0.7,
	}); err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	summaryCamID := oldCam.ID
	if err := db.InsertSummary(&DailySummary{Date: "2026-03-21", CameraID: &summaryCamID, Content: "{}"}); err != nil {
		t.Fatalf("InsertSummary: %v", err)
	}

	if err := db.ReassignCameraReferences(oldCam.ID, newCamID, 9); err != nil {
		t.Fatalf("ReassignCameraReferences: %v", err)
	}

	found, err := db.FindVideoFileByPath(vf.FilePath)
	if err != nil {
		t.Fatalf("FindVideoFileByPath: %v", err)
	}
	if found.CameraID != newCamID || found.RootID != 9 {
		t.Fatalf("expected video remapped to new camera/root, got camera=%d root=%d", found.CameraID, found.RootID)
	}
	var detectionCamID, eventCamID, summaryCameraID int
	if err := db.conn.QueryRow("SELECT camera_id FROM detections WHERE video_file_id = ?", vf.ID).Scan(&detectionCamID); err != nil {
		t.Fatalf("query detection camera: %v", err)
	}
	if err := db.conn.QueryRow("SELECT camera_id FROM events LIMIT 1").Scan(&eventCamID); err != nil {
		t.Fatalf("query event camera: %v", err)
	}
	if err := db.conn.QueryRow("SELECT camera_id FROM summaries LIMIT 1").Scan(&summaryCameraID); err != nil {
		t.Fatalf("query summary camera: %v", err)
	}
	if detectionCamID != newCamID || eventCamID != newCamID || summaryCameraID != newCamID {
		t.Fatalf("expected all camera refs remapped to %d, got detection=%d event=%d summary=%d", newCamID, detectionCamID, eventCamID, summaryCameraID)
	}
}

func TestMergePersonsReassignsDetectionsAppearancesAndHidesMergedIdentity(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	if _, err := db.conn.Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, 'cam', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (10, 1, 1, '/tmp/merge-face.mp4', 'merge-face.mp4', '2026-06-17T10:00:00Z', 60, 1, 'done');
		INSERT INTO persons (id, label, category, face_count, is_merged) VALUES
			(1, '主身份', 'family', 1, 0),
			(2, '待合并', 'unknown', 1, 0);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id)
		VALUES
			(101, 10, 1, '2026-06-17T10:00:10Z', 10, 'face', '[0,0,10,10]', 0.80, 1),
			(102, 10, 1, '2026-06-17T10:00:12Z', 12, 'face', '[1,1,11,11]', 0.90, 2);
		INSERT INTO identity_appearances (id, identity_type, person_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, duration_sec, detection_count, best_detection_id, confidence)
		VALUES
			(201, 'face', 1, 10, 1, '2026-06-17T10:00:10Z', '2026-06-17T10:00:10Z', 10, 10, 1, 1, 101, 0.80),
			(202, 'face', 2, 10, 1, '2026-06-17T10:00:12Z', '2026-06-17T10:00:12Z', 12, 12, 1, 1, 102, 0.90);`); err != nil {
		t.Fatalf("seed merge persons: %v", err)
	}

	if err := db.MergePersons([]int{1, 2}, 1, "主身份"); err != nil {
		t.Fatalf("MergePersons: %v", err)
	}

	var detCount, mergedFlag, appearanceCount, detectionCount int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE person_id = 1").Scan(&detCount); err != nil {
		t.Fatalf("query detections: %v", err)
	}
	if err := db.conn.QueryRow("SELECT is_merged FROM persons WHERE id = 2").Scan(&mergedFlag); err != nil {
		t.Fatalf("query merged flag: %v", err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*), COALESCE(MAX(detection_count),0) FROM identity_appearances WHERE identity_type = 'face' AND person_id = 1").Scan(&appearanceCount, &detectionCount); err != nil {
		t.Fatalf("query appearances: %v", err)
	}
	if detCount != 2 || mergedFlag != 1 || appearanceCount != 1 || detectionCount != 2 {
		t.Fatalf("expected detections=2 merged=1 appearances=1 detectionCount=2, got detections=%d merged=%d appearances=%d detectionCount=%d", detCount, mergedFlag, appearanceCount, detectionCount)
	}

	persons, err := db.GetPersons("")
	if err != nil {
		t.Fatalf("GetPersons: %v", err)
	}
	if len(persons) != 1 || persons[0].ID != 1 || persons[0].FaceCount != 1 {
		t.Fatalf("expected only target person with one appearance, got %#v", persons)
	}
	results, total, err := db.SearchFaces(1, 0, "", "", 1, 10)
	if err != nil {
		t.Fatalf("SearchFaces: %v", err)
	}
	if total != 1 || len(results) != 1 || results[0].DetectionCount != 2 {
		t.Fatalf("expected merged search result with two detections, total=%d results=%#v", total, results)
	}
}

func TestMergeBodiesReassignsDetectionsAppearancesAndHidesMergedIdentity(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	if _, err := db.conn.Exec(`
		INSERT INTO cameras (id, name, ss_camera_id, enabled) VALUES (1, 'cam', 1, 1);
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (11, 1, 1, '/tmp/merge-body.mp4', 'merge-body.mp4', '2026-06-17T11:00:00Z', 60, 1, 'done');
		INSERT INTO body_identities (id, label, category, appearance_count, is_merged, link_status) VALUES
			(1, 'Body-A', 'family', 1, 0, 'unlinked'),
			(2, 'Body-B', 'unknown', 1, 0, 'unlinked');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, body_identity_id)
		VALUES
			(111, 11, 1, '2026-06-17T11:00:10Z', 10, 'person', '[0,0,10,30]', 0.80, 1),
			(112, 11, 1, '2026-06-17T11:00:12Z', 12, 'person', '[1,1,11,31]', 0.90, 2);
		INSERT INTO identity_appearances (id, identity_type, body_identity_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, duration_sec, detection_count, best_detection_id, confidence)
		VALUES
			(211, 'body', 1, 11, 1, '2026-06-17T11:00:10Z', '2026-06-17T11:00:10Z', 10, 10, 1, 1, 111, 0.80),
			(212, 'body', 2, 11, 1, '2026-06-17T11:00:12Z', '2026-06-17T11:00:12Z', 12, 12, 1, 1, 112, 0.90);`); err != nil {
		t.Fatalf("seed merge bodies: %v", err)
	}

	if err := db.MergeBodies([]int{1, 2}, 1, "Body-A"); err != nil {
		t.Fatalf("MergeBodies: %v", err)
	}

	var detCount, mergedFlag, appearanceCount, detectionCount int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE body_identity_id = 1").Scan(&detCount); err != nil {
		t.Fatalf("query detections: %v", err)
	}
	if err := db.conn.QueryRow("SELECT is_merged FROM body_identities WHERE id = 2").Scan(&mergedFlag); err != nil {
		t.Fatalf("query merged flag: %v", err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*), COALESCE(MAX(detection_count),0) FROM identity_appearances WHERE identity_type = 'body' AND body_identity_id = 1").Scan(&appearanceCount, &detectionCount); err != nil {
		t.Fatalf("query appearances: %v", err)
	}
	if detCount != 2 || mergedFlag != 1 || appearanceCount != 1 || detectionCount != 2 {
		t.Fatalf("expected detections=2 merged=1 appearances=1 detectionCount=2, got detections=%d merged=%d appearances=%d detectionCount=%d", detCount, mergedFlag, appearanceCount, detectionCount)
	}

	bodies, err := db.GetBodies("")
	if err != nil {
		t.Fatalf("GetBodies: %v", err)
	}
	if len(bodies) != 1 || bodies[0].ID != 1 || bodies[0].AppearanceCount != 1 {
		t.Fatalf("expected only target body with one appearance, got %#v", bodies)
	}
	results, total, err := db.SearchBodies(1, 0, 0, "", "", 1, 10)
	if err != nil {
		t.Fatalf("SearchBodies: %v", err)
	}
	if total != 1 || len(results) != 1 || results[0].DetectionCount != 2 {
		t.Fatalf("expected merged body search result with two detections, total=%d results=%#v", total, results)
	}
}

func TestResetInterruptedAnalysisTasks(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, _ := db.FindOrCreateCamera(1, "test-cam", "/tmp/root/test-cam")
	vf := &VideoFile{
		CameraID:           cam.ID,
		FilePath:           "/tmp/interrupted.mp4",
		FileName:           "interrupted.mp4",
		StartTime:          "2026-04-01T19:36:44Z",
		Status:             "processing",
		LastAnalyzedOffset: 42,
	}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
		t.Fatalf("InsertAnalysisTask: %v", err)
	}

	var taskID int
	if err := db.conn.QueryRow("SELECT id FROM analysis_tasks WHERE video_file_id = ?", vf.ID).Scan(&taskID); err != nil {
		t.Fatalf("query task id: %v", err)
	}
	if err := db.UpdateAnalysisTaskStatus(taskID, "processing", ""); err != nil {
		t.Fatalf("UpdateAnalysisTaskStatus: %v", err)
	}

	for i := 0; i < 2; i++ {
		if err := db.InsertDetection(&Detection{
			VideoFileID:    vf.ID,
			CameraID:       cam.ID,
			Timestamp:      fmt.Sprintf("2026-04-01T19:36:%02dZ", 44+i),
			FrameOffsetSec: float64(i),
			DetectionType:  "person",
			BBox:           "[0,0,10,10]",
			Confidence:     0.9,
		}); err != nil {
			t.Fatalf("InsertDetection: %v", err)
		}
	}
	if err := db.InsertEvent(&Event{
		VideoFileID:  vf.ID,
		CameraID:     cam.ID,
		EventType:    "fall",
		Severity:     "medium",
		StartTime:    "2026-04-01T19:36:44Z",
		EndTime:      "2026-04-01T19:36:45Z",
		DetectionIDs: "[]",
		BBox:         "[0,0,10,10]",
		Confidence:   0.8,
	}); err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}

	resetCount, err := db.ResetInterruptedAnalysisTasks()
	if err != nil {
		t.Fatalf("ResetInterruptedAnalysisTasks: %v", err)
	}
	if resetCount != 1 {
		t.Fatalf("expected 1 reset task, got %d", resetCount)
	}

	var status string
	var offset float64
	if err := db.conn.QueryRow("SELECT status, last_analyzed_offset FROM video_files WHERE id = ?", vf.ID).Scan(&status, &offset); err != nil {
		t.Fatalf("query video file after reset: %v", err)
	}
	if status != "pending" {
		t.Fatalf("expected video file to be reset to pending, got %s", status)
	}
	if offset != 0 {
		t.Fatalf("expected last_analyzed_offset reset to 0, got %v", offset)
	}

	if err := db.conn.QueryRow("SELECT status FROM analysis_tasks WHERE id = ?", taskID).Scan(&status); err != nil {
		t.Fatalf("query task after reset: %v", err)
	}
	if status != "pending" {
		t.Fatalf("expected task reset to pending, got %s", status)
	}

	var detections int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE video_file_id = ?", vf.ID).Scan(&detections); err != nil {
		t.Fatalf("count detections after reset: %v", err)
	}
	if detections != 0 {
		t.Fatalf("expected partial detections to be cleared, got %d", detections)
	}
	var events int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM events WHERE video_file_id = ?", vf.ID).Scan(&events); err != nil {
		t.Fatalf("count events after reset: %v", err)
	}
	if events != 0 {
		t.Fatalf("expected partial events to be cleared, got %d", events)
	}
}

func TestDeleteCameraCascadeRemovesOnlyAiCamData(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	tmpDir := t.TempDir()
	targetVideo := filepath.Join(tmpDir, "target.mp4")
	otherVideo := filepath.Join(tmpDir, "other.mp4")
	if err := os.WriteFile(targetVideo, []byte("target-video"), 0644); err != nil {
		t.Fatalf("write target video: %v", err)
	}
	if err := os.WriteFile(otherVideo, []byte("other-video"), 0644); err != nil {
		t.Fatalf("write other video: %v", err)
	}

	if _, err := db.conn.Exec(`
		INSERT INTO cameras (id, root_id, name, source_path, ss_camera_id, enabled, config) VALUES
			(1, 1, '删除摄像头', '/videos/delete', 0, 1, '{}'),
			(2, 1, '保留摄像头', '/videos/keep', 0, 1, '{}');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status) VALUES
			(11, 1, 1, ?, 'target.mp4', '2026-06-17T10:00:00Z', 60, 12, 'done'),
			(21, 1, 2, ?, 'other.mp4', '2026-06-17T11:00:00Z', 60, 11, 'done');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status) VALUES
			(101, 11, 'analyze', 'done'),
			(201, 21, 'analyze', 'done');
		INSERT INTO persons (id, label, category, face_count, is_merged) VALUES
			(1, '只属于删除摄像头的人脸', 'unknown', 1, 0),
			(2, '跨摄像头人脸', 'family', 2, 0);
		INSERT INTO body_identities (id, label, category, appearance_count, link_status, is_merged) VALUES
			(1, '只属于删除摄像头的人形', 'unknown', 1, 'unlinked', 0),
			(2, '跨摄像头人形', 'family', 2, 'unlinked', 0);
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence, person_id, body_identity_id) VALUES
			(1001, 11, 1, '2026-06-17T10:00:01Z', 1, 'face', 0.9, 1, NULL),
			(1002, 11, 1, '2026-06-17T10:00:02Z', 2, 'face', 0.9, 2, NULL),
			(1003, 11, 1, '2026-06-17T10:00:03Z', 3, 'person', 0.8, NULL, 1),
			(1004, 11, 1, '2026-06-17T10:00:04Z', 4, 'person', 0.8, NULL, 2),
			(2001, 21, 2, '2026-06-17T11:00:01Z', 1, 'face', 0.9, 2, NULL),
			(2002, 21, 2, '2026-06-17T11:00:02Z', 2, 'person', 0.8, NULL, 2);
		INSERT INTO identity_appearances (id, identity_type, person_id, body_identity_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, detection_count) VALUES
			(301, 'face', 1, NULL, 11, 1, '2026-06-17T10:00:01Z', '2026-06-17T10:00:02Z', 1, 2, 1),
			(302, 'face', 2, NULL, 11, 1, '2026-06-17T10:00:02Z', '2026-06-17T10:00:03Z', 2, 3, 1),
			(303, 'body', NULL, 1, 11, 1, '2026-06-17T10:00:03Z', '2026-06-17T10:00:04Z', 3, 4, 1),
			(304, 'body', NULL, 2, 11, 1, '2026-06-17T10:00:04Z', '2026-06-17T10:00:05Z', 4, 5, 1),
			(401, 'face', 2, NULL, 21, 2, '2026-06-17T11:00:01Z', '2026-06-17T11:00:02Z', 1, 2, 1),
			(402, 'body', NULL, 2, 21, 2, '2026-06-17T11:00:02Z', '2026-06-17T11:00:03Z', 2, 3, 1);
		INSERT INTO events (id, video_file_id, camera_id, event_type, severity, start_time, end_time, detection_ids, confidence) VALUES
			(501, 11, 1, 'fall', 'medium', '2026-06-17T10:00:03Z', '2026-06-17T10:00:04Z', '[1003]', 0.8),
			(502, 21, 2, 'fall', 'medium', '2026-06-17T11:00:02Z', '2026-06-17T11:00:03Z', '[2002]', 0.8);
		INSERT INTO summaries (id, date, camera_id, content) VALUES
			(601, '2026-06-17', 1, '{}'),
			(602, '2026-06-17', 2, '{}'),
			(603, '2026-06-17', NULL, '{}')`,
		targetVideo, otherVideo); err != nil {
		t.Fatalf("seed delete camera data: %v", err)
	}

	result, err := db.DeleteCameraCascade(1)
	if err != nil {
		t.Fatalf("DeleteCameraCascade: %v", err)
	}
	if result.VideoFiles != 1 || result.Tasks != 1 || result.Detections != 4 || result.Appearances != 4 || result.Events != 1 || result.Summaries != 2 {
		t.Fatalf("unexpected delete result: %+v", result)
	}
	if result.OrphanPersons != 1 || result.OrphanBodies != 1 {
		t.Fatalf("expected one orphan face and body identity removed, got %+v", result)
	}
	if _, err := os.Stat(targetVideo); err != nil {
		t.Fatalf("real target video should not be deleted: %v", err)
	}
	if _, err := os.Stat(otherVideo); err != nil {
		t.Fatalf("real other video should not be deleted: %v", err)
	}

	for table, query := range map[string]string{
		"cameras":              "SELECT COUNT(*) FROM cameras WHERE id = 1",
		"video_files":          "SELECT COUNT(*) FROM video_files WHERE camera_id = 1",
		"analysis_tasks":       "SELECT COUNT(*) FROM analysis_tasks WHERE video_file_id = 11",
		"detections":           "SELECT COUNT(*) FROM detections WHERE camera_id = 1 OR video_file_id = 11",
		"identity_appearances": "SELECT COUNT(*) FROM identity_appearances WHERE camera_id = 1 OR video_file_id = 11",
		"events":               "SELECT COUNT(*) FROM events WHERE camera_id = 1 OR video_file_id = 11",
		"summaries":            "SELECT COUNT(*) FROM summaries WHERE camera_id = 1 OR camera_id IS NULL",
		"orphan_person":        "SELECT COUNT(*) FROM persons WHERE id = 1",
		"orphan_body":          "SELECT COUNT(*) FROM body_identities WHERE id = 1",
	} {
		var count int
		if err := db.conn.QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("expected %s cleared, got %d", table, count)
		}
	}

	var keptVideos, keptEvents, keptSummaries, keptPersonCount, keptBodyCount int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM video_files WHERE camera_id = 2").Scan(&keptVideos); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM events WHERE camera_id = 2").Scan(&keptEvents); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM summaries WHERE camera_id = 2").Scan(&keptSummaries); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT face_count FROM persons WHERE id = 2").Scan(&keptPersonCount); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT appearance_count FROM body_identities WHERE id = 2").Scan(&keptBodyCount); err != nil {
		t.Fatal(err)
	}
	if keptVideos != 1 || keptEvents != 1 || keptSummaries != 1 || keptPersonCount != 1 || keptBodyCount != 1 {
		t.Fatalf("kept camera data/counts changed unexpectedly: videos=%d events=%d summaries=%d face=%d body=%d", keptVideos, keptEvents, keptSummaries, keptPersonCount, keptBodyCount)
	}
}

func TestDeleteCameraCascadeRejectsProcessingTasks(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	if _, err := db.conn.Exec(`
		INSERT INTO cameras (id, root_id, name, source_path, ss_camera_id, enabled, config)
		VALUES (1, 1, '正在分析摄像头', '/videos/processing', 0, 1, '{}');
		INSERT INTO video_files (id, root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (11, 1, 1, '/tmp/processing.mp4', 'processing.mp4', '2026-06-17T10:00:00Z', 60, 12, 'processing');
		INSERT INTO analysis_tasks (id, video_file_id, task_type, status)
		VALUES (101, 11, 'analyze', 'processing');
		INSERT INTO detections (id, video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, confidence)
		VALUES (1001, 11, 1, '2026-06-17T10:00:01Z', 1, 'face', 0.9)`); err != nil {
		t.Fatalf("seed processing camera data: %v", err)
	}

	_, err := db.DeleteCameraCascade(1)
	if err == nil {
		t.Fatal("expected processing camera delete to fail")
	}
	if !errors.Is(err, ErrCameraHasProcessingTasks) {
		t.Fatalf("expected ErrCameraHasProcessingTasks, got %v", err)
	}
	for table, query := range map[string]string{
		"cameras":        "SELECT COUNT(*) FROM cameras WHERE id = 1",
		"video_files":    "SELECT COUNT(*) FROM video_files WHERE camera_id = 1",
		"analysis_tasks": "SELECT COUNT(*) FROM analysis_tasks WHERE video_file_id = 11",
		"detections":     "SELECT COUNT(*) FROM detections WHERE video_file_id = 11",
	} {
		var count int
		if err := db.conn.QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("expected %s unchanged, got %d", table, count)
		}
	}
}

func TestInsertVideoFileIsIdempotentPerCameraPath(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, err := db.FindOrCreateCamera(1, "idempotent-cam", "/tmp/root/idempotent-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	first := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/same.mp4", FileName: "same.mp4", StartTime: "2026-06-17T00:00:00Z", Status: "pending"}
	second := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/same.mp4", FileName: "same.mp4", StartTime: "2026-06-17T00:00:00Z", Status: "pending"}
	if err := db.InsertVideoFile(first); err != nil {
		t.Fatalf("InsertVideoFile first: %v", err)
	}
	if err := db.InsertVideoFile(second); err != nil {
		t.Fatalf("InsertVideoFile second: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("expected same video id, got %d and %d", first.ID, second.ID)
	}
	var count int
	if err := db.conn.QueryRow("SELECT COUNT(*) FROM video_files WHERE camera_id = ? AND file_path = ?", cam.ID, "/tmp/same.mp4").Scan(&count); err != nil {
		t.Fatalf("count videos: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one video file, got %d", count)
	}
	created, err := db.EnsureAnalysisTask(first.ID, "analyze")
	if err != nil || !created {
		t.Fatalf("EnsureAnalysisTask first created=%v err=%v", created, err)
	}
	created, err = db.EnsureAnalysisTask(second.ID, "analyze")
	if err != nil {
		t.Fatalf("EnsureAnalysisTask second: %v", err)
	}
	if created {
		t.Fatalf("expected duplicate active task to be ignored")
	}
}

func TestEventStoresVideoFileID(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, err := db.FindOrCreateCamera(1, "event-cam", "/tmp/root/event-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/event.mp4", FileName: "event.mp4", StartTime: "2026-06-17T10:00:00Z", DurationSec: 120, Status: "done"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := db.InsertEvent(&Event{
		VideoFileID: vf.ID,
		CameraID:    cam.ID,
		EventType:   "fall",
		Severity:    "medium",
		StartTime:   "2026-06-17T10:00:07Z",
		EndTime:     "2026-06-17T10:00:08Z",
		BBox:        "[1,2,3,4]",
		Confidence:  0.77,
	}); err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}
	events, err := db.GetEvents("fall", "", cam.ID, "2026-06-17", "2026-06-17", nil)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected one event, got %d", len(events))
	}
	if events[0].VideoFileID != vf.ID || events[0].FileName != "event.mp4" || events[0].StartOffsetSec != 7 {
		t.Fatalf("event video context mismatch: %+v", events[0])
	}
}

func TestClaimNextPendingTaskIsAtomic(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	cam, err := db.FindOrCreateCamera(1, "claim-cam", "/tmp/root/claim-cam")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	vf := &VideoFile{CameraID: cam.ID, FilePath: "/tmp/claim.mp4", FileName: "claim.mp4", StartTime: "2026-06-17T00:00:00Z", Status: "pending"}
	if err := db.InsertVideoFile(vf); err != nil {
		t.Fatalf("InsertVideoFile: %v", err)
	}
	if err := db.InsertAnalysisTask(vf.ID, "analyze"); err != nil {
		t.Fatalf("InsertAnalysisTask: %v", err)
	}
	first, err := db.ClaimNextPendingTask()
	if err != nil {
		t.Fatalf("ClaimNextPendingTask first: %v", err)
	}
	if first == nil || first.VideoFileID != vf.ID || first.Status != "processing" {
		t.Fatalf("unexpected first claim: %+v", first)
	}
	second, err := db.ClaimNextPendingTask()
	if err != nil {
		t.Fatalf("ClaimNextPendingTask second: %v", err)
	}
	if second != nil {
		t.Fatalf("expected no second claim, got %+v", second)
	}
}

func TestUpdateAnalysisTaskStatusReturnsNoRows(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	if err := db.UpdateAnalysisTaskStatus(999999, "done", ""); err == nil {
		t.Fatal("expected error for missing analysis task")
	}
}

func TestBodyIdentityLifecycle(t *testing.T) {
	db := mustOpen(t)
	defer db.Close()

	person := &Person{Label: "张三", Category: "family", FaceEmbedding: []byte{1, 2, 3}, FaceCount: 1}
	if err := db.InsertPerson(person); err != nil {
		t.Fatalf("InsertPerson: %v", err)
	}

	embedding := make([]float32, 512)
	embedding[0] = 1
	body, score, err := db.MatchOrCreateBodyIdentity(embedding, "")
	if err != nil {
		t.Fatalf("MatchOrCreateBodyIdentity: %v", err)
	}
	if body.ID == 0 || score == 0 {
		t.Fatalf("expected created body identity with score, got body=%+v score=%v", body, score)
	}

	if err := db.UpdateBody(body.ID, "院子里的大人", "family"); err != nil {
		t.Fatalf("UpdateBody: %v", err)
	}
	if err := db.LinkBodyToFace(body.ID, person.ID); err != nil {
		t.Fatalf("LinkBodyToFace: %v", err)
	}

	items, err := db.GetBodies("")
	if err != nil {
		t.Fatalf("GetBodies: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 body, got %d", len(items))
	}
	if items[0].LinkedFacePersonID == nil || *items[0].LinkedFacePersonID != person.ID {
		t.Fatalf("expected linked face person id %d, got %+v", person.ID, items[0].LinkedFacePersonID)
	}
	if items[0].LinkedFaceLabel != "张三" {
		t.Fatalf("expected linked face label 张三, got %q", items[0].LinkedFaceLabel)
	}

	if err := db.SetPersonThumbnailIfEmpty(person.ID, "face-thumb-1.jpg"); err != nil {
		t.Fatalf("SetPersonThumbnailIfEmpty: %v", err)
	}
	people, err := db.GetPersons("")
	if err != nil {
		t.Fatalf("GetPersons: %v", err)
	}
	if len(people) != 1 || people[0].ThumbnailPath != "face-thumb-1.jpg" {
		t.Fatalf("expected face thumbnail persisted, got %+v", people)
	}

	if err := db.UnlinkBodyFromFace(body.ID); err != nil {
		t.Fatalf("UnlinkBodyFromFace: %v", err)
	}
	items, err = db.GetBodies("")
	if err != nil {
		t.Fatalf("GetBodies after unlink: %v", err)
	}
	if items[0].LinkedFacePersonID != nil || items[0].LinkStatus != "unlinked" {
		t.Fatalf("expected unlinked body, got %+v", items[0])
	}
}

func mustOpen(t *testing.T) *Database {
	t.Helper()
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return db
}
