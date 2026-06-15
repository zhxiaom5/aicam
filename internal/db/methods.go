package db

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/aicam/internal/metrics"
)

func normalizeDateRange(dateFrom, dateTo string) (string, string) {
	if len(dateFrom) == len("2006-01-02") && !strings.Contains(dateFrom, "T") {
		dateFrom += "T00:00:00"
	}
	if len(dateTo) == len("2006-01-02") && !strings.Contains(dateTo, "T") {
		dateTo += "T23:59:59"
	}
	return dateFrom, dateTo
}

func (d *Database) GetCameras() ([]Camera, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	rows, err := d.conn.Query(`
		SELECT c.id, c.root_id, c.ss_camera_id, c.name, c.source_path, c.rtsp_url, c.enabled, c.config
		FROM cameras c
		WHERE (
			c.root_id = 0
			OR EXISTS (SELECT 1 FROM video_roots vr WHERE vr.id = c.root_id)
		)
		AND NOT (
			(c.root_id = 0 OR NOT EXISTS (SELECT 1 FROM video_roots vr WHERE vr.id = c.root_id))
			AND EXISTS (
				SELECT 1 FROM cameras newer
				JOIN video_roots vr2 ON vr2.id = newer.root_id
				WHERE newer.name = c.name
				  AND COALESCE(newer.source_path, '') = COALESCE(c.source_path, '')
			)
		)
		ORDER BY c.root_id, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cams []Camera
	for rows.Next() {
		var c Camera
		if err := rows.Scan(&c.ID, &c.RootID, &c.SSCameraID, &c.Name, &c.SourcePath, &c.RTSPURL, &c.Enabled, &c.Config); err != nil {
			return nil, err
		}
		cams = append(cams, c)
	}
	return cams, nil
}

func (d *Database) GetPersons(category string) ([]Person, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var rows *sql.Rows
	var err error
	if category == "" {
		rows, err = d.conn.Query("SELECT id, label, category, thumbnail_path, face_count, is_merged, created_at FROM persons ORDER BY face_count DESC")
	} else {
		rows, err = d.conn.Query("SELECT id, label, category, thumbnail_path, face_count, is_merged, created_at FROM persons WHERE category = ? ORDER BY face_count DESC", category)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var persons []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Label, &p.Category, &p.ThumbnailPath, &p.FaceCount, &p.IsMerged, &p.CreatedAt); err != nil {
			return nil, err
		}
		persons = append(persons, p)
	}
	return persons, nil
}

func (d *Database) GetBodies(category string) ([]BodyIdentity, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT b.id, b.label, b.category, COALESCE(b.thumbnail_path,''), COALESCE(b.appearance_count,0),
		b.linked_face_person_id, COALESCE(p.label,''), COALESCE(b.link_status,'unlinked'),
		COALESCE(b.is_merged,0), COALESCE(b.created_at,'')
		FROM body_identities b
		LEFT JOIN persons p ON p.id = b.linked_face_person_id
		WHERE COALESCE(b.is_merged, 0) = 0`
	args := []interface{}{}
	if category != "" {
		query += ` AND b.category = ?`
		args = append(args, category)
	}
	query += ` ORDER BY b.appearance_count DESC, b.id DESC`
	rows, err := d.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []BodyIdentity
	for rows.Next() {
		var item BodyIdentity
		if err := rows.Scan(&item.ID, &item.Label, &item.Category, &item.ThumbnailPath, &item.AppearanceCount,
			&item.LinkedFacePersonID, &item.LinkedFaceLabel, &item.LinkStatus, &item.IsMerged, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if items == nil {
		items = []BodyIdentity{}
	}
	return items, nil
}

func (d *Database) UpdatePerson(id int, label string, category string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE persons SET label = ?, category = ? WHERE id = ?", label, category, id)
	return err
}

func (d *Database) UpdateBody(id int, label string, category string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE body_identities SET label = ?, category = ? WHERE id = ?", label, category, id)
	return err
}

func (d *Database) MergePersons(ids []int, targetLabel string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(ids) < 2 {
		return nil
	}

	targetID := ids[0]
	if targetLabel != "" {
		if _, err := d.conn.Exec("UPDATE persons SET label = ? WHERE id = ?", targetLabel, targetID); err != nil {
			return err
		}
	}

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, id := range ids[1:] {
		if _, err := tx.Exec("UPDATE detections SET person_id = ? WHERE person_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE persons SET is_merged = 1 WHERE id = ?", id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE persons
		SET face_count = (SELECT COUNT(*) FROM detections WHERE person_id = ?)
		WHERE id = ?`, targetID, targetID); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) MergeBodies(ids []int, targetLabel string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(ids) < 2 {
		return nil
	}

	targetID := ids[0]
	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if targetLabel != "" {
		if _, err := tx.Exec("UPDATE body_identities SET label = ? WHERE id = ?", targetLabel, targetID); err != nil {
			return err
		}
	}

	for _, id := range ids[1:] {
		if _, err := tx.Exec("UPDATE detections SET body_identity_id = ? WHERE body_identity_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE body_identities SET is_merged = 1 WHERE id = ?", id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE body_identities
		SET appearance_count = (SELECT COUNT(*) FROM detections WHERE body_identity_id = ?)
		WHERE id = ?`, targetID, targetID); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) LinkBodyToFace(bodyID, personID int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE body_identities SET linked_face_person_id = ?, link_status = 'confirmed' WHERE id = ?", personID, bodyID)
	return err
}

func (d *Database) UnlinkBodyFromFace(bodyID int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE body_identities SET linked_face_person_id = NULL, link_status = 'unlinked' WHERE id = ?", bodyID)
	return err
}

func (d *Database) GetEvents(eventType, severity string, cameraID int, dateFrom, dateTo string, reviewed *bool) ([]EventResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)
	var reviewedValue interface{}
	if reviewed != nil {
		reviewedValue = *reviewed
	}
	type rawEventRow struct {
		item         EventResult
		personIDs    string
		detectionIDs string
		snapshotPath string
	}
	rawRows := make([]rawEventRow, 0)

	rows, err := d.conn.Query(`
		SELECT e.id, e.camera_id, c.name, e.event_type, e.severity, COALESCE(e.start_time, ''), COALESCE(e.end_time, ''),
		       COALESCE(e.person_ids, '[]'), COALESCE(e.detection_ids, '[]'), COALESCE(e.confidence, 0), COALESCE(e.snapshot_path, ''), COALESCE(e.reviewed, 0)
		FROM events e
		JOIN cameras c ON e.camera_id = c.id
		WHERE (? = '' OR e.event_type = ?)
		  AND (? = '' OR e.severity = ?)
		  AND (? = 0 OR e.camera_id = ?)
		  AND (? = '' OR e.start_time >= ?)
		  AND (? = '' OR e.start_time <= ?)
		  AND (? IS NULL OR e.reviewed = ?)
		ORDER BY e.start_time DESC LIMIT 100
	`,
		eventType, eventType,
		severity, severity,
		cameraID, cameraID,
		dateFrom, dateFrom,
		dateTo, dateTo,
		reviewedValue, reviewedValue,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var raw rawEventRow
		if err := rows.Scan(&raw.item.ID, &raw.item.CameraID, &raw.item.CameraName, &raw.item.EventType, &raw.item.Severity,
			&raw.item.StartTime, &raw.item.EndTime, &raw.personIDs, &raw.detectionIDs, &raw.item.Confidence, &raw.snapshotPath, &raw.item.Reviewed); err != nil {
			return nil, err
		}
		rawRows = append(rawRows, raw)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	evts := make([]EventResult, 0, len(rawRows))
	for _, raw := range rawRows {
		item := raw.item
		item.PersonLabels = d.resolvePersonLabels(raw.personIDs)
		item.SnapshotURL = raw.snapshotPath
		item.VideoFileID, item.FileName, item.FrameOffsetSec, item.StartOffsetSec, item.EndOffsetSec = d.resolveEventVideoContext(item.CameraID, item.StartTime, item.EndTime)
		if item.SnapshotURL == "" {
			item.SnapshotURL = d.resolveEventSnapshotFallback(raw.detectionIDs, item.CameraID, item.StartTime, item.EndTime)
		}
		if item.EndTime == "" {
			item.EndTime = item.StartTime
		}
		evts = append(evts, item)
	}
	return evts, nil
}

func (d *Database) resolvePersonLabels(personIDs string) []string {
	ids := parseJSONIntArray(personIDs)
	if len(ids) == 0 {
		return []string{}
	}
	labels := make([]string, 0, len(ids))
	for _, id := range ids {
		var label string
		if err := d.conn.QueryRow("SELECT COALESCE(label, '') FROM persons WHERE id = ?", id).Scan(&label); err == nil && label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

func (d *Database) resolveEventSnapshotFallback(detectionIDs string, cameraID int, startTime, endTime string) string {
	ids := parseJSONIntArray(detectionIDs)
	for _, id := range ids {
		var thumb string
		if err := d.conn.QueryRow("SELECT COALESCE(thumbnail_path, '') FROM detections WHERE id = ?", id).Scan(&thumb); err == nil && thumb != "" {
			return thumb
		}
	}

	windowEnd := endTime
	if windowEnd == "" {
		windowEnd = startTime
	}
	var thumb string
	err := d.conn.QueryRow(`
		SELECT COALESCE(thumbnail_path, '')
		FROM detections
		WHERE camera_id = ?
		  AND timestamp >= ?
		  AND timestamp <= ?
		  AND COALESCE(thumbnail_path, '') <> ''
		ORDER BY CASE detection_type WHEN 'face' THEN 0 WHEN 'person' THEN 1 ELSE 2 END, confidence DESC
		LIMIT 1`,
		cameraID, startTime, windowEnd).Scan(&thumb)
	if err == nil && thumb != "" {
		return thumb
	}
	return ""
}

func (d *Database) resolveEventVideoContext(cameraID int, startTime, endTime string) (int, string, float64, float64, float64) {
	windowEnd := endTime
	if windowEnd == "" {
		windowEnd = startTime
	}

	var (
		videoFileID    int
		fileName       string
		videoStartTime string
	)
	err := d.conn.QueryRow(`
		SELECT id, COALESCE(file_name, ''), COALESCE(start_time, '')
		FROM video_files
		WHERE camera_id = ?
		  AND unixepoch(COALESCE(start_time, '')) <= unixepoch(?)
		  AND unixepoch(COALESCE(
		        NULLIF(end_time, ''),
		        datetime(start_time, '+' || CAST(COALESCE(duration_sec, 0) AS INTEGER) || ' seconds')
		      )) >= unixepoch(?)
		ORDER BY start_time DESC
		LIMIT 1`,
		cameraID, startTime, startTime).Scan(&videoFileID, &fileName, &videoStartTime)
	if err != nil {
		err = d.conn.QueryRow(`
			SELECT id, COALESCE(file_name, ''), COALESCE(start_time, '')
			FROM video_files
			WHERE camera_id = ?
			  AND unixepoch(COALESCE(start_time, '')) <= unixepoch(?)
			ORDER BY start_time DESC
			LIMIT 1`,
			cameraID, startTime).Scan(&videoFileID, &fileName, &videoStartTime)
		if err != nil {
			return 0, "", 0, 0, 0
		}
	}
	frameOffsetSec := diffSeconds(videoStartTime, startTime)
	startOffsetSec := frameOffsetSec
	endOffsetSec := diffSeconds(videoStartTime, windowEnd)
	if endOffsetSec < startOffsetSec {
		endOffsetSec = startOffsetSec
	}
	return videoFileID, fileName, frameOffsetSec, startOffsetSec, endOffsetSec
}

func diffSeconds(startTime, endTime string) float64 {
	if startTime == "" || endTime == "" {
		return 0
	}
	start, err := parseEventTime(startTime)
	if err != nil {
		return 0
	}
	end, err := parseEventTime(endTime)
	if err != nil {
		return 0
	}
	seconds := end.Sub(start).Seconds()
	if seconds < 0 {
		return 0
	}
	return seconds
}

func parseEventTime(value string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, value); err == nil {
			return ts, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported time format: %s", value)
}

func parseJSONIntArray(raw string) []int {
	if strings.TrimSpace(raw) == "" {
		return []int{}
	}
	var ints []int
	if err := json.Unmarshal([]byte(raw), &ints); err == nil {
		return ints
	}
	var numbers []float64
	if err := json.Unmarshal([]byte(raw), &numbers); err == nil {
		ints = make([]int, 0, len(numbers))
		for _, value := range numbers {
			ints = append(ints, int(value))
		}
		return ints
	}
	return []int{}
}

func (d *Database) GetSystemStatus() *SystemStatus {
	metricSnapshot := metrics.Capture()

	d.mu.RLock()
	defer d.mu.RUnlock()

	var totalVideos, completedTasks, totalPersons, totalPoses, totalFaces, totalFaceAppearances, totalBodies, totalBodyAppearances, totalBodyIDs, linkedBodyIDs, totalEvents, queueLength, camerasTotal, camerasAnalyzing int
	d.conn.QueryRow("SELECT COUNT(*) FROM video_files").Scan(&totalVideos)
	d.conn.QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'done'").Scan(&completedTasks)
	d.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type = 'person'").Scan(&totalPersons)
	d.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type = 'pose'").Scan(&totalPoses)
	d.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type = 'face'").Scan(&totalFaces)
	d.conn.QueryRow("SELECT COUNT(*) FROM detections WHERE detection_type = 'person' AND body_identity_id IS NOT NULL").Scan(&totalBodies)
	d.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'face'").Scan(&totalFaceAppearances)
	d.conn.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'body'").Scan(&totalBodyAppearances)
	d.conn.QueryRow("SELECT COUNT(*) FROM body_identities WHERE is_merged = 0").Scan(&totalBodyIDs)
	d.conn.QueryRow("SELECT COUNT(*) FROM body_identities WHERE linked_face_person_id IS NOT NULL AND COALESCE(link_status, 'unlinked') = 'confirmed' AND is_merged = 0").Scan(&linkedBodyIDs)
	d.conn.QueryRow("SELECT COUNT(*) FROM events").Scan(&totalEvents)
	d.conn.QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'pending'").Scan(&queueLength)
	d.conn.QueryRow("SELECT COUNT(*) FROM cameras WHERE enabled = 1").Scan(&camerasTotal)
	d.conn.QueryRow("SELECT COUNT(*) FROM analysis_tasks WHERE status = 'processing'").Scan(&camerasAnalyzing)

	uptime := time.Since(d.startedAt).Round(time.Second).String()

	return &SystemStatus{
		CPUUtilization:        metricSnapshot.CPUUtilization,
		GPUUtilization:        metricSnapshot.GPUUtilization,
		GPUMemoryUsed:         metricSnapshot.GPUMemoryUsed,
		GPUMemoryTotal:        metricSnapshot.GPUMemoryTotal,
		GPUStatsAvailable:     metricSnapshot.GPUStatsAvailable,
		GPUStatsNote:          metricSnapshot.GPUStatsNote,
		QueueLength:           queueLength,
		CamerasTotal:          camerasTotal,
		CamerasAnalyzing:      camerasAnalyzing,
		TotalVideosIndexed:    totalVideos,
		CompletedTasks:        completedTasks,
		TotalPersonDetections: totalPersons,
		TotalPoseDetections:   totalPoses,
		TotalFacesDetected:    totalFaces,
		TotalFaceAppearances:  totalFaceAppearances,
		TotalBodyDetections:   totalBodies,
		TotalBodyAppearances:  totalBodyAppearances,
		TotalBodyIdentities:   totalBodyIDs,
		LinkedBodyIdentities:  linkedBodyIDs,
		TotalEvents:           totalEvents,
		DBSize:                "0 MB",
		StorageUsed:           "0 GB",
		StorageTotal:          "10 GB",
		LastError:             nil,
		Uptime:                uptime,
		StartTime:             d.startedAt,
	}
}

func (d *Database) UpdateEventReviewed(id int, reviewed bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE events SET reviewed = ? WHERE id = ?", reviewed, id)
	return err
}

func (d *Database) SearchFaces(personID, cameraID int, dateFrom, dateTo string, page, pageSize int) ([]SearchResult, int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)

	if pageSize < 1 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	if offset < 0 {
		offset = 0
	}

	if personID > 0 {
		countSQL := `SELECT COUNT(*) FROM identity_appearances ia
			WHERE ia.identity_type = 'face'
				AND ia.person_id = ?
				AND (? = 0 OR ia.camera_id = ?)
				AND (? = '' OR ia.start_time >= ?)
				AND (? = '' OR ia.start_time <= ?)`
		var total int
		d.conn.QueryRow(countSQL, personID, cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo).Scan(&total)

		dataSQL := `SELECT ia.id, ia.id, vf.id, c.name, COALESCE(ia.start_time,''), COALESCE(ia.end_time,''),
				vf.file_path, vf.file_name, COALESCE(ia.start_offset_sec,0), COALESCE(ia.end_offset_sec,0),
				COALESCE(ia.duration_sec,0), COALESCE(ia.detection_count,0), COALESCE(ia.confidence,0),
				COALESCE(ia.thumbnail_path,''), COALESCE(p.label,''), COALESCE(vf.status,'')
			FROM identity_appearances ia
			JOIN cameras c ON ia.camera_id = c.id
			JOIN video_files vf ON ia.video_file_id = vf.id
			LEFT JOIN persons p ON ia.person_id = p.id
			WHERE ia.identity_type = 'face'
				AND ia.person_id = ?
				AND (? = 0 OR ia.camera_id = ?)
				AND (? = '' OR ia.start_time >= ?)
				AND (? = '' OR ia.start_time <= ?)
			ORDER BY ia.start_time DESC, ia.confidence DESC
			LIMIT ? OFFSET ?`

		rows, err := d.conn.Query(dataSQL, personID, cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo, pageSize, offset)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()

		var results []SearchResult
		for rows.Next() {
			var r SearchResult
			if err := rows.Scan(&r.ID, &r.AppearanceID, &r.VideoFileID, &r.CameraName, &r.StartTime, &r.EndTime,
				&r.VideoFile, &r.FileName, &r.StartOffsetSec, &r.EndOffsetSec, &r.DurationSec, &r.DetectionCount,
				&r.Confidence, &r.ThumbnailURL, &r.PersonLabel, &r.Status); err != nil {
				return nil, 0, err
			}
			r.Timestamp = r.StartTime
			r.FrameOffsetSec = r.StartOffsetSec
			r.IdentityLabel = r.PersonLabel
			r.IdentityType = "face"
			results = append(results, r)
		}
		return results, total, nil
	}

	countSQL := `SELECT COUNT(*) FROM identity_appearances ia
		WHERE ia.identity_type = 'face'
			AND (? = 0 OR ia.camera_id = ?)
			AND (? = '' OR ia.start_time >= ?)
			AND (? = '' OR ia.start_time <= ?)`
	var total int
	d.conn.QueryRow(countSQL, cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo).Scan(&total)

	dataSQL := `SELECT ia.id, ia.id, vf.id, c.name, COALESCE(ia.start_time,''), COALESCE(ia.end_time,''),
			vf.file_path, vf.file_name, COALESCE(ia.start_offset_sec,0), COALESCE(ia.end_offset_sec,0),
			COALESCE(ia.duration_sec,0), COALESCE(ia.detection_count,0), COALESCE(ia.confidence,0),
			COALESCE(ia.thumbnail_path,''), COALESCE(p.label,''), COALESCE(vf.status,'')
		FROM identity_appearances ia
		JOIN cameras c ON ia.camera_id = c.id
		JOIN video_files vf ON ia.video_file_id = vf.id
		LEFT JOIN persons p ON ia.person_id = p.id
		WHERE ia.identity_type = 'face'
			AND (? = 0 OR ia.camera_id = ?)
			AND (? = '' OR ia.start_time >= ?)
			AND (? = '' OR ia.start_time <= ?)
		ORDER BY ia.start_time DESC, ia.confidence DESC
		LIMIT ? OFFSET ?`

	rows, err := d.conn.Query(dataSQL, cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(&r.ID, &r.AppearanceID, &r.VideoFileID, &r.CameraName, &r.StartTime, &r.EndTime,
			&r.VideoFile, &r.FileName, &r.StartOffsetSec, &r.EndOffsetSec, &r.DurationSec, &r.DetectionCount,
			&r.Confidence, &r.ThumbnailURL, &r.PersonLabel, &r.Status); err != nil {
			return nil, 0, err
		}
		r.Timestamp = r.StartTime
		r.FrameOffsetSec = r.StartOffsetSec
		r.IdentityLabel = r.PersonLabel
		r.IdentityType = "face"
		results = append(results, r)
	}
	return results, total, nil
}

func (d *Database) SearchBodies(bodyID, linkedPersonID, cameraID int, dateFrom, dateTo string, page, pageSize int) ([]SearchResult, int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)

	if pageSize < 1 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	if offset < 0 {
		offset = 0
	}

	countSQL := `SELECT COUNT(*)
		FROM identity_appearances ia
		LEFT JOIN body_identities b ON ia.body_identity_id = b.id
		WHERE ia.identity_type = 'body'
		  AND ia.body_identity_id IS NOT NULL
		  AND (? = 0 OR ia.body_identity_id = ?)
		  AND (? = 0 OR ia.camera_id = ?)
		  AND (? = 0 OR b.linked_face_person_id = ?)
		  AND (? = '' OR ia.start_time >= ?)
		  AND (? = '' OR ia.start_time <= ?)`
	var total int
	if err := d.conn.QueryRow(countSQL,
		bodyID, bodyID,
		cameraID, cameraID,
		linkedPersonID, linkedPersonID,
		dateFrom, dateFrom,
		dateTo, dateTo).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataSQL := `SELECT ia.id, ia.id, vf.id, COALESCE(c.name,''), COALESCE(ia.start_time,''), COALESCE(ia.end_time,''),
			COALESCE(vf.file_path,''), COALESCE(vf.file_name,''), COALESCE(ia.start_offset_sec,0), COALESCE(ia.end_offset_sec,0),
			COALESCE(ia.duration_sec,0), COALESCE(ia.detection_count,0), COALESCE(ia.confidence,0), COALESCE(ia.thumbnail_path,''),
			COALESCE(b.label,''), COALESCE(vf.status,''), b.linked_face_person_id, COALESCE(p.label,'')
		FROM identity_appearances ia
		JOIN video_files vf ON ia.video_file_id = vf.id
		LEFT JOIN cameras c ON ia.camera_id = c.id
		LEFT JOIN body_identities b ON ia.body_identity_id = b.id
		LEFT JOIN persons p ON b.linked_face_person_id = p.id
		WHERE ia.identity_type = 'body'
		  AND ia.body_identity_id IS NOT NULL
		  AND (? = 0 OR ia.body_identity_id = ?)
		  AND (? = 0 OR ia.camera_id = ?)
		  AND (? = 0 OR b.linked_face_person_id = ?)
		  AND (? = '' OR ia.start_time >= ?)
		  AND (? = '' OR ia.start_time <= ?)
		ORDER BY ia.start_time DESC, ia.confidence DESC
		LIMIT ? OFFSET ?`
	rows, err := d.conn.Query(dataSQL,
		bodyID, bodyID,
		cameraID, cameraID,
		linkedPersonID, linkedPersonID,
		dateFrom, dateFrom,
		dateTo, dateTo,
		pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	results := []SearchResult{}
	for rows.Next() {
		var item SearchResult
		if err := rows.Scan(&item.ID, &item.AppearanceID, &item.VideoFileID, &item.CameraName, &item.StartTime, &item.EndTime,
			&item.VideoFile, &item.FileName, &item.StartOffsetSec, &item.EndOffsetSec, &item.DurationSec, &item.DetectionCount,
			&item.Confidence, &item.ThumbnailURL, &item.IdentityLabel, &item.Status,
			&item.LinkedFacePersonID, &item.LinkedFaceLabel); err != nil {
			return nil, 0, err
		}
		item.Timestamp = item.StartTime
		item.FrameOffsetSec = item.StartOffsetSec
		item.IdentityType = "body"
		item.PersonLabel = item.LinkedFaceLabel
		results = append(results, item)
	}
	return results, total, nil
}

func (d *Database) GetAnalysisTasks(cameraID int, status string, limit int) ([]AnalysisTaskResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if limit <= 0 {
		limit = 50
	}

	rows, err := d.conn.Query(`
		SELECT t.id, t.video_file_id, vf.camera_id, COALESCE(c.name, ''), COALESCE(vf.file_path, ''),
		       COALESCE(vf.file_name, ''), COALESCE(t.task_type, ''), COALESCE(t.status, ''),
		       COALESCE(t.priority, 0), COALESCE(t.retry_count, 0), COALESCE(t.error_message, ''),
		       COALESCE(t.created_at, ''), COALESCE(t.started_at, ''), COALESCE(t.completed_at, '')
		FROM analysis_tasks t
		LEFT JOIN video_files vf ON t.video_file_id = vf.id
		LEFT JOIN cameras c ON vf.camera_id = c.id
		WHERE (? = 0 OR vf.camera_id = ?)
		  AND (? = '' OR t.status = ?)
		ORDER BY t.id DESC
		LIMIT ?`,
		cameraID, cameraID, status, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []AnalysisTaskResult{}
	for rows.Next() {
		var item AnalysisTaskResult
		if err := rows.Scan(
			&item.ID, &item.VideoFileID, &item.CameraID, &item.CameraName, &item.FilePath,
			&item.FileName, &item.TaskType, &item.Status, &item.Priority, &item.RetryCount,
			&item.ErrorMessage, &item.CreatedAt, &item.StartedAt, &item.CompletedAt,
		); err != nil {
			return nil, err
		}
		results = append(results, item)
	}
	return results, nil
}

func (d *Database) SearchPersons(cameraID int, dateFrom, dateTo, category string) ([]PersonResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)

	sql := `SELECT p.id, p.label, p.category, COUNT(*) as appearances,
		COALESCE(MIN(ia.start_time), ''), COALESCE(MAX(ia.end_time), ''), COALESCE(p.thumbnail_path, '')
		FROM identity_appearances ia
		JOIN persons p ON ia.person_id = p.id
		WHERE ia.identity_type = 'face'
			AND (? = 0 OR ia.camera_id = ?)
			AND (? = '' OR ia.start_time >= ?)
			AND (? = '' OR ia.start_time <= ?)
			AND (? = '' OR p.category = ?)
		GROUP BY p.id
		ORDER BY appearances DESC`

	rows, err := d.conn.Query(sql,
		cameraID, cameraID,
		dateFrom, dateFrom,
		dateTo, dateTo,
		category, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []PersonResult
	for rows.Next() {
		var r PersonResult
		if err := rows.Scan(&r.PersonID, &r.Label, &r.Category, &r.Appearances, &r.FirstSeen, &r.LastSeen, &r.ThumbnailURL); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	if results == nil {
		results = []PersonResult{}
	}
	return results, nil
}

// ---- Scanner DB methods ----

// FindOrCreateCamera looks up a camera by name and root, or inserts a new one.
func (d *Database) FindOrCreateCamera(rootID int, name, sourcePath string) (*Camera, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	var c Camera
	err := d.conn.QueryRow("SELECT id, root_id, ss_camera_id, name, source_path, rtsp_url, enabled, config FROM cameras WHERE root_id = ? AND name = ?", rootID, name).
		Scan(&c.ID, &c.RootID, &c.SSCameraID, &c.Name, &c.SourcePath, &c.RTSPURL, &c.Enabled, &c.Config)
	if err == nil {
		if c.SourcePath != sourcePath {
			_, _ = d.conn.Exec("UPDATE cameras SET source_path = ? WHERE id = ?", sourcePath, c.ID)
			c.SourcePath = sourcePath
		}
		return &c, nil
	}

	// Reuse a legacy root_id=0 row before creating a duplicate.
	if rootID > 0 {
		legacyErr := d.conn.QueryRow("SELECT id, root_id, ss_camera_id, name, source_path, rtsp_url, enabled, config FROM cameras WHERE root_id = 0 AND name = ? ORDER BY id LIMIT 1", name).
			Scan(&c.ID, &c.RootID, &c.SSCameraID, &c.Name, &c.SourcePath, &c.RTSPURL, &c.Enabled, &c.Config)
		if legacyErr == nil {
			if _, err := d.conn.Exec("UPDATE cameras SET root_id = ?, source_path = ? WHERE id = ?", rootID, sourcePath, c.ID); err != nil {
				return nil, err
			}
			c.RootID = rootID
			c.SourcePath = sourcePath
			return &c, nil
		}
	}

	// Insert new camera
	res, err := d.conn.Exec("INSERT INTO cameras (root_id, name, source_path, ss_camera_id, enabled, config) VALUES (?, ?, ?, 0, 1, '{}')", rootID, name, sourcePath)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Camera{ID: int(id), RootID: rootID, Name: name, SourcePath: sourcePath, Enabled: true, Config: "{}"}, nil
}

// FindVideoFileByPath returns a video file by its absolute path.
func (d *Database) FindVideoFileByPath(path string) (*VideoFile, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var vf VideoFile
	err := d.conn.QueryRow(`
		SELECT id, root_id, camera_id, file_path, file_name, COALESCE(start_time,''), COALESCE(end_time,''),
		       COALESCE(duration_sec,0), file_size, status, analyzed_frames,
		       total_frames_estimate, COALESCE(last_analyzed_offset,0), COALESCE(created_at,'')
		FROM video_files WHERE file_path = ?`, path).
		Scan(&vf.ID, &vf.RootID, &vf.CameraID, &vf.FilePath, &vf.FileName, &vf.StartTime,
			&vf.EndTime, &vf.DurationSec, &vf.FileSize, &vf.Status,
			&vf.AnalyzedFrames, &vf.TotalFramesEstimate, &vf.LastAnalyzedOffset, &vf.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &vf, nil
}

// InsertVideoFile inserts a new video file record.
func (d *Database) InsertVideoFile(vf *VideoFile) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.conn.Exec(`
		INSERT INTO video_files (root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		vf.RootID, vf.CameraID, vf.FilePath, vf.FileName, vf.StartTime, vf.DurationSec, vf.FileSize, vf.Status)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	vf.ID = int(id)
	return nil
}

// UpdateVideoFileStatus updates the status of a video file.
func (d *Database) UpdateVideoFileStatus(id int, status string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE video_files SET status = ? WHERE id = ?", status, id)
	return err
}

// GetAnalysisTasksByStatus returns analysis tasks with the given status.
func (d *Database) GetAnalysisTasksByStatus(status string) ([]struct {
	ID          int
	VideoFileID int
	TaskType    string
	Status      string
	CreatedAt   string
}, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	rows, err := d.conn.Query("SELECT id, video_file_id, task_type, status, created_at FROM analysis_tasks WHERE status = ? ORDER BY priority, created_at", status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []struct {
		ID          int
		VideoFileID int
		TaskType    string
		Status      string
		CreatedAt   string
	}
	for rows.Next() {
		var t struct {
			ID          int
			VideoFileID int
			TaskType    string
			Status      string
			CreatedAt   string
		}
		if err := rows.Scan(&t.ID, &t.VideoFileID, &t.TaskType, &t.Status, &t.CreatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// ResetInterruptedAnalysisTasks requeues tasks left in processing state and clears partial detections.
func (d *Database) ResetInterruptedAnalysisTasks() (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	rows, err := d.conn.Query("SELECT id, video_file_id FROM analysis_tasks WHERE status = 'processing'")
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type taskRow struct {
		id          int
		videoFileID int
	}
	var tasks []taskRow
	for rows.Next() {
		var task taskRow
		if err := rows.Scan(&task.id, &task.videoFileID); err != nil {
			return 0, err
		}
		tasks = append(tasks, task)
	}
	if len(tasks) == 0 {
		return 0, nil
	}

	tx, err := d.conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	for _, task := range tasks {
		if _, err := tx.Exec("DELETE FROM detections WHERE video_file_id = ?", task.videoFileID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec("DELETE FROM identity_appearances WHERE video_file_id = ?", task.videoFileID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec("UPDATE video_files SET status = 'pending', last_analyzed_offset = 0 WHERE id = ?", task.videoFileID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`UPDATE analysis_tasks
			SET status = 'pending', error_message = '', started_at = NULL, completed_at = NULL
			WHERE id = ?`, task.id); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(tasks), nil
}

// InsertAnalysisTask creates a new analysis task.
func (d *Database) InsertAnalysisTask(videoFileID int, taskType string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("INSERT INTO analysis_tasks (video_file_id, task_type, status) VALUES (?, ?, 'pending')",
		videoFileID, taskType)
	return err
}

// EnsureAnalysisTask creates a pending analysis task only when the video file
// does not already have a pending or processing task.
func (d *Database) EnsureAnalysisTask(videoFileID int, taskType string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	var count int
	if err := d.conn.QueryRow(
		"SELECT COUNT(*) FROM analysis_tasks WHERE video_file_id = ? AND status IN ('pending', 'processing')",
		videoFileID,
	).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	if _, err := d.conn.Exec(
		"INSERT INTO analysis_tasks (video_file_id, task_type, status) VALUES (?, ?, 'pending')",
		videoFileID, taskType,
	); err != nil {
		return false, err
	}
	return true, nil
}

// ReassignCameraReferences remaps legacy camera/root references to the current camera.
func (d *Database) ReassignCameraReferences(oldCameraID, newCameraID, newRootID int) error {
	if oldCameraID == 0 || oldCameraID == newCameraID {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE video_files SET camera_id = ?, root_id = ? WHERE camera_id = ?", newCameraID, newRootID, oldCameraID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE detections SET camera_id = ? WHERE camera_id = ?", newCameraID, oldCameraID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE identity_appearances SET camera_id = ? WHERE camera_id = ?", newCameraID, oldCameraID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE events SET camera_id = ? WHERE camera_id = ?", newCameraID, oldCameraID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE summaries SET camera_id = ? WHERE camera_id = ?", newCameraID, oldCameraID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- Analyzer DB methods ----

// InsertDetection adds a single detection record.
func (d *Database) InsertDetection(det *Detection) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	timestampExpr := "datetime('now')"
	args := []interface{}{
		det.VideoFileID,
		det.CameraID,
		det.FrameOffsetSec,
		det.DetectionType,
		det.BBox,
		det.Confidence,
		det.PersonID,
		det.FaceEmbedding,
		det.BodyIdentityID,
		det.BodyEmbedding,
		det.BodyMatchConfidence,
		det.PoseKeypoints,
		det.ThumbnailPath,
	}
	if det.Timestamp != "" {
		timestampExpr = "?"
		args = []interface{}{
			det.VideoFileID,
			det.CameraID,
			det.Timestamp,
			det.FrameOffsetSec,
			det.DetectionType,
			det.BBox,
			det.Confidence,
			det.PersonID,
			det.FaceEmbedding,
			det.BodyIdentityID,
			det.BodyEmbedding,
			det.BodyMatchConfidence,
			det.PoseKeypoints,
			det.ThumbnailPath,
		}
	}

	_, err := d.conn.Exec(`
		INSERT INTO detections (video_file_id, camera_id, timestamp, frame_offset_sec,
		                        detection_type, bbox, confidence, person_id, face_embedding, body_identity_id, body_embedding, body_match_confidence, pose_keypoints, thumbnail_path)
		VALUES (?, ?, `+timestampExpr+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	return err
}

type faceClusterDetection struct {
	ID            int
	CameraID      int
	Timestamp     string
	FrameOffset   float64
	Confidence    float64
	ThumbnailPath string
	Embedding     []float32
}

func DefaultFaceClusterSettings() FaceClusterSettings {
	return FaceClusterSettings{
		ConfidenceThreshold:      0.65,
		MinClusterSamples:        5,
		ClusterDistanceThreshold: 0.42,
	}
}

func normalizeFaceClusterSettings(settings FaceClusterSettings) FaceClusterSettings {
	defaults := DefaultFaceClusterSettings()
	if settings.ConfidenceThreshold <= 0 {
		settings.ConfidenceThreshold = defaults.ConfidenceThreshold
	}
	if settings.MinClusterSamples <= 0 {
		settings.MinClusterSamples = defaults.MinClusterSamples
	}
	if settings.ClusterDistanceThreshold <= 0 {
		settings.ClusterDistanceThreshold = defaults.ClusterDistanceThreshold
	}
	return settings
}

func DefaultBodyClusterSettings() BodyClusterSettings {
	return BodyClusterSettings{
		ConfidenceThreshold:      0.45,
		MinClusterSamples:        4,
		ClusterDistanceThreshold: 0.28,
	}
}

func normalizeBodyClusterSettings(settings BodyClusterSettings) BodyClusterSettings {
	defaults := DefaultBodyClusterSettings()
	if settings.ConfidenceThreshold <= 0 {
		settings.ConfidenceThreshold = defaults.ConfidenceThreshold
	}
	if settings.MinClusterSamples <= 0 {
		settings.MinClusterSamples = defaults.MinClusterSamples
	}
	if settings.ClusterDistanceThreshold <= 0 {
		settings.ClusterDistanceThreshold = defaults.ClusterDistanceThreshold
	}
	return settings
}

// ReclusterFacesForVideo assigns face detections to identities after all frame
// embeddings for a video have been collected.
func (d *Database) ReclusterFacesForVideo(videoFileID int, settings FaceClusterSettings) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	settings = normalizeFaceClusterSettings(settings)
	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE detections SET person_id = NULL WHERE video_file_id = ? AND detection_type = 'face'", videoFileID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM identity_appearances WHERE video_file_id = ? AND identity_type = 'face'", videoFileID); err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT id, camera_id, COALESCE(timestamp,''), frame_offset_sec, confidence, COALESCE(thumbnail_path,''), face_embedding
		FROM detections
		WHERE video_file_id = ? AND detection_type = 'face' AND face_embedding IS NOT NULL AND confidence >= ?
		ORDER BY id`, videoFileID, settings.ConfidenceThreshold)
	if err != nil {
		return err
	}
	var detections []faceClusterDetection
	var embeddings [][]float32
	for rows.Next() {
		var det faceClusterDetection
		var blob []byte
		if err := rows.Scan(&det.ID, &det.CameraID, &det.Timestamp, &det.FrameOffset, &det.Confidence, &det.ThumbnailPath, &blob); err != nil {
			rows.Close()
			return err
		}
		det.Embedding = decodeEmbeddingBlob(blob)
		if len(det.Embedding) == 0 {
			continue
		}
		detections = append(detections, det)
		embeddings = append(embeddings, det.Embedding)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(detections) < settings.MinClusterSamples {
		if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoFileID, 10, true); err != nil {
			return err
		}
		if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
			return err
		}
		return tx.Commit()
	}

	clusters := dbscanEmbeddings(embeddings, settings.ClusterDistanceThreshold, settings.MinClusterSamples)
	for _, cluster := range clusters {
		if cluster.Label < 0 || len(cluster.PointIDs) < settings.MinClusterSamples {
			continue
		}
		representative := bestFaceClusterDetection(detections, cluster.PointIDs)
		clusterEmbedding := averageFaceEmbedding(detections, cluster.PointIDs)
		if len(clusterEmbedding) == 0 {
			clusterEmbedding = representative.Embedding
		}
		personID, err := d.matchOrCreateFacePersonTx(tx, clusterEmbedding, representative.ThumbnailPath, settings.ClusterDistanceThreshold)
		if err != nil {
			return err
		}
		for _, pointID := range cluster.PointIDs {
			if _, err := tx.Exec("UPDATE detections SET person_id = ? WHERE id = ?", personID, detections[pointID].ID); err != nil {
				return err
			}
		}
	}

	if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoFileID, 10, true); err != nil {
		return err
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type bodyClusterDetection struct {
	ID            int
	CameraID      int
	Timestamp     string
	FrameOffset   float64
	Confidence    float64
	ThumbnailPath string
	Embedding     []float32
}

// ReclusterBodiesForVideo assigns person detections with body embeddings to
// body identities after all frame embeddings for a video have been collected.
func (d *Database) ReclusterBodiesForVideo(videoFileID int, settings BodyClusterSettings) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	settings = normalizeBodyClusterSettings(settings)
	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE detections SET body_identity_id = NULL, body_match_confidence = 0 WHERE video_file_id = ? AND detection_type = ?", videoFileID, "person"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM identity_appearances WHERE video_file_id = ? AND identity_type = ?", videoFileID, "body"); err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT id, camera_id, COALESCE(timestamp,''), frame_offset_sec, confidence, COALESCE(thumbnail_path,''), body_embedding
		FROM detections
		WHERE video_file_id = ? AND detection_type = ? AND body_embedding IS NOT NULL AND confidence >= ?
		ORDER BY id`, videoFileID, "person", settings.ConfidenceThreshold)
	if err != nil {
		return err
	}
	var detections []bodyClusterDetection
	var embeddings [][]float32
	for rows.Next() {
		var det bodyClusterDetection
		var blob []byte
		if err := rows.Scan(&det.ID, &det.CameraID, &det.Timestamp, &det.FrameOffset, &det.Confidence, &det.ThumbnailPath, &blob); err != nil {
			rows.Close()
			return err
		}
		det.Embedding = decodeEmbeddingBlob(blob)
		if len(det.Embedding) == 0 {
			continue
		}
		detections = append(detections, det)
		embeddings = append(embeddings, det.Embedding)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(detections) < settings.MinClusterSamples {
		if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoFileID, 10, false); err != nil {
			return err
		}
		if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
			return err
		}
		return tx.Commit()
	}

	clusters := dbscanEmbeddings(embeddings, settings.ClusterDistanceThreshold, settings.MinClusterSamples)
	for _, cluster := range clusters {
		if cluster.Label < 0 || len(cluster.PointIDs) < settings.MinClusterSamples {
			continue
		}
		representative := bestBodyClusterDetection(detections, cluster.PointIDs)
		clusterEmbedding := averageBodyEmbedding(detections, cluster.PointIDs)
		if len(clusterEmbedding) == 0 {
			clusterEmbedding = representative.Embedding
		}
		bodyID, score, err := d.matchOrCreateBodyIdentityTx(tx, clusterEmbedding, representative.ThumbnailPath, settings.ClusterDistanceThreshold)
		if err != nil {
			return err
		}
		for _, pointID := range cluster.PointIDs {
			if _, err := tx.Exec("UPDATE detections SET body_identity_id = ?, body_match_confidence = ? WHERE id = ?", bodyID, score, detections[pointID].ID); err != nil {
				return err
			}
		}
	}

	if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoFileID, 10, false); err != nil {
		return err
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) matchOrCreateFacePersonTx(tx *sql.Tx, embedding []float32, thumbnailPath string, distanceThreshold float64) (int, error) {
	rows, err := tx.Query("SELECT id, face_embedding, COALESCE(thumbnail_path,'') FROM persons WHERE face_embedding IS NOT NULL AND is_merged = 0")
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	bestID := 0
	bestScore := 1.0 - distanceThreshold
	for rows.Next() {
		var id int
		var blob []byte
		var thumb string
		if err := rows.Scan(&id, &blob, &thumb); err != nil {
			return 0, err
		}
		score := cosineSimilarity(embedding, decodeEmbeddingBlob(blob))
		if score >= bestScore {
			bestScore = score
			bestID = id
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if bestID != 0 {
		if _, err := tx.Exec(`UPDATE persons
			SET thumbnail_path = CASE WHEN COALESCE(thumbnail_path,'') = '' AND ? <> '' THEN ? ELSE thumbnail_path END
			WHERE id = ?`, thumbnailPath, thumbnailPath, bestID); err != nil {
			return 0, err
		}
		return bestID, nil
	}

	label := fmt.Sprintf("face-%d", time.Now().UnixNano())
	res, err := tx.Exec("INSERT INTO persons (label, category, face_embedding, thumbnail_path, face_count) VALUES (?, 'unknown', ?, ?, 0)",
		label, encodeEmbeddingBlob(embedding), thumbnailPath)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

func bestFaceClusterDetection(detections []faceClusterDetection, pointIDs []int) faceClusterDetection {
	best := detections[pointIDs[0]]
	hasThumb := best.ThumbnailPath != ""
	for _, pointID := range pointIDs[1:] {
		item := detections[pointID]
		itemHasThumb := item.ThumbnailPath != ""
		if (itemHasThumb && !hasThumb) || (itemHasThumb == hasThumb && item.Confidence > best.Confidence) {
			best = item
			hasThumb = itemHasThumb
		}
	}
	return best
}

func bestBodyClusterDetection(detections []bodyClusterDetection, pointIDs []int) bodyClusterDetection {
	best := detections[pointIDs[0]]
	hasThumb := best.ThumbnailPath != ""
	for _, pointID := range pointIDs[1:] {
		item := detections[pointID]
		itemHasThumb := item.ThumbnailPath != ""
		if (itemHasThumb && !hasThumb) || (itemHasThumb == hasThumb && item.Confidence > best.Confidence) {
			best = item
			hasThumb = itemHasThumb
		}
	}
	return best
}

func averageFaceEmbedding(detections []faceClusterDetection, pointIDs []int) []float32 {
	if len(pointIDs) == 0 {
		return nil
	}
	dim := len(detections[pointIDs[0]].Embedding)
	if dim == 0 {
		return nil
	}
	avg := make([]float32, dim)
	for _, pointID := range pointIDs {
		emb := detections[pointID].Embedding
		if len(emb) != dim {
			continue
		}
		for i, v := range emb {
			avg[i] += v
		}
	}
	for i := range avg {
		avg[i] /= float32(len(pointIDs))
	}
	return avg
}

func averageBodyEmbedding(detections []bodyClusterDetection, pointIDs []int) []float32 {
	if len(pointIDs) == 0 {
		return nil
	}
	size := len(detections[pointIDs[0]].Embedding)
	avg := make([]float32, size)
	for _, pointID := range pointIDs {
		for i, value := range detections[pointID].Embedding {
			avg[i] += value
		}
	}
	for i := range avg {
		avg[i] /= float32(len(pointIDs))
	}
	return avg
}

type embeddingClusterResult struct {
	Label    int
	PointIDs []int
}

func dbscanEmbeddings(embeddings [][]float32, eps float64, minPoints int) []embeddingClusterResult {
	n := len(embeddings)
	if n == 0 {
		return nil
	}
	dist := make([][]float64, n)
	for i := 0; i < n; i++ {
		dist[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			dist[i][j] = 1 - cosineSimilarity(embeddings[i], embeddings[j])
		}
	}
	labels := make([]int, n)
	for i := range labels {
		labels[i] = -2
	}
	clusterID := 0
	for i := 0; i < n; i++ {
		if labels[i] != -2 {
			continue
		}
		neighbors := embeddingRegionQuery(dist, i, eps)
		if len(neighbors) < minPoints {
			labels[i] = -1
			continue
		}
		expandEmbeddingCluster(dist, labels, i, neighbors, clusterID, eps, minPoints)
		clusterID++
	}
	groups := make(map[int][]int)
	for i, label := range labels {
		groups[label] = append(groups[label], i)
	}
	results := make([]embeddingClusterResult, 0, len(groups))
	for label, ids := range groups {
		results = append(results, embeddingClusterResult{Label: label, PointIDs: ids})
	}
	return results
}

func embeddingRegionQuery(dist [][]float64, pointIdx int, eps float64) []int {
	neighbors := []int{}
	for j := 0; j < len(dist); j++ {
		if dist[pointIdx][j] <= eps {
			neighbors = append(neighbors, j)
		}
	}
	return neighbors
}

func expandEmbeddingCluster(dist [][]float64, labels []int, pointIdx int, neighbors []int, clusterID int, eps float64, minPoints int) {
	labels[pointIdx] = clusterID
	seeds := append([]int(nil), neighbors...)
	for len(seeds) > 0 {
		current := seeds[0]
		seeds = seeds[1:]
		if labels[current] == -2 {
			labels[current] = clusterID
			newNeighbors := embeddingRegionQuery(dist, current, eps)
			if len(newNeighbors) >= minPoints {
				seeds = append(seeds, newNeighbors...)
			}
		}
	}
}

type appearanceSourceDetection struct {
	ID            int
	IdentityID    int
	CameraID      int
	Timestamp     string
	FrameOffset   float64
	Confidence    float64
	ThumbnailPath string
}

type appearanceAccumulator struct {
	IdentityID       int
	VideoFileID      int
	CameraID         int
	StartTime        string
	EndTime          string
	StartOffset      float64
	EndOffset        float64
	DetectionCount   int
	BestDetectionID  int
	BestConfidence   float64
	BestThumbnail    string
	hasBestThumbnail bool
}

// RebuildAllIdentityAppearances rebuilds appearance aggregates from existing detections.
func (d *Database) RebuildAllIdentityAppearances(maxGapSec float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM identity_appearances"); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT DISTINCT video_file_id FROM detections
		WHERE (detection_type = 'face' AND person_id IS NOT NULL)
		   OR (detection_type = 'person' AND body_identity_id IS NOT NULL)`)
	if err != nil {
		return err
	}
	var videoIDs []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		videoIDs = append(videoIDs, id)
	}
	rows.Close()

	for _, videoID := range videoIDs {
		if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoID, maxGapSec, false); err != nil {
			return err
		}
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// RebuildIdentityAppearancesForVideo rebuilds face/body appearance aggregates for one video.
func (d *Database) RebuildIdentityAppearancesForVideo(videoFileID int, maxGapSec float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoFileID, maxGapSec, true); err != nil {
		return err
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) rebuildIdentityAppearancesForVideoTx(tx *sql.Tx, videoFileID int, maxGapSec float64, deleteExisting bool) error {
	if maxGapSec <= 0 {
		maxGapSec = 10
	}
	if deleteExisting {
		if _, err := tx.Exec("DELETE FROM identity_appearances WHERE video_file_id = ?", videoFileID); err != nil {
			return err
		}
	}
	if err := d.rebuildAppearanceTypeTx(tx, "face", videoFileID, maxGapSec, `SELECT id, person_id, camera_id, COALESCE(timestamp,''), frame_offset_sec, confidence, COALESCE(thumbnail_path,'')
		FROM detections
		WHERE video_file_id = ? AND detection_type = 'face' AND person_id IS NOT NULL
		ORDER BY person_id, frame_offset_sec, id`); err != nil {
		return err
	}
	return d.rebuildAppearanceTypeTx(tx, "body", videoFileID, maxGapSec, `SELECT id, body_identity_id, camera_id, COALESCE(timestamp,''), frame_offset_sec, confidence, COALESCE(thumbnail_path,'')
		FROM detections
		WHERE video_file_id = ? AND detection_type = 'person' AND body_identity_id IS NOT NULL
		ORDER BY body_identity_id, frame_offset_sec, id`)
}

func (d *Database) rebuildAppearanceTypeTx(tx *sql.Tx, identityType string, videoFileID int, maxGapSec float64, query string) error {
	rows, err := tx.Query(query, videoFileID)
	if err != nil {
		return err
	}
	defer rows.Close()

	var current *appearanceAccumulator
	flush := func() error {
		if current == nil {
			return nil
		}
		duration := current.EndOffset - current.StartOffset
		if duration < 1 {
			duration = 1
		}
		var personID, bodyID interface{}
		if identityType == "face" {
			personID = current.IdentityID
		} else {
			bodyID = current.IdentityID
		}
		_, err := tx.Exec(`INSERT INTO identity_appearances
			(identity_type, person_id, body_identity_id, video_file_id, camera_id, start_time, end_time,
			 start_offset_sec, end_offset_sec, duration_sec, detection_count, best_detection_id, confidence, thumbnail_path)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			identityType, personID, bodyID, current.VideoFileID, current.CameraID, current.StartTime, current.EndTime,
			current.StartOffset, current.EndOffset, duration, current.DetectionCount, current.BestDetectionID,
			current.BestConfidence, current.BestThumbnail)
		return err
	}

	for rows.Next() {
		var det appearanceSourceDetection
		if err := rows.Scan(&det.ID, &det.IdentityID, &det.CameraID, &det.Timestamp, &det.FrameOffset, &det.Confidence, &det.ThumbnailPath); err != nil {
			return err
		}
		if current == nil || det.IdentityID != current.IdentityID || det.FrameOffset-current.EndOffset > maxGapSec {
			if err := flush(); err != nil {
				return err
			}
			current = &appearanceAccumulator{
				IdentityID:       det.IdentityID,
				VideoFileID:      videoFileID,
				CameraID:         det.CameraID,
				StartTime:        det.Timestamp,
				EndTime:          det.Timestamp,
				StartOffset:      det.FrameOffset,
				EndOffset:        det.FrameOffset,
				DetectionCount:   1,
				BestDetectionID:  det.ID,
				BestConfidence:   det.Confidence,
				BestThumbnail:    det.ThumbnailPath,
				hasBestThumbnail: det.ThumbnailPath != "",
			}
			continue
		}
		current.EndTime = det.Timestamp
		current.EndOffset = det.FrameOffset
		current.DetectionCount++
		hasThumb := det.ThumbnailPath != ""
		if (hasThumb && !current.hasBestThumbnail) || (hasThumb == current.hasBestThumbnail && det.Confidence > current.BestConfidence) {
			current.BestDetectionID = det.ID
			current.BestConfidence = det.Confidence
			current.BestThumbnail = det.ThumbnailPath
			current.hasBestThumbnail = hasThumb
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return flush()
}

func (d *Database) refreshIdentityAppearanceCountsTx(tx *sql.Tx) error {
	if _, err := tx.Exec(`UPDATE persons
		SET face_count = (
			SELECT COUNT(*) FROM identity_appearances ia
			WHERE ia.identity_type = 'face' AND ia.person_id = persons.id
		)`); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE body_identities
		SET appearance_count = (
			SELECT COUNT(*) FROM identity_appearances ia
			WHERE ia.identity_type = 'body' AND ia.body_identity_id = body_identities.id
		)`)
	return err
}

// UpdateVideoFileProgress updates the last analyzed offset for resume support.
func (d *Database) UpdateVideoFileProgress(id int, offset float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE video_files SET last_analyzed_offset = ? WHERE id = ?", offset, id)
	return err
}

// GetVideoFileByID returns a single video file record.
func (d *Database) GetVideoFileByID(id int) (*VideoFile, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var vf VideoFile
	err := d.conn.QueryRow(`
		SELECT id, root_id, camera_id, file_path, file_name, COALESCE(start_time,''), COALESCE(end_time,''),
		       COALESCE(duration_sec,0), file_size, status, analyzed_frames,
		       total_frames_estimate, COALESCE(last_analyzed_offset,0), COALESCE(created_at,'')
		FROM video_files WHERE id = ?`, id).
		Scan(&vf.ID, &vf.RootID, &vf.CameraID, &vf.FilePath, &vf.FileName, &vf.StartTime,
			&vf.EndTime, &vf.DurationSec, &vf.FileSize, &vf.Status,
			&vf.AnalyzedFrames, &vf.TotalFramesEstimate, &vf.LastAnalyzedOffset, &vf.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &vf, nil
}

// UpdateAnalysisTaskStatus updates the status and error message of an analysis task.
func (d *Database) UpdateAnalysisTaskStatus(id int, status string, errMsg string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch status {
	case "processing":
		d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, started_at = COALESCE(started_at, datetime('now')), completed_at = NULL WHERE id = ?", status, errMsg, id)
	case "done", "error":
		d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, completed_at = datetime('now') WHERE id = ?", status, errMsg, id)
	default:
		d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, started_at = NULL, completed_at = NULL WHERE id = ?", status, errMsg, id)
	}
}

// InsertEvent stores a risk event.
func (d *Database) InsertEvent(event *Event) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if event.PersonIDs == "" {
		event.PersonIDs = "[]"
	}
	if event.DetectionIDs == "" {
		event.DetectionIDs = "[]"
	}
	_, err := d.conn.Exec(`
		INSERT INTO events (camera_id, event_type, severity, start_time, end_time, person_ids, detection_ids, confidence, snapshot_path, reviewed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.CameraID, event.EventType, event.Severity, event.StartTime, event.EndTime,
		event.PersonIDs, event.DetectionIDs, event.Confidence, event.SnapshotPath, event.Reviewed)
	return err
}

// ---- Summary DB methods ----

// InsertSummary stores a daily summary record.
func (d *Database) InsertSummary(s *DailySummary) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s.CameraID != nil {
		if _, err := d.conn.Exec("DELETE FROM summaries WHERE date = ? AND camera_id = ?", s.Date, *s.CameraID); err != nil {
			return err
		}
	} else {
		if _, err := d.conn.Exec("DELETE FROM summaries WHERE date = ? AND camera_id IS NULL", s.Date); err != nil {
			return err
		}
	}
	_, err := d.conn.Exec("INSERT INTO summaries (date, camera_id, content) VALUES (?, ?, ?)",
		s.Date, s.CameraID, s.Content)
	return err
}

// GetSummaries retrieves summaries for a given date, optionally filtered by camera.
func (d *Database) GetSummaries(date string, cameraID *int) ([]DailySummary, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var rows *sql.Rows
	var err error
	if cameraID != nil {
		rows, err = d.conn.Query(
			"SELECT id, date, camera_id, content, generated_at FROM summaries WHERE date = ? AND camera_id = ? ORDER BY camera_id",
			date, *cameraID)
	} else {
		rows, err = d.conn.Query(
			"SELECT id, date, camera_id, content, generated_at FROM summaries WHERE date = ? ORDER BY camera_id",
			date)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []DailySummary
	for rows.Next() {
		var s DailySummary
		if err := rows.Scan(&s.ID, &s.Date, &s.CameraID, &s.Content, &s.GeneratedAt); err != nil {
			return nil, err
		}
		summaries = append(summaries, s)
	}
	return summaries, nil
}

// ---- Settings DB methods ----

func (d *Database) GetSettings() (map[string]interface{}, error) {
	var configStr string
	err := d.conn.QueryRow("SELECT config FROM app_config WHERE id = 1").Scan(&configStr)
	settings := map[string]interface{}{
		"fps":                             1,
		"summary_time":                    "08:00",
		"detection_confidence":            0.5,
		"face_confidence":                 0.65,
		"face_min_cluster_samples":        5,
		"face_cluster_distance_threshold": 0.42,
		"body_confidence":                 0.45,
		"body_min_cluster_samples":        4,
		"body_cluster_distance_threshold": 0.28,
		"max_gpu_workers":                 1,
		"retention_days":                  90,
		"thumbnail_retention":             30,
	}
	if err == nil {
		_ = json.Unmarshal([]byte(configStr), &settings)
	}
	roots, err := d.ListVideoRoots()
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		if legacyRoot, ok := settings["video_root"].(string); ok && legacyRoot != "" {
			if _, err := d.UpsertVideoRoots([]VideoRoot{{
				Name:    "Default Root",
				Path:    legacyRoot,
				Enabled: true,
			}}); err != nil {
				return nil, err
			}
			roots, err = d.ListVideoRoots()
			if err != nil {
				return nil, err
			}
		}
	}
	settings["video_roots"] = roots
	settings["identity_categories"] = NormalizeIdentityCategories(settings["identity_categories"])
	return settings, nil
}

func (d *Database) GetFaceClusterSettings() FaceClusterSettings {
	settings, err := d.GetSettings()
	if err != nil {
		return DefaultFaceClusterSettings()
	}
	return normalizeFaceClusterSettings(FaceClusterSettings{
		ConfidenceThreshold:      floatValue(settings["face_confidence"], 0.65),
		MinClusterSamples:        intValue(settings["face_min_cluster_samples"], 5),
		ClusterDistanceThreshold: floatValue(settings["face_cluster_distance_threshold"], 0.42),
	})
}

func (d *Database) GetBodyClusterSettings() BodyClusterSettings {
	settings, err := d.GetSettings()
	if err != nil {
		return DefaultBodyClusterSettings()
	}
	confidence := floatValue(settings["body_confidence"], 0)
	if confidence <= 0 {
		confidence = floatValue(settings["detection_confidence"], 0.45)
	}
	return normalizeBodyClusterSettings(BodyClusterSettings{
		ConfidenceThreshold:      confidence,
		MinClusterSamples:        intValue(settings["body_min_cluster_samples"], 4),
		ClusterDistanceThreshold: floatValue(settings["body_cluster_distance_threshold"], 0.28),
	})
}

func (d *Database) SaveSettings(settings map[string]interface{}) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if rawRoots, ok := settings["video_roots"].([]map[string]interface{}); ok {
		roots := make([]VideoRoot, 0, len(rawRoots))
		for _, item := range rawRoots {
			roots = append(roots, VideoRoot{
				Name:         stringValue(item["name"]),
				Path:         stringValue(item["path"]),
				Enabled:      boolValue(item["enabled"], true),
				WatchEnabled: boolValue(item["watch_enabled"], false),
			})
		}
		if err := d.upsertVideoRootsTx(roots); err != nil {
			return err
		}
	} else if rawRoots, ok := settings["video_roots"].([]interface{}); ok {
		roots := make([]VideoRoot, 0, len(rawRoots))
		for _, item := range rawRoots {
			if m, ok := item.(map[string]interface{}); ok {
				roots = append(roots, VideoRoot{
					Name:         stringValue(m["name"]),
					Path:         stringValue(m["path"]),
					Enabled:      boolValue(m["enabled"], true),
					WatchEnabled: boolValue(m["watch_enabled"], false),
				})
			}
		}
		if err := d.upsertVideoRootsTx(roots); err != nil {
			return err
		}
	}

	if rawCategories, ok := settings["identity_categories"]; ok {
		settings["identity_categories"] = NormalizeIdentityCategories(rawCategories)
	}

	data, _ := json.Marshal(settings)
	_, err := d.conn.Exec("INSERT OR REPLACE INTO app_config (id, config) VALUES (1, ?)", string(data))
	return err
}

func (d *Database) ListVideoRoots() ([]VideoRoot, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	rows, err := d.conn.Query(`SELECT id, name, path, enabled, watch_enabled, COALESCE(last_scan_at,''), NULLIF(last_error, '')
		FROM video_roots ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roots []VideoRoot
	for rows.Next() {
		var root VideoRoot
		if err := rows.Scan(&root.ID, &root.Name, &root.Path, &root.Enabled, &root.WatchEnabled, &root.LastScanAt, &root.LastError); err != nil {
			return nil, err
		}
		roots = append(roots, root)
	}
	if roots == nil {
		roots = []VideoRoot{}
	}
	return roots, nil
}

func (d *Database) MustListVideoRoots() ([]VideoRoot, error) {
	return d.ListVideoRoots()
}

func (d *Database) UpsertVideoRoots(roots []VideoRoot) ([]VideoRoot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.upsertVideoRootsTx(roots); err != nil {
		return nil, err
	}
	return d.listVideoRootsUnlocked()
}

func (d *Database) upsertVideoRootsTx(roots []VideoRoot) error {
	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	existingRows, err := tx.Query("SELECT id, path FROM video_roots")
	if err != nil {
		return err
	}
	defer existingRows.Close()

	existingByPath := map[string]int{}
	for existingRows.Next() {
		var id int
		var path string
		if err := existingRows.Scan(&id, &path); err != nil {
			return err
		}
		existingByPath[path] = id
	}

	seenPaths := map[string]bool{}
	for _, root := range roots {
		if root.Path == "" {
			continue
		}
		seenPaths[root.Path] = true
		name := root.Name
		if name == "" {
			name = root.Path
		}
		lastScanAt := root.LastScanAt
		lastError := ""
		if root.LastError != nil {
			lastError = *root.LastError
		}
		if existingID, ok := existingByPath[root.Path]; ok {
			if _, err := tx.Exec(`UPDATE video_roots
				SET name = ?, enabled = ?, watch_enabled = ?, last_scan_at = ?, last_error = ?
				WHERE id = ?`, name, root.Enabled, root.WatchEnabled, lastScanAt, lastError, existingID); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`INSERT INTO video_roots (name, path, enabled, watch_enabled, last_scan_at, last_error)
			VALUES (?, ?, ?, ?, ?, ?)`, name, root.Path, root.Enabled, root.WatchEnabled, lastScanAt, lastError); err != nil {
			return err
		}
	}
	for path, existingID := range existingByPath {
		if seenPaths[path] {
			continue
		}
		if _, err := tx.Exec("DELETE FROM video_roots WHERE id = ?", existingID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *Database) UpdateVideoRootScanState(id int, scannedAt string, lastError *string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	errText := ""
	if lastError != nil {
		errText = *lastError
	}
	_, err := d.conn.Exec("UPDATE video_roots SET last_scan_at = ?, last_error = ? WHERE id = ?", scannedAt, errText, id)
	return err
}

func (d *Database) UpdateCamera(rootID, cameraID int, enabled bool, config string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE cameras SET enabled = ?, config = ? WHERE id = ? AND root_id = ?", enabled, config, cameraID, rootID)
	return err
}

func (d *Database) CleanupLegacyCameraDuplicates() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec(`
		DELETE FROM cameras
		WHERE (root_id = 0 OR NOT EXISTS (SELECT 1 FROM video_roots vr WHERE vr.id = cameras.root_id))
		  AND EXISTS (
			SELECT 1 FROM cameras newer
			JOIN video_roots vr ON vr.id = newer.root_id
			WHERE newer.name = cameras.name AND newer.root_id > 0
			  AND COALESCE(newer.source_path, '') = COALESCE(cameras.source_path, '')
		  )`)
	return err
}

func (d *Database) listVideoRootsUnlocked() ([]VideoRoot, error) {
	rows, err := d.conn.Query(`SELECT id, name, path, enabled, watch_enabled, COALESCE(last_scan_at,''), NULLIF(last_error, '')
		FROM video_roots ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roots []VideoRoot
	for rows.Next() {
		var root VideoRoot
		if err := rows.Scan(&root.ID, &root.Name, &root.Path, &root.Enabled, &root.WatchEnabled, &root.LastScanAt, &root.LastError); err != nil {
			return nil, err
		}
		roots = append(roots, root)
	}
	if roots == nil {
		roots = []VideoRoot{}
	}
	return roots, nil
}

func stringValue(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func boolValue(v interface{}, fallback bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return fallback
}

func floatValue(v interface{}, fallback float64) float64 {
	switch value := v.(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		if parsed, err := value.Float64(); err == nil {
			return parsed
		}
	}
	return fallback
}

func intValue(v interface{}, fallback int) int {
	switch value := v.(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return int(parsed)
		}
	}
	return fallback
}

func (d *Database) GetPersonFaces(personID int) ([]PersonFace, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	rows, err := d.conn.Query(`
		SELECT d.id, COALESCE(d.timestamp,''), d.frame_offset_sec, COALESCE(d.thumbnail_path,''),
		       d.confidence, COALESCE(c.name,'')
		FROM detections d
		LEFT JOIN cameras c ON d.camera_id = c.id
		WHERE d.person_id = ? AND d.detection_type = 'face'
		ORDER BY d.timestamp DESC`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []PersonFace
	for rows.Next() {
		var r PersonFace
		if err := rows.Scan(&r.ID, &r.Timestamp, &r.FrameOffsetSec, &r.ThumbnailPath, &r.Confidence, &r.CameraName); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	if results == nil {
		results = []PersonFace{}
	}
	return results, nil
}

func (d *Database) GetPersonsWithEmbeddings() ([]Person, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query("SELECT id, label, category, face_embedding, thumbnail_path, face_count, is_merged, created_at FROM persons WHERE face_embedding IS NOT NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var persons []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Label, &p.Category, &p.FaceEmbedding, &p.ThumbnailPath, &p.FaceCount, &p.IsMerged, &p.CreatedAt); err != nil {
			return nil, err
		}
		persons = append(persons, p)
	}
	return persons, nil
}

func (d *Database) InsertPerson(p *Person) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	res, err := d.conn.Exec("INSERT INTO persons (label, category, face_embedding, thumbnail_path, face_count) VALUES (?, ?, ?, ?, ?)",
		p.Label, p.Category, p.FaceEmbedding, p.ThumbnailPath, p.FaceCount)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	p.ID = int(id)
	return nil
}

func (d *Database) UpdatePersonFaceCount(id int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE persons SET face_count = face_count + 1 WHERE id = ?", id)
	return err
}

func (d *Database) SetPersonThumbnailIfEmpty(id int, thumbnailPath string) error {
	if thumbnailPath == "" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec(`UPDATE persons
		SET thumbnail_path = CASE
			WHEN COALESCE(thumbnail_path,'') = '' THEN ?
			ELSE thumbnail_path
		END
		WHERE id = ?`, thumbnailPath, id)
	return err
}

type TimelineEntry struct {
	Hour     int `json:"hour"`
	Activity int `json:"activity"`
	Events   int `json:"events"`
}

func (d *Database) GetTimelineData() ([]TimelineEntry, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query(`
		SELECT CAST(strftime('%H', timestamp) AS INTEGER) as hour,
		       COUNT(*) as activity
		FROM detections
		WHERE date(timestamp) = date('now')
		GROUP BY hour ORDER BY hour`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []TimelineEntry
	for rows.Next() {
		var t TimelineEntry
		rows.Scan(&t.Hour, &t.Activity)
		result = append(result, t)
	}
	if result == nil {
		result = []TimelineEntry{}
	}
	return result, nil
}

type ChartEntry struct {
	Date        string `json:"date"`
	Appearances int    `json:"appearances"`
}

func (d *Database) GetPersonChart(personID int) ([]ChartEntry, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query(`
		SELECT date(start_time) as day, COUNT(*) as count
		FROM identity_appearances
		WHERE identity_type = 'face' AND person_id = ? AND start_time >= date('now', '-6 days')
		GROUP BY date(start_time) ORDER BY day`, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ChartEntry
	for rows.Next() {
		var ce ChartEntry
		rows.Scan(&ce.Date, &ce.Appearances)
		result = append(result, ce)
	}
	if result == nil {
		result = []ChartEntry{}
	}
	return result, nil
}

func (d *Database) GetBodyChart(bodyID int) ([]ChartEntry, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query(`
		SELECT date(start_time) as day, COUNT(*) as count
		FROM identity_appearances
		WHERE identity_type = 'body' AND body_identity_id = ? AND start_time >= date('now', '-6 days')
		GROUP BY date(start_time) ORDER BY day`, bodyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ChartEntry
	for rows.Next() {
		var ce ChartEntry
		if err := rows.Scan(&ce.Date, &ce.Appearances); err != nil {
			return nil, err
		}
		result = append(result, ce)
	}
	if result == nil {
		result = []ChartEntry{}
	}
	return result, nil
}

func (d *Database) GetBodyDetections(bodyID int) ([]SearchResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query(`
		SELECT ia.id, ia.id, vf.id, COALESCE(c.name,''), COALESCE(ia.start_time,''), COALESCE(ia.end_time,''),
		       COALESCE(vf.file_path,''), COALESCE(vf.file_name,''), COALESCE(ia.start_offset_sec,0), COALESCE(ia.end_offset_sec,0),
		       COALESCE(ia.duration_sec,0), COALESCE(ia.detection_count,0), COALESCE(ia.confidence,0), COALESCE(ia.thumbnail_path,''),
		       COALESCE(b.label,''), COALESCE(vf.status,''), b.linked_face_person_id, COALESCE(p.label,'')
		FROM identity_appearances ia
		JOIN video_files vf ON ia.video_file_id = vf.id
		LEFT JOIN cameras c ON ia.camera_id = c.id
		LEFT JOIN body_identities b ON ia.body_identity_id = b.id
		LEFT JOIN persons p ON b.linked_face_person_id = p.id
		WHERE ia.identity_type = 'body' AND ia.body_identity_id = ?
		ORDER BY ia.start_time DESC`, bodyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []SearchResult{}
	for rows.Next() {
		var item SearchResult
		if err := rows.Scan(&item.ID, &item.AppearanceID, &item.VideoFileID, &item.CameraName, &item.StartTime, &item.EndTime,
			&item.VideoFile, &item.FileName, &item.StartOffsetSec, &item.EndOffsetSec, &item.DurationSec, &item.DetectionCount,
			&item.Confidence, &item.ThumbnailURL, &item.IdentityLabel, &item.Status,
			&item.LinkedFacePersonID, &item.LinkedFaceLabel); err != nil {
			return nil, err
		}
		item.Timestamp = item.StartTime
		item.FrameOffsetSec = item.StartOffsetSec
		item.IdentityType = "body"
		item.PersonLabel = item.LinkedFaceLabel
		results = append(results, item)
	}
	return results, nil
}

func (d *Database) GetBodyIdentitiesWithEmbeddings() ([]BodyIdentity, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	rows, err := d.conn.Query(`SELECT id, label, category, representative_embedding, thumbnail_path, appearance_count,
		linked_face_person_id, COALESCE(link_status,'unlinked'), is_merged, COALESCE(created_at,'')
		FROM body_identities WHERE representative_embedding IS NOT NULL AND is_merged = 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []BodyIdentity
	for rows.Next() {
		var item BodyIdentity
		if err := rows.Scan(&item.ID, &item.Label, &item.Category, &item.RepresentativeEmbedding, &item.ThumbnailPath,
			&item.AppearanceCount, &item.LinkedFacePersonID, &item.LinkStatus, &item.IsMerged, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (d *Database) MatchOrCreateBodyIdentity(embedding []float32, thumbnailPath string) (*BodyIdentity, float64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	rows, err := d.conn.Query(`SELECT id, label, category, representative_embedding, thumbnail_path, appearance_count,
		linked_face_person_id, COALESCE(link_status,'unlinked'), is_merged, COALESCE(created_at,'')
		FROM body_identities WHERE representative_embedding IS NOT NULL AND is_merged = 0`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var (
		best      *BodyIdentity
		bestScore float64
	)
	for rows.Next() {
		var item BodyIdentity
		if err := rows.Scan(&item.ID, &item.Label, &item.Category, &item.RepresentativeEmbedding, &item.ThumbnailPath,
			&item.AppearanceCount, &item.LinkedFacePersonID, &item.LinkStatus, &item.IsMerged, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		score := cosineSimilarity(embedding, decodeEmbeddingBlob(item.RepresentativeEmbedding))
		if best == nil || score > bestScore {
			copyItem := item
			best = &copyItem
			bestScore = score
		}
	}

	const threshold = 0.72
	if best != nil && bestScore >= threshold {
		if _, err := d.conn.Exec(`UPDATE body_identities
			SET thumbnail_path = CASE WHEN COALESCE(thumbnail_path,'') = '' AND ? <> '' THEN ? ELSE thumbnail_path END
			WHERE id = ?`, thumbnailPath, thumbnailPath, best.ID); err != nil {
			return nil, 0, err
		}
		if best.ThumbnailPath == "" && thumbnailPath != "" {
			best.ThumbnailPath = thumbnailPath
		}
		return best, bestScore, nil
	}

	label := fmt.Sprintf("Body-%d", time.Now().UnixNano())
	encoded := encodeEmbeddingBlob(embedding)
	res, err := d.conn.Exec(`INSERT INTO body_identities
		(label, category, representative_embedding, thumbnail_path, appearance_count, link_status)
		VALUES (?, 'unknown', ?, ?, 0, 'unlinked')`, label, encoded, thumbnailPath)
	if err != nil {
		return nil, 0, err
	}
	id, _ := res.LastInsertId()
	return &BodyIdentity{
		ID:                      int(id),
		Label:                   label,
		Category:                "unknown",
		RepresentativeEmbedding: encoded,
		ThumbnailPath:           thumbnailPath,
		AppearanceCount:         0,
		LinkStatus:              "unlinked",
	}, 1, nil
}

func (d *Database) matchOrCreateBodyIdentityTx(tx *sql.Tx, embedding []float32, thumbnailPath string, distanceThreshold float64) (int, float64, error) {
	rows, err := tx.Query(`SELECT id, representative_embedding, COALESCE(thumbnail_path,'')
		FROM body_identities WHERE representative_embedding IS NOT NULL AND is_merged = 0`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	bestID := 0
	bestScore := 1.0 - distanceThreshold
	for rows.Next() {
		var id int
		var blob []byte
		var thumb string
		if err := rows.Scan(&id, &blob, &thumb); err != nil {
			return 0, 0, err
		}
		score := cosineSimilarity(embedding, decodeEmbeddingBlob(blob))
		if score >= bestScore {
			bestScore = score
			bestID = id
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if bestID != 0 {
		if _, err := tx.Exec(`UPDATE body_identities
			SET thumbnail_path = CASE WHEN COALESCE(thumbnail_path,'') = '' AND ? <> '' THEN ? ELSE thumbnail_path END
			WHERE id = ?`, thumbnailPath, thumbnailPath, bestID); err != nil {
			return 0, 0, err
		}
		return bestID, bestScore, nil
	}

	label := fmt.Sprintf("Body-%d", time.Now().UnixNano())
	res, err := tx.Exec(`INSERT INTO body_identities
		(label, category, representative_embedding, thumbnail_path, appearance_count, link_status)
		VALUES (?, 'unknown', ?, ?, 0, 'unlinked')`, label, encodeEmbeddingBlob(embedding), thumbnailPath)
	if err != nil {
		return 0, 0, err
	}
	id, _ := res.LastInsertId()
	return int(id), 1, nil
}

func encodeEmbeddingBlob(emb []float32) []byte {
	if len(emb) == 0 {
		return nil
	}
	data := make([]byte, len(emb)*4)
	for i, v := range emb {
		binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(v))
	}
	return data
}

func decodeEmbeddingBlob(data []byte) []float32 {
	if len(data) == 0 || len(data)%4 != 0 {
		return nil
	}
	emb := make([]float32, len(data)/4)
	for i := range emb {
		emb[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}
	return emb
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := 0; i < len(a) && i < len(b); i++ {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
