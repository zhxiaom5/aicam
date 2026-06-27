package workers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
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
	Status                string         `json:"status"`
	StatusMessage         string         `json:"status_message"`
	Persons               []personEntry  `json:"persons"`
	Bodies                []personEntry  `json:"bodies"`
	DangerEvents          []eventEntry   `json:"danger_events"`
	FaceAppearanceCount   int            `json:"face_appearance_count"`
	BodyAppearanceCount   int            `json:"body_appearance_count"`
	EventCount            int            `json:"event_count"`
	EventTypeCounts       map[string]int `json:"event_type_counts"`
	ActivityCount         int            `json:"activity_count"`
	ActivityPercent       float64        `json:"activity_percent"`
	HourlyFaceAppearances []int          `json:"hourly_face_appearances"`
	HourlyBodyAppearances []int          `json:"hourly_body_appearances"`
	HourlyEvents          []int          `json:"hourly_events"`
	HourlyActivity        []int          `json:"hourly_activity"`
}

const activitySegmentGap = 10 * time.Second

type personEntry struct {
	Label       string   `json:"label"`
	Category    string   `json:"category"`
	Appearances int      `json:"appearances"`
	TimeRanges  []string `json:"time_ranges"`
}

type eventEntry struct {
	EventType  string   `json:"event_type"`
	Count      int      `json:"count"`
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

	// Count detections for occupancy percentage.
	var detCount int
	err := conn.QueryRow(
		"SELECT COUNT(*) FROM detections WHERE camera_id = ? AND date(timestamp) = ?",
		cam.ID, date).Scan(&detCount)
	if err != nil {
		detCount = 0
	}

	activityCount := countActivitySegments(conn, cam.ID, date)
	hourlyActivity := countHourlyActivitySegments(conn, cam.ID, date)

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
	unknownFaces, err := w.db.GetUnknownAppearanceSummaries("face", cam.ID, date)
	if err == nil && len(unknownFaces) > 0 {
		persons = append(persons, personEntry{
			Label:       "未识别人脸",
			Category:    "unknown",
			Appearances: len(unknownFaces),
			TimeRanges:  collectSummaryTimeRanges(unknownFaces),
		})
	}

	bodyRows, err := conn.Query(
		`SELECT b.label, b.category, COUNT(*) as cnt,
		        GROUP_CONCAT(COALESCE(substr(ia.start_time, 12, 8), '') || '~' || COALESCE(substr(ia.end_time, 12, 8), ''), '|')
		 FROM identity_appearances ia
		 JOIN body_identities b ON ia.body_identity_id = b.id
		 WHERE ia.identity_type = 'body' AND ia.camera_id = ? AND date(ia.start_time) = ?
		 GROUP BY ia.body_identity_id, b.label, b.category
		 ORDER BY cnt DESC, b.id ASC`, cam.ID, date)
	var bodies []personEntry
	if err == nil {
		defer bodyRows.Close()
		for bodyRows.Next() {
			var body personEntry
			var timeRanges string
			if err := bodyRows.Scan(&body.Label, &body.Category, &body.Appearances, &timeRanges); err != nil {
				continue
			}
			body.TimeRanges = splitTimeRanges(timeRanges)
			bodies = append(bodies, body)
		}
	}
	unknownBodies, err := w.db.GetUnknownAppearanceSummaries("body", cam.ID, date)
	if err == nil && len(unknownBodies) > 0 {
		bodies = append(bodies, personEntry{
			Label:       "未识别人形",
			Category:    "unknown",
			Appearances: len(unknownBodies),
			TimeRanges:  collectSummaryTimeRanges(unknownBodies),
		})
	}

	var faceAppearanceCount int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'face' AND camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&faceAppearanceCount); err != nil {
		faceAppearanceCount = 0
	}
	faceAppearanceCount += len(unknownFaces)
	hourlyFaceAppearances := countHourlyRows(conn,
		"SELECT CAST(strftime('%H', start_time) AS INTEGER), COUNT(*) FROM identity_appearances WHERE identity_type = 'face' AND camera_id = ? AND date(start_time) = ? GROUP BY 1",
		cam.ID, date)
	addUnknownHourlyCounts(hourlyFaceAppearances, unknownFaces)

	var bodyAppearanceCount int
	if err := conn.QueryRow(
		"SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'body' AND camera_id = ? AND date(start_time) = ?",
		cam.ID, date).Scan(&bodyAppearanceCount); err != nil {
		bodyAppearanceCount = 0
	}
	bodyAppearanceCount += len(unknownBodies)
	hourlyBodyAppearances := countHourlyRows(conn,
		"SELECT CAST(strftime('%H', start_time) AS INTEGER), COUNT(*) FROM identity_appearances WHERE identity_type = 'body' AND camera_id = ? AND date(start_time) = ? GROUP BY 1",
		cam.ID, date)
	addUnknownHourlyCounts(hourlyBodyAppearances, unknownBodies)

	eventTypeCounts := map[string]int{}
	var dangerEvents []eventEntry
	eventRows, err := conn.Query(
		`SELECT event_type, COUNT(*),
		        GROUP_CONCAT(COALESCE(substr(start_time, 12, 8), '') || '~' || COALESCE(substr(end_time, 12, 8), ''), '|')
		 FROM events
		 WHERE camera_id = ? AND date(start_time) = ?
		 GROUP BY event_type
		 ORDER BY COUNT(*) DESC, event_type ASC`, cam.ID, date)
	if err == nil {
		defer eventRows.Close()
		for eventRows.Next() {
			var entry eventEntry
			var timeRanges string
			if err := eventRows.Scan(&entry.EventType, &entry.Count, &timeRanges); err != nil {
				continue
			}
			entry.TimeRanges = splitTimeRanges(timeRanges)
			eventTypeCounts[entry.EventType] = entry.Count
			dangerEvents = append(dangerEvents, entry)
		}
	}
	hourlyEvents := countHourlyRows(conn,
		"SELECT CAST(strftime('%H', start_time) AS INTEGER), COUNT(*) FROM events WHERE camera_id = ? AND date(start_time) = ? GROUP BY 1",
		cam.ID, date)

	// If no data and no videos for this camera/date, skip summary generation.
	if detCount == 0 && evtCount == 0 && len(persons) == 0 && bodyAppearanceCount == 0 && videoCount == 0 {
		return nil, nil
	}

	content := summaryContent{
		Status:                "ready",
		StatusMessage:         "已生成真实摘要",
		Persons:               persons,
		Bodies:                bodies,
		DangerEvents:          dangerEvents,
		FaceAppearanceCount:   faceAppearanceCount,
		BodyAppearanceCount:   bodyAppearanceCount,
		EventCount:            evtCount,
		EventTypeCounts:       eventTypeCounts,
		ActivityCount:         activityCount,
		HourlyFaceAppearances: hourlyFaceAppearances,
		HourlyBodyAppearances: hourlyBodyAppearances,
		HourlyEvents:          hourlyEvents,
		HourlyActivity:        hourlyActivity,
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
		Date:     date,
		CameraID: &camID,
		Content:  string(contentJSON),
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

func collectSummaryTimeRanges(items []db.SearchResult) []string {
	ranges := make([]string, 0, len(items))
	for _, item := range items {
		start := timePart(item.StartTime)
		end := timePart(item.EndTime)
		if start == "" && end == "" {
			continue
		}
		if end == "" {
			end = start
		}
		ranges = append(ranges, start+"~"+end)
	}
	return ranges
}

func addUnknownHourlyCounts(target []int, items []db.SearchResult) {
	for _, item := range items {
		if len(item.StartTime) < 13 {
			continue
		}
		t, err := time.Parse(time.RFC3339, item.StartTime)
		if err != nil {
			continue
		}
		hour := t.Hour()
		if hour >= 0 && hour < len(target) {
			target[hour]++
		}
	}
}

func timePart(value string) string {
	if len(value) >= 19 {
		return value[11:19]
	}
	if len(value) >= 8 {
		return value
	}
	return ""
}

func countActivitySegments(conn *sql.DB, cameraID int, date string) int {
	rows, err := conn.Query(
		`SELECT DISTINCT timestamp
		 FROM detections
		 WHERE camera_id = ? AND date(timestamp) = ?
		 ORDER BY timestamp ASC`,
		cameraID, date,
	)
	if err != nil {
		return 0
	}
	defer rows.Close()

	count := 0
	var lastSeen time.Time
	for rows.Next() {
		var rawTimestamp string
		if err := rows.Scan(&rawTimestamp); err != nil {
			continue
		}
		current, ok := parseDetectionTimestamp(rawTimestamp)
		if !ok {
			continue
		}
		if count == 0 || current.Sub(lastSeen) > activitySegmentGap {
			count++
		}
		lastSeen = current
	}
	return count
}

func countHourlyRows(conn *sql.DB, query string, args ...interface{}) []int {
	hours := make([]int, 24)
	rows, err := conn.Query(query, args...)
	if err != nil {
		return hours
	}
	defer rows.Close()
	for rows.Next() {
		var hour int
		var count int
		if err := rows.Scan(&hour, &count); err != nil {
			continue
		}
		if hour >= 0 && hour < len(hours) {
			hours[hour] = count
		}
	}
	return hours
}

func countHourlyActivitySegments(conn *sql.DB, cameraID int, date string) []int {
	hours := make([]int, 24)
	rows, err := conn.Query(
		`SELECT DISTINCT timestamp
		 FROM detections
		 WHERE camera_id = ? AND date(timestamp) = ?
		 ORDER BY timestamp ASC`,
		cameraID, date,
	)
	if err != nil {
		return hours
	}
	defer rows.Close()

	var lastSeen time.Time
	for rows.Next() {
		var rawTimestamp string
		if err := rows.Scan(&rawTimestamp); err != nil {
			continue
		}
		current, ok := parseDetectionTimestamp(rawTimestamp)
		if !ok {
			continue
		}
		if lastSeen.IsZero() || current.Sub(lastSeen) > activitySegmentGap {
			hour := current.Hour()
			if hour >= 0 && hour < len(hours) {
				hours[hour]++
			}
		}
		lastSeen = current
	}
	return hours
}

func parseDetectionTimestamp(raw string) (time.Time, bool) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, raw)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
