package workers

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/aicam/internal/db"
)

// SummaryWorker generates daily summaries from detection data.
type SummaryWorker struct {
	db *db.Database
}

func NewSummaryWorker(database *db.Database) *SummaryWorker {
	return &SummaryWorker{db: database}
}

// GenerateForDate generates summaries for a specific date across all cameras.
func (w *SummaryWorker) GenerateForDate(date string) (int, error) {
	return w.GenerateForDateRange(date, date, nil)
}

// GenerateForDateRange generates summaries for a date range across specified cameras.
func (w *SummaryWorker) GenerateForDateRange(dateFrom, dateTo string, cameraIDs []int) (int, error) {
	var cameras []db.Camera
	var err error

	if len(cameraIDs) > 0 {
		for _, id := range cameraIDs {
			// Use raw query since we don't have GetCameraByID
			cam := w.queryCamera(id)
			if cam != nil {
				cameras = append(cameras, *cam)
			}
		}
	} else {
		cameras, err = w.db.GetCameras()
		if err != nil {
			return 0, fmt.Errorf("get cameras: %w", err)
		}
	}

	totalCount := 0
	current := dateFrom
	for {
		for _, cam := range cameras {
			summary, err := w.buildSummary(current, cam)
			if err != nil {
				log.Printf("summary: build for camera %d on %s: %v", cam.ID, current, err)
				continue
			}
			if summary == nil {
				continue
			}
			if err := w.db.InsertSummary(summary); err != nil {
				log.Printf("summary: insert for camera %d on %s: %v", cam.ID, current, err)
				continue
			}
			totalCount++
		}
		if current == dateTo {
			break
		}
		t, _ := time.Parse("2006-01-02", current)
		current = t.AddDate(0, 0, 1).Format("2006-01-02")
		if current > dateTo {
			break
		}
	}

	return totalCount, nil
}

func (w *SummaryWorker) queryCamera(id int) *db.Camera {
	cams, err := w.db.GetCameras()
	if err != nil {
		return nil
	}
	for _, c := range cams {
		if c.ID == id {
			return &c
		}
	}
	return nil
}

type summaryContent struct {
	Status              string         `json:"status"`
	StatusMessage       string         `json:"status_message"`
	Persons             []personEntry  `json:"persons"`
	FaceAppearanceCount int            `json:"face_appearance_count"`
	BodyAppearanceCount int            `json:"body_appearance_count"`
	EventCount          int            `json:"event_count"`
	EventTypeCounts     map[string]int `json:"event_type_counts"`
	ActivityCount       int            `json:"activity_count"`
	ActivityPercent     float64        `json:"activity_percent"`
}

type personEntry struct {
	Label       string   `json:"label"`
	Category    string   `json:"category"`
	Appearances int      `json:"appearances"`
	TimeRanges []string `json:"time_ranges"`
}

func (w *SummaryWorker) buildSummary(date string, cam db.Camera) (*db.DailySummary, error) {
	conn := w.db.Conn()

	var videoCount int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM video_files WHERE camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&videoCount); err != nil {
		videoCount = 0
	}

	// Count detections
	var detCount int
	err := conn.QueryRow(
		"SELECT COUNT(*) FROM detections WHERE camera_id = ? AND date(timestamp) = ?",
		cam.ID, date).Scan(&detCount)
	if err != nil {
		detCount = 0
	}

	// Count events
	var evtCount int
	err = conn.QueryRow(
		"SELECT COUNT(*) FROM events WHERE camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&evtCount)
	if err != nil {
		evtCount = 0
	}

	// Query face appearances by person.
	rows, err := conn.Query(
		`SELECT p.label, p.category, COUNT(*) as cnt,
		        GROUP_CONCAT(COALESCE(substr(ia.start_time, 12, 8), '') || '~' || COALESCE(substr(ia.end_time, 12, 8), ''), '|')
		 FROM identity_appearances ia
		 JOIN persons p ON ia.person_id = p.id
		 WHERE ia.identity_type = 'face' AND ia.camera_id = ? AND date(ia.start_time) = ?
		 GROUP BY ia.person_id, p.label, p.category
		 ORDER BY cnt DESC, p.id ASC`, cam.ID, date)
	var persons []personEntry
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var pe personEntry
			var timeRanges string
			if err := rows.Scan(&pe.Label, &pe.Category, &pe.Appearances, &timeRanges); err != nil {
				continue
			}
			pe.TimeRanges = splitTimeRanges(timeRanges)
			persons = append(persons, pe)
		}
	}

	var faceAppearanceCount int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'face' AND camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&faceAppearanceCount); err != nil {
		faceAppearanceCount = 0
	}

	var bodyAppearanceCount int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'body' AND camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&bodyAppearanceCount); err != nil {
		bodyAppearanceCount = 0
	}

	eventTypeCounts := map[string]int{}
	eventRows, err := conn.Query(
		`SELECT event_type, COUNT(*) FROM events
		 WHERE camera_id = ? AND date(start_time) = ?
		 GROUP BY event_type`, cam.ID, date)
	if err == nil {
		defer eventRows.Close()
		for eventRows.Next() {
			var eventType string
			var count int
			if err := eventRows.Scan(&eventType, &count); err != nil {
				continue
			}
			eventTypeCounts[eventType] = count
		}
	}

	// If no data and no videos for this camera/date, skip summary generation.
	if detCount == 0 && evtCount == 0 && len(persons) == 0 && bodyAppearanceCount == 0 && videoCount == 0 {
		return nil, nil
	}

	content := summaryContent{
		Status:              "ready",
		StatusMessage:       "已生成真实摘要",
		Persons:             persons,
		FaceAppearanceCount: faceAppearanceCount,
		BodyAppearanceCount: bodyAppearanceCount,
		EventCount:          evtCount,
		EventTypeCounts:     eventTypeCounts,
		ActivityCount:       detCount,
	}
	if detCount == 0 && evtCount == 0 && faceAppearanceCount == 0 && bodyAppearanceCount == 0 {
		content.Status = "empty"
		content.StatusMessage = "当日录像已分析，但未检测到人脸、人形或风险事件"
	}
	if detCount > 0 {
		// Assume max 86400 detections per day (1 fps * 86400s)
		pct := float64(detCount) / 86400.0 * 100.0
		if pct > 100 {
			pct = 100
		}
		content.ActivityPercent = pct
	}

	contentJSON, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("marshal summary: %w", err)
	}

	camID := cam.ID
	return &db.DailySummary{
		Date:        date,
		CameraID:    &camID,
		Content:     string(contentJSON),
	}, nil
}

func splitTimeRanges(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, "|")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "~" {
			continue
		}
		result = append(result, part)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
