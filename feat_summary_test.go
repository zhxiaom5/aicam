package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zhxiaom5/aicam/internal/api"
	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/workers"
)

func TestFEAT005_SummaryGenerateAndRetrieve(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	cam1ID := 1
	cam2ID := 2

	// Insert detections with explicit timestamps and person_id
	insertSummaryTestDetections(t, database, cam1ID, cam2ID)

	// Insert events for camera 2 with matching date
	database.Conn().Exec(
		"INSERT INTO events (camera_id, event_type, severity, start_time, confidence) VALUES (?, ?, ?, ?, ?)",
		2, "climbing", "high", "2026-06-09T06:00:00", 0.87)
	database.Conn().Exec(
		"INSERT INTO events (camera_id, event_type, severity, start_time, confidence) VALUES (?, ?, ?, ?, ?)",
		2, "climbing", "high", "2026-06-09T06:00:00", 0.87)

	summaryWorker := workers.NewSummaryWorker(database)
	count, err := summaryWorker.GenerateForDate("2026-06-09")
	if err != nil {
		t.Fatalf("GenerateForDate failed: %v", err)
	}
	if count < 1 {
		t.Errorf("expected at least 1 summary, got %d", count)
	}

	summaries, err := database.GetSummaries("2026-06-09", nil)
	if err != nil {
		t.Fatalf("GetSummaries failed: %v", err)
	}
	if len(summaries) < 1 {
		t.Errorf("expected at least 1 summary record, got %d", len(summaries))
	}

	// Verify summary content
	for _, s := range summaries {
		var content struct {
			Persons      []map[string]interface{} `json:"persons"`
			EventCount   int                      `json:"event_count"`
			ActivityPct  float64                  `json:"activity_percent"`
		}
		if err := json.Unmarshal([]byte(s.Content), &content); err != nil {
			t.Fatalf("parse summary content: %v", err)
		}
		t.Logf("Camera %d: %d persons, %d events, activity=%.1f%%",
			*s.CameraID, len(content.Persons), content.EventCount, content.ActivityPct)
	}

	// API test
	handler := &api.Handler{DB: database}
	router := api.NewRouter(handler)
	srv := httptest.NewServer(router)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/summaries?date=2026-06-09")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var apiResult []db.DailySummary
	if err := json.NewDecoder(resp.Body).Decode(&apiResult); err != nil {
		t.Fatalf("decode API response: %v", err)
	}
	if len(apiResult) < 1 {
		t.Errorf("API expected at least 1 summary, got %d", len(apiResult))
	}
}

func TestFEAT006_ManualTriggerSummary(t *testing.T) {
	database := setupTestDB(t)
	defer database.Close()

	insertSummaryTestDetections(t, database, 1, 2)

	summaryWorker := workers.NewSummaryWorker(database)
	handler := &api.Handler{DB: database}
	router := api.NewRouter(handler)
	srv := httptest.NewServer(router)
	defer srv.Close()

	_, err := summaryWorker.GenerateForDateRange("2026-06-08", "2026-06-09", []int{1})
	if err != nil {
		t.Fatalf("GenerateForDateRange failed: %v", err)
	}

	s1, _ := database.GetSummaries("2026-06-08", intPtr(1))
	s2, _ := database.GetSummaries("2026-06-09", intPtr(1))

	t.Logf("summaries for 2026-06-08: %d, for 2026-06-09: %d", len(s1), len(s2))
}

func insertSummaryTestDetections(t *testing.T, database *db.Database, cam1ID, cam2ID int) {
	t.Helper()
	detData := []struct {
		camID   int
		offset  float64
		detType string
		person  int
	}{
		{cam1ID, 10.0, "person", 1},
		{cam1ID, 11.0, "person", 1},
		{cam1ID, 15.0, "person", 2},
		{cam1ID, 60.0, "person", 1},
		{cam2ID, 5.0, "person", 1},
		{cam2ID, 6.0, "face", 1},
		{cam2ID, 20.0, "person", 3},
	}

	for _, d := range detData {
		vf := &db.VideoFile{
			CameraID:  d.camID,
			FilePath:  fmt.Sprintf("/tmp/summary_test_%0.f.mp4", d.offset),
			FileName:  "summary_test.mp4",
			StartTime: "2026-06-09T00:00:00Z",
			Status:    "done",
		}
		if err := database.InsertVideoFile(vf); err != nil {
			t.Fatal(err)
		}
		_, err := database.Conn().Exec(
			"INSERT INTO detections (video_file_id, camera_id, timestamp, frame_offset_sec, detection_type, bbox, confidence, person_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			vf.ID, d.camID, "2026-06-09T10:00:00", d.offset, d.detType, "[0,0,100,100]", 0.9, d.person)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func intPtr(i int) *int { return &i }
