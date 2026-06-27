package workers

import (
	"encoding/json"
	"testing"

	"github.com/zhxiaom5/aicam/internal/db"
)

func TestBuildSummaryUsesAppearancesAndStructuredStatus(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	cam, err := database.FindOrCreateCamera(1, "正常-客厅摄像头2", "/tmp/root/cam2")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}

	if _, err := database.Conn().Exec(`
		INSERT INTO video_files (id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (18, ?, '/tmp/demo.mp4', 'demo.mp4', '2026-06-14T19:33:34Z', 127, 1024, 'done');
		INSERT INTO persons (id, label, category, face_count) VALUES (7, '正正', 'unknown', 0);
		INSERT INTO body_identities (id, label, category, appearance_count, link_status) VALUES (11, 'body-11', 'unknown', 0, 'unlinked');
		INSERT INTO detections (video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence)
		VALUES
			(18, ?, '2026-06-14T19:33:41Z', 7, 'face', '[0,0,10,10]', 0.9),
			(18, ?, '2026-06-14T19:33:47Z', 13, 'body', '[1,1,20,20]', 0.8),
			(18, ?, '2026-06-14T19:34:05Z', 31, 'body', '[1,1,20,20]', 0.82);
		INSERT INTO identity_appearances
			(identity_type, person_id, body_identity_id, video_file_id, camera_id, start_time, end_time, start_offset_sec, end_offset_sec, duration_sec, detection_count, best_detection_id, confidence, thumbnail_path)
		VALUES
			('face', 7, NULL, 18, ?, '2026-06-14T19:33:41Z', '2026-06-14T19:34:54Z', 7, 80, 73, 31, 0, 0.89, ''),
			('body', NULL, 11, 18, ?, '2026-06-14T19:33:41Z', '2026-06-14T19:35:01Z', 7, 87, 80, 48, 0, 0.84, '');
		INSERT INTO events (camera_id, event_type, severity, start_time, end_time, confidence)
		VALUES (?, 'fall', 'medium', '2026-06-14T19:34:57Z', '2026-06-14T19:35:02Z', 0.65);
	`, cam.ID, cam.ID, cam.ID, cam.ID, cam.ID, cam.ID, cam.ID); err != nil {
		t.Fatalf("seed summary data: %v", err)
	}

	worker := NewSummaryWorker(database)
	summary, err := worker.buildSummary("2026-06-14", *cam)
	if err != nil {
		t.Fatalf("buildSummary: %v", err)
	}
	if summary == nil {
		t.Fatal("expected summary to be generated")
	}

	var content summaryContent
	if err := json.Unmarshal([]byte(summary.Content), &content); err != nil {
		t.Fatalf("unmarshal summary content: %v", err)
	}

	if content.Status != "ready" {
		t.Fatalf("expected ready summary, got %s", content.Status)
	}
	if content.FaceAppearanceCount != 2 || content.BodyAppearanceCount != 1 {
		t.Fatalf("expected 2 face appearances (1 identified + 1 unknown) and 1 body appearance, got face=%d body=%d", content.FaceAppearanceCount, content.BodyAppearanceCount)
	}
	if content.EventTypeCounts["fall"] != 1 {
		t.Fatalf("expected fall event count 1, got %#v", content.EventTypeCounts)
	}
	if len(content.Persons) != 2 {
		t.Fatalf("expected identified + unknown face summary entries, got %#v", content.Persons)
	}
	if content.Persons[0].Label != "正正" || content.Persons[0].Appearances != 1 {
		t.Fatalf("expected first person to be 正正, got %#v", content.Persons[0])
	}
	if content.Persons[1].Label != "未识别人脸" || content.Persons[1].Appearances != 1 {
		t.Fatalf("expected second person to be 未识别人脸, got %#v", content.Persons[1])
	}
	if len(content.Bodies) != 1 || content.Bodies[0].Label != "body-11" || content.Bodies[0].Appearances != 1 {
		t.Fatalf("expected one body summarized from appearances, got %#v", content.Bodies)
	}
	if len(content.DangerEvents) != 1 || content.DangerEvents[0].EventType != "fall" || content.DangerEvents[0].Count != 1 {
		t.Fatalf("expected one danger event summary, got %#v", content.DangerEvents)
	}
	if len(content.Persons[0].TimeRanges) != 1 || content.Persons[0].TimeRanges[0] != "19:33:41~19:34:54" {
		t.Fatalf("unexpected time ranges: %#v", content.Persons[0].TimeRanges)
	}
	if len(content.Bodies[0].TimeRanges) != 1 || content.Bodies[0].TimeRanges[0] != "19:33:41~19:35:01" {
		t.Fatalf("unexpected body time ranges: %#v", content.Bodies[0].TimeRanges)
	}
	if len(content.DangerEvents[0].TimeRanges) != 1 || content.DangerEvents[0].TimeRanges[0] != "19:34:57~19:35:02" {
		t.Fatalf("unexpected danger event time ranges: %#v", content.DangerEvents[0].TimeRanges)
	}
	if content.ActivityCount != 2 {
		t.Fatalf("expected 2 activity segments, got %d", content.ActivityCount)
	}
	if len(content.HourlyFaceAppearances) != 24 || content.HourlyFaceAppearances[19] != 2 {
		t.Fatalf("expected hourly face appearance at 19, got %#v", content.HourlyFaceAppearances)
	}
	if len(content.HourlyBodyAppearances) != 24 || content.HourlyBodyAppearances[19] != 1 {
		t.Fatalf("expected hourly body appearance at 19, got %#v", content.HourlyBodyAppearances)
	}
	if len(content.HourlyEvents) != 24 || content.HourlyEvents[19] != 1 {
		t.Fatalf("expected hourly event at 19, got %#v", content.HourlyEvents)
	}
	if len(content.HourlyActivity) != 24 || content.HourlyActivity[19] != 2 {
		t.Fatalf("expected hourly activity segments at 19, got %#v", content.HourlyActivity)
	}
}

func TestBuildSummaryCreatesEmptyStatusWhenVideosExistWithoutHits(t *testing.T) {
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	cam, err := database.FindOrCreateCamera(1, "山东老家天井2", "/tmp/root/shandong")
	if err != nil {
		t.Fatalf("FindOrCreateCamera: %v", err)
	}
	if _, err := database.Conn().Exec(`
		INSERT INTO video_files (camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (?, '/tmp/empty.mp4', 'empty.mp4', '2026-06-14T08:00:00Z', 60, 512, 'done')
	`, cam.ID); err != nil {
		t.Fatalf("seed empty summary video: %v", err)
	}

	worker := NewSummaryWorker(database)
	summary, err := worker.buildSummary("2026-06-14", *cam)
	if err != nil {
		t.Fatalf("buildSummary: %v", err)
	}
	if summary == nil {
		t.Fatal("expected empty summary record when videos exist")
	}

	var content summaryContent
	if err := json.Unmarshal([]byte(summary.Content), &content); err != nil {
		t.Fatalf("unmarshal summary content: %v", err)
	}
	if content.Status != "empty" {
		t.Fatalf("expected empty summary status, got %s", content.Status)
	}
	if content.StatusMessage == "" {
		t.Fatal("expected empty summary to include status message")
	}
}
