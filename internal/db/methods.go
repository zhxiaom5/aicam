package db

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/zhxiaom5/aicam/internal/metrics"
)

var (
	ErrCameraNotFound           = errors.New("camera not found")
	ErrCameraHasProcessingTasks = errors.New("camera has processing analysis tasks")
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

type unknownAppearanceRow struct {
	id             int
	videoFileID    int
	cameraID       int
	cameraName     string
	timestamp      string
	frameOffsetSec float64
	confidence     float64
	thumbnail      string
	filePath       string
	fileName       string
	status         string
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

func (d *Database) DeleteCameraCascade(cameraID int) (*DeleteCameraResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM cameras WHERE id = ?", cameraID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, ErrCameraNotFound
	}

	var processingTasks int
	if err := tx.QueryRow(`
		SELECT COUNT(*)
		FROM analysis_tasks t
		JOIN video_files vf ON vf.id = t.video_file_id
		WHERE vf.camera_id = ? AND t.status = 'processing'`, cameraID).Scan(&processingTasks); err != nil {
		return nil, err
	}
	if processingTasks > 0 {
		return nil, ErrCameraHasProcessingTasks
	}

	videoIDs, err := collectIntsTx(tx, "SELECT id FROM video_files WHERE camera_id = ?", cameraID)
	if err != nil {
		return nil, err
	}
	summaryDates, err := collectStringsTx(tx, `
		SELECT DISTINCT substr(start_time, 1, 10)
		FROM video_files
		WHERE camera_id = ? AND length(COALESCE(start_time, '')) >= 10`, cameraID)
	if err != nil {
		return nil, err
	}
	personIDs, err := collectIntsTx(tx, `
		SELECT DISTINCT person_id FROM detections
		WHERE camera_id = ? AND person_id IS NOT NULL
		UNION
		SELECT DISTINCT person_id FROM identity_appearances
		WHERE camera_id = ? AND identity_type = 'face' AND person_id IS NOT NULL`, cameraID, cameraID)
	if err != nil {
		return nil, err
	}
	bodyIDs, err := collectIntsTx(tx, `
		SELECT DISTINCT body_identity_id FROM detections
		WHERE camera_id = ? AND body_identity_id IS NOT NULL
		UNION
		SELECT DISTINCT body_identity_id FROM identity_appearances
		WHERE camera_id = ? AND identity_type = 'body' AND body_identity_id IS NOT NULL`, cameraID, cameraID)
	if err != nil {
		return nil, err
	}

	result := &DeleteCameraResult{CameraID: cameraID}
	if err := tx.QueryRow("SELECT COUNT(*) FROM video_files WHERE camera_id = ?", cameraID).Scan(&result.VideoFiles); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(`
		SELECT COUNT(*)
		FROM analysis_tasks t
		JOIN video_files vf ON vf.id = t.video_file_id
		WHERE vf.camera_id = ?`, cameraID).Scan(&result.Tasks); err != nil {
		return nil, err
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM detections WHERE camera_id = ?", cameraID).Scan(&result.Detections); err != nil {
		return nil, err
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM identity_appearances WHERE camera_id = ?", cameraID).Scan(&result.Appearances); err != nil {
		return nil, err
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM events WHERE camera_id = ? OR video_file_id IN ("+placeholders(len(videoIDs))+")", append([]interface{}{cameraID}, intsToInterfaces(videoIDs)...)...).Scan(&result.Events); err != nil {
		return nil, err
	}
	if len(summaryDates) > 0 {
		if err := tx.QueryRow(
			"SELECT COUNT(*) FROM summaries WHERE camera_id = ? OR (camera_id IS NULL AND date IN ("+placeholders(len(summaryDates))+"))",
			append([]interface{}{cameraID}, stringsToInterfaces(summaryDates)...)...,
		).Scan(&result.Summaries); err != nil {
			return nil, err
		}
	} else if err := tx.QueryRow("SELECT COUNT(*) FROM summaries WHERE camera_id = ?", cameraID).Scan(&result.Summaries); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(`
		DELETE FROM analysis_tasks
		WHERE video_file_id IN (SELECT id FROM video_files WHERE camera_id = ?)`, cameraID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM events WHERE camera_id = ?", cameraID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM identity_appearances WHERE camera_id = ?", cameraID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM detections WHERE camera_id = ?", cameraID); err != nil {
		return nil, err
	}
	if len(summaryDates) > 0 {
		if _, err := tx.Exec(
			"DELETE FROM summaries WHERE camera_id = ? OR (camera_id IS NULL AND date IN ("+placeholders(len(summaryDates))+"))",
			append([]interface{}{cameraID}, stringsToInterfaces(summaryDates)...)...,
		); err != nil {
			return nil, err
		}
	} else if _, err := tx.Exec("DELETE FROM summaries WHERE camera_id = ?", cameraID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM video_files WHERE camera_id = ?", cameraID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM cameras WHERE id = ?", cameraID); err != nil {
		return nil, err
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return nil, err
	}
	result.OrphanPersons, err = deleteOrphanPersonsTx(tx, personIDs)
	if err != nil {
		return nil, err
	}
	result.OrphanBodies, err = deleteOrphanBodiesTx(tx, bodyIDs)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func collectIntsTx(tx *sql.Tx, query string, args ...interface{}) ([]int, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []int{}
	for rows.Next() {
		var value int
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func collectStringsTx(tx *sql.Tx, query string, args ...interface{}) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		if value != "" {
			values = append(values, value)
		}
	}
	return values, rows.Err()
}

func placeholders(count int) string {
	if count <= 0 {
		return "NULL"
	}
	return strings.TrimRight(strings.Repeat("?,", count), ",")
}

func intsToInterfaces(values []int) []interface{} {
	args := make([]interface{}, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}
	return args
}

func stringsToInterfaces(values []string) []interface{} {
	args := make([]interface{}, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}
	return args
}

func deleteOrphanPersonsTx(tx *sql.Tx, ids []int) (int, error) {
	deleted := 0
	for _, id := range ids {
		var refs int
		if err := tx.QueryRow(`
			SELECT
				(SELECT COUNT(*) FROM detections WHERE person_id = ?)
				+
				(SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'face' AND person_id = ?)`,
			id, id).Scan(&refs); err != nil {
			return 0, err
		}
		if refs > 0 {
			continue
		}
		res, err := tx.Exec("DELETE FROM persons WHERE id = ?", id)
		if err != nil {
			return 0, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		deleted += int(affected)
	}
	return deleted, nil
}

func deleteOrphanBodiesTx(tx *sql.Tx, ids []int) (int, error) {
	deleted := 0
	for _, id := range ids {
		var refs int
		if err := tx.QueryRow(`
			SELECT
				(SELECT COUNT(*) FROM detections WHERE body_identity_id = ?)
				+
				(SELECT COUNT(*) FROM identity_appearances WHERE identity_type = 'body' AND body_identity_id = ?)`,
			id, id).Scan(&refs); err != nil {
			return 0, err
		}
		if refs > 0 {
			continue
		}
		res, err := tx.Exec("DELETE FROM body_identities WHERE id = ?", id)
		if err != nil {
			return 0, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		deleted += int(affected)
	}
	return deleted, nil
}

func (d *Database) GetPersons(category string) ([]Person, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var rows *sql.Rows
	var err error
	if category == "" {
		rows, err = d.conn.Query("SELECT id, label, category, thumbnail_path, face_count, is_merged, created_at FROM persons WHERE COALESCE(is_merged, 0) = 0 ORDER BY face_count DESC")
	} else {
		rows, err = d.conn.Query("SELECT id, label, category, thumbnail_path, face_count, is_merged, created_at FROM persons WHERE category = ? AND COALESCE(is_merged, 0) = 0 ORDER BY face_count DESC", category)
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

func (d *Database) MergePersons(ids []int, targetID int, targetLabel string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	ids, targetID, err = validateMergeTargetTx(tx, "persons", ids, targetID)
	if err != nil {
		return err
	}
	affectedVideoIDs, err := collectMergeVideoIDsTx(tx, "person_id", ids)
	if err != nil {
		return err
	}
	if targetLabel != "" {
		if _, err := tx.Exec("UPDATE persons SET label = ? WHERE id = ?", targetLabel, targetID); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if id == targetID {
			continue
		}
		if _, err := tx.Exec("UPDATE detections SET person_id = ? WHERE person_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE identity_appearances SET person_id = ? WHERE identity_type = 'face' AND person_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE persons SET is_merged = 1 WHERE id = ?", id); err != nil {
			return err
		}
	}
	for _, videoID := range affectedVideoIDs {
		if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoID, 10, true); err != nil {
			return err
		}
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) MergeBodies(ids []int, targetID int, targetLabel string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	ids, targetID, err = validateMergeTargetTx(tx, "body_identities", ids, targetID)
	if err != nil {
		return err
	}
	affectedVideoIDs, err := collectMergeVideoIDsTx(tx, "body_identity_id", ids)
	if err != nil {
		return err
	}
	if targetLabel != "" {
		if _, err := tx.Exec("UPDATE body_identities SET label = ? WHERE id = ?", targetLabel, targetID); err != nil {
			return err
		}
	}

	for _, id := range ids {
		if id == targetID {
			continue
		}
		if _, err := tx.Exec("UPDATE detections SET body_identity_id = ? WHERE body_identity_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE identity_appearances SET body_identity_id = ? WHERE identity_type = 'body' AND body_identity_id = ?", targetID, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE body_identities SET is_merged = 1 WHERE id = ?", id); err != nil {
			return err
		}
	}
	for _, videoID := range affectedVideoIDs {
		if err := d.rebuildIdentityAppearancesForVideoTx(tx, videoID, 10, true); err != nil {
			return err
		}
	}
	if err := d.refreshIdentityAppearanceCountsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func validateMergeTargetTx(tx *sql.Tx, table string, ids []int, targetID int) ([]int, int, error) {
	seen := map[int]bool{}
	unique := []int{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) < 2 {
		return nil, 0, fmt.Errorf("at least two identities are required")
	}
	if targetID == 0 {
		targetID = unique[0]
	}
	if !seen[targetID] {
		return nil, 0, fmt.Errorf("target_id must be included in selected ids")
	}
	for _, id := range unique {
		var count int
		if err := tx.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = ? AND COALESCE(is_merged, 0) = 0", table), id).Scan(&count); err != nil {
			return nil, 0, err
		}
		if count == 0 {
			return nil, 0, fmt.Errorf("identity %d does not exist or has been merged", id)
		}
	}
	return unique, targetID, nil
}

func collectMergeVideoIDsTx(tx *sql.Tx, column string, ids []int) ([]int, error) {
	videoIDs := map[int]bool{}
	for _, id := range ids {
		rows, err := tx.Query(fmt.Sprintf("SELECT DISTINCT video_file_id FROM detections WHERE %s = ?", column), id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var videoID int
			if err := rows.Scan(&videoID); err != nil {
				rows.Close()
				return nil, err
			}
			videoIDs[videoID] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		rows, err = tx.Query(fmt.Sprintf("SELECT DISTINCT video_file_id FROM identity_appearances WHERE %s = ?", column), id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var videoID int
			if err := rows.Scan(&videoID); err != nil {
				rows.Close()
				return nil, err
			}
			videoIDs[videoID] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	result := make([]int, 0, len(videoIDs))
	for videoID := range videoIDs {
		result = append(result, videoID)
	}
	return result, nil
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
		SELECT e.id, COALESCE(e.video_file_id, 0), e.camera_id, c.name, e.event_type, e.severity, COALESCE(e.start_time, ''), COALESCE(e.end_time, ''),
		       COALESCE(e.person_ids, '[]'), COALESCE(e.detection_ids, '[]'), COALESCE(e.confidence, 0), COALESCE(e.snapshot_path, ''), COALESCE(e.reviewed, 0),
		       COALESCE(e.evidence_json, '{}'), COALESCE(e.review_status, ''), COALESCE(e.rule_version, '')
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
		if err := rows.Scan(&raw.item.ID, &raw.item.VideoFileID, &raw.item.CameraID, &raw.item.CameraName, &raw.item.EventType, &raw.item.Severity,
			&raw.item.StartTime, &raw.item.EndTime, &raw.personIDs, &raw.detectionIDs, &raw.item.Confidence, &raw.snapshotPath, &raw.item.Reviewed,
			&raw.item.EvidenceJSON, &raw.item.ReviewStatus, &raw.item.RuleVersion); err != nil {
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
		if item.VideoFileID > 0 {
			item.FileName, item.FrameOffsetSec, item.StartOffsetSec, item.EndOffsetSec = d.resolveVideoContextByID(item.VideoFileID, item.StartTime, item.EndTime)
		} else {
			item.VideoFileID, item.FileName, item.FrameOffsetSec, item.StartOffsetSec, item.EndOffsetSec = d.resolveEventVideoContext(item.CameraID, item.StartTime, item.EndTime)
		}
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

func (d *Database) GetVideoOverlayTimeline(videoFileID int, mode string, appearanceID int, eventID int, startOffsetSec float64, endOffsetSec float64, scope string) (*VideoOverlayTimeline, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	switch mode {
	case "face":
		return d.getFaceOverlayTimeline(videoFileID, appearanceID, startOffsetSec, endOffsetSec, scope)
	case "body":
		return d.getBodyOverlayTimeline(videoFileID, appearanceID, startOffsetSec, endOffsetSec, scope)
	case "event":
		return d.getEventOverlayTimeline(videoFileID, eventID, startOffsetSec, endOffsetSec)
	default:
		return nil, fmt.Errorf("unsupported overlay mode: %s", mode)
	}
}

func (d *Database) getFaceOverlayTimeline(videoFileID int, appearanceID int, startOffsetSec float64, endOffsetSec float64, scope string) (*VideoOverlayTimeline, error) {
	if appearanceID <= 0 {
		if endOffsetSec < startOffsetSec {
			endOffsetSec = startOffsetSec
		}
		return d.collectOverlayFrames(
			videoFileID,
			"face",
			appearanceID,
			`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]')
			 FROM detections
			 WHERE video_file_id = ? AND detection_type = 'face' AND person_id IS NULL
			   AND frame_offset_sec >= ? AND frame_offset_sec <= ?
			 ORDER BY frame_offset_sec, id`,
			[]any{videoFileID, startOffsetSec, endOffsetSec},
			func(float64) (string, string) {
				return "face", "未识别人脸"
			},
		)
	}

	var appearanceVideoID int
	var personID int
	var startOffset float64
	var endOffset float64
	if err := d.conn.QueryRow(`
		SELECT video_file_id, person_id, COALESCE(start_offset_sec, 0), COALESCE(end_offset_sec, 0)
		FROM identity_appearances
		WHERE id = ? AND identity_type = 'face' AND person_id IS NOT NULL`, appearanceID).
		Scan(&appearanceVideoID, &personID, &startOffset, &endOffset); err != nil {
		return nil, err
	}
	if appearanceVideoID != videoFileID {
		return nil, fmt.Errorf("appearance %d does not belong to video %d", appearanceID, videoFileID)
	}
	if scope == "video" {
		startOffset = 0
		endOffset = 1 << 30
	}

	var label string
	_ = d.conn.QueryRow("SELECT COALESCE(label, '') FROM persons WHERE id = ?", personID).Scan(&label)
	return d.collectOverlayFrames(
		videoFileID,
		"face",
		appearanceID,
		`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]')
		 FROM detections
		 WHERE video_file_id = ? AND detection_type = 'face' AND person_id = ?
		   AND frame_offset_sec >= ? AND frame_offset_sec <= ?
		 ORDER BY frame_offset_sec, id`,
		[]any{videoFileID, personID, startOffset, endOffset},
		func(float64) (string, string) {
			return "face", firstNonEmpty(label, "人脸")
		},
	)
}

func (d *Database) getBodyOverlayTimeline(videoFileID int, appearanceID int, startOffsetSec float64, endOffsetSec float64, scope string) (*VideoOverlayTimeline, error) {
	if appearanceID <= 0 {
		if endOffsetSec < startOffsetSec {
			endOffsetSec = startOffsetSec
		}
		return d.collectOverlayFrames(
			videoFileID,
			"body",
			appearanceID,
			`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]')
			 FROM detections
			 WHERE video_file_id = ? AND detection_type = 'person' AND body_identity_id IS NULL
			   AND frame_offset_sec >= ? AND frame_offset_sec <= ?
			 ORDER BY frame_offset_sec, id`,
			[]any{videoFileID, startOffsetSec, endOffsetSec},
			func(float64) (string, string) {
				return "body", "未识别人形"
			},
		)
	}

	var appearanceVideoID int
	var bodyID int
	var startOffset float64
	var endOffset float64
	if err := d.conn.QueryRow(`
		SELECT video_file_id, body_identity_id, COALESCE(start_offset_sec, 0), COALESCE(end_offset_sec, 0)
		FROM identity_appearances
		WHERE id = ? AND identity_type = 'body' AND body_identity_id IS NOT NULL`, appearanceID).
		Scan(&appearanceVideoID, &bodyID, &startOffset, &endOffset); err != nil {
		return nil, err
	}
	if appearanceVideoID != videoFileID {
		return nil, fmt.Errorf("appearance %d does not belong to video %d", appearanceID, videoFileID)
	}
	if scope == "video" {
		startOffset = 0
		endOffset = 1 << 30
	}

	var label string
	_ = d.conn.QueryRow("SELECT COALESCE(label, '') FROM body_identities WHERE id = ?", bodyID).Scan(&label)
	return d.collectOverlayFrames(
		videoFileID,
		"body",
		appearanceID,
		`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]')
		 FROM detections
		 WHERE video_file_id = ? AND detection_type = 'person' AND body_identity_id = ?
		   AND frame_offset_sec >= ? AND frame_offset_sec <= ?
		 ORDER BY frame_offset_sec, id`,
		[]any{videoFileID, bodyID, startOffset, endOffset},
		func(float64) (string, string) {
			return "body", firstNonEmpty(label, "人形")
		},
	)
}

func (d *Database) getEventOverlayTimeline(videoFileID int, eventID int, startOffsetSec float64, endOffsetSec float64) (*VideoOverlayTimeline, error) {
	var cameraID int
	var eventType string
	var startTime string
	var endTime string
	var detectionIDs string
	var eventBBox string
	var confidence float64
	var eventVideoFileID int
	if err := d.conn.QueryRow(`
		SELECT COALESCE(video_file_id, 0), camera_id, event_type, COALESCE(start_time,''), COALESCE(end_time,''), COALESCE(detection_ids, '[]'), COALESCE(bbox, '[]'), COALESCE(confidence, 0)
		FROM events WHERE id = ?`, eventID).
		Scan(&eventVideoFileID, &cameraID, &eventType, &startTime, &endTime, &detectionIDs, &eventBBox, &confidence); err != nil {
		return nil, err
	}
	if eventVideoFileID > 0 {
		videoFileID = eventVideoFileID
	}

	label := eventTypeLabel(eventType)
	ids := parseJSONIntArray(detectionIDs)
	if len(ids) > 0 {
		timeline, err := d.collectOverlayFramesByDetectionIDs(videoFileID, eventID, ids, label)
		if err == nil && len(timeline.Frames) > 0 {
			return timeline, nil
		}
	}
	if box, ok := overlayBoxFromDetection(eventID, "event-person", label, confidence, eventBBox); ok {
		if startOffsetSec <= 0 && endOffsetSec <= 0 {
			resolvedVideoID, _, _, resolvedStart, resolvedEnd := d.resolveEventVideoContext(cameraID, startTime, endTime)
			if resolvedVideoID != 0 {
				videoFileID = resolvedVideoID
			}
			startOffsetSec = resolvedStart
			endOffsetSec = resolvedEnd
		}
		if endOffsetSec < startOffsetSec {
			endOffsetSec = startOffsetSec
		}
		return buildOverlayTimeline(videoFileID, "event", eventID, []float64{startOffsetSec}, map[float64]*VideoOverlayFrame{
			startOffsetSec: {
				FrameOffsetSec: startOffsetSec,
				Timestamp:      startTime,
				Boxes:          []VideoOverlayBox{box},
			},
		}), nil
	}

	if startOffsetSec <= 0 && endOffsetSec <= 0 {
		resolvedVideoID, _, _, resolvedStart, resolvedEnd := d.resolveEventVideoContext(cameraID, startTime, endTime)
		if resolvedVideoID != 0 {
			videoFileID = resolvedVideoID
		}
		if startOffsetSec <= 0 {
			startOffsetSec = resolvedStart
		}
		if endOffsetSec <= 0 {
			endOffsetSec = resolvedEnd
		}
	}
	if endOffsetSec < startOffsetSec {
		endOffsetSec = startOffsetSec
	}
	return d.collectOverlayFrames(
		videoFileID,
		"event",
		eventID,
		`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]')
		 FROM detections
		 WHERE video_file_id = ? AND detection_type = 'person'
		   AND frame_offset_sec >= ? AND frame_offset_sec <= ?
		 ORDER BY frame_offset_sec, id`,
		[]any{videoFileID, startOffsetSec, endOffsetSec},
		func(itemConfidence float64) (string, string) {
			if confidence > 0 {
				itemConfidence = confidence
			}
			_ = itemConfidence
			return "event-person", label
		},
	)
}

func (d *Database) collectOverlayFramesByDetectionIDs(videoFileID int, eventID int, ids []int, label string) (*VideoOverlayTimeline, error) {
	if len(ids) == 0 {
		return emptyOverlayTimeline(videoFileID, "event", eventID), nil
	}
	placeholders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	query := fmt.Sprintf(`SELECT id, COALESCE(timestamp,''), COALESCE(frame_offset_sec, 0), COALESCE(confidence, 0), COALESCE(bbox, '[]'), video_file_id
		FROM detections
		WHERE id IN (%s) AND detection_type = 'person'
		ORDER BY frame_offset_sec, id`, strings.Join(placeholders, ","))
	rows, err := d.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	framesByOffset := map[float64]*VideoOverlayFrame{}
	offsets := make([]float64, 0)
	for rows.Next() {
		var detectionID int
		var timestamp string
		var frameOffset float64
		var confidence float64
		var bboxRaw string
		var actualVideoID int
		if err := rows.Scan(&detectionID, &timestamp, &frameOffset, &confidence, &bboxRaw, &actualVideoID); err != nil {
			return nil, err
		}
		if videoFileID == 0 {
			videoFileID = actualVideoID
		}
		if actualVideoID != videoFileID {
			continue
		}
		box, ok := overlayBoxFromDetection(detectionID, "event-person", label, confidence, bboxRaw)
		if !ok {
			continue
		}
		frame := framesByOffset[frameOffset]
		if frame == nil {
			frame = &VideoOverlayFrame{FrameOffsetSec: frameOffset, Timestamp: timestamp, Boxes: []VideoOverlayBox{}}
			framesByOffset[frameOffset] = frame
			offsets = append(offsets, frameOffset)
		}
		frame.Boxes = append(frame.Boxes, box)
	}
	return buildOverlayTimeline(videoFileID, "event", eventID, offsets, framesByOffset), nil
}

func (d *Database) collectOverlayFrames(videoFileID int, mode string, sourceID int, query string, args []any, labelFunc func(float64) (string, string)) (*VideoOverlayTimeline, error) {
	rows, err := d.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	framesByOffset := map[float64]*VideoOverlayFrame{}
	offsets := make([]float64, 0)
	for rows.Next() {
		var detectionID int
		var timestamp string
		var frameOffset float64
		var confidence float64
		var bboxRaw string
		if err := rows.Scan(&detectionID, &timestamp, &frameOffset, &confidence, &bboxRaw); err != nil {
			return nil, err
		}
		boxType, label := labelFunc(confidence)
		box, ok := overlayBoxFromDetection(detectionID, boxType, label, confidence, bboxRaw)
		if !ok {
			continue
		}
		frame := framesByOffset[frameOffset]
		if frame == nil {
			frame = &VideoOverlayFrame{FrameOffsetSec: frameOffset, Timestamp: timestamp, Boxes: []VideoOverlayBox{}}
			framesByOffset[frameOffset] = frame
			offsets = append(offsets, frameOffset)
		}
		frame.Boxes = append(frame.Boxes, box)
	}
	return buildOverlayTimeline(videoFileID, mode, sourceID, offsets, framesByOffset), nil
}

func buildOverlayTimeline(videoFileID int, mode string, sourceID int, offsets []float64, framesByOffset map[float64]*VideoOverlayFrame) *VideoOverlayTimeline {
	if len(offsets) == 0 {
		return emptyOverlayTimeline(videoFileID, mode, sourceID)
	}
	sort.Float64s(offsets)
	frames := make([]VideoOverlayFrame, 0, len(offsets))
	for _, offset := range offsets {
		if frame := framesByOffset[offset]; frame != nil {
			frames = append(frames, *frame)
		}
	}
	timeline := emptyOverlayTimeline(videoFileID, mode, sourceID)
	timeline.Frames = frames
	return timeline
}

func emptyOverlayTimeline(videoFileID int, mode string, sourceID int) *VideoOverlayTimeline {
	return &VideoOverlayTimeline{
		VideoFileID:      videoFileID,
		Mode:             mode,
		SourceID:         sourceID,
		CoordinateWidth:  1280,
		CoordinateHeight: 720,
		Frames:           []VideoOverlayFrame{},
	}
}

func overlayBoxFromDetection(detectionID int, boxType string, label string, confidence float64, bboxRaw string) (VideoOverlayBox, bool) {
	var bbox []float64
	if err := json.Unmarshal([]byte(bboxRaw), &bbox); err != nil || len(bbox) != 4 {
		return VideoOverlayBox{}, false
	}
	return VideoOverlayBox{
		DetectionID: detectionID,
		Type:        boxType,
		Label:       label,
		Confidence:  confidence,
		BBox:        bbox,
	}, true
}

func firstNonEmpty(primary string, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return primary
	}
	return fallback
}

func eventTypeLabel(eventType string) string {
	switch eventType {
	case "danger_zone":
		return "危险区域进入"
	case "climbing":
		return "攀爬"
	case "fall":
		return "跌倒/躺倒"
	case "still":
		return "长时间静止"
	case "child_alone":
		return "孩子独自出现"
	case "stranger_near_child":
		return "陌生人靠近孩子"
	default:
		return firstNonEmpty(eventType, "危险事件")
	}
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

func (d *Database) resolveVideoContextByID(videoFileID int, startTime, endTime string) (string, float64, float64, float64) {
	windowEnd := endTime
	if windowEnd == "" {
		windowEnd = startTime
	}
	var fileName string
	var videoStartTime string
	err := d.conn.QueryRow(`
		SELECT COALESCE(file_name, ''), COALESCE(start_time, '')
		FROM video_files
		WHERE id = ?`, videoFileID).Scan(&fileName, &videoStartTime)
	if err != nil {
		return "", 0, 0, 0
	}
	frameOffsetSec := diffSeconds(videoStartTime, startTime)
	startOffsetSec := frameOffsetSec
	endOffsetSec := diffSeconds(videoStartTime, windowEnd)
	if endOffsetSec < startOffsetSec {
		endOffsetSec = startOffsetSec
	}
	return fileName, frameOffsetSec, startOffsetSec, endOffsetSec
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

func parseJSONFloatArray(raw string) []float64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var floats []float64
	if err := json.Unmarshal([]byte(raw), &floats); err == nil {
		return floats
	}
	return nil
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

	rows, err := d.conn.Query(dataSQL, cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo, 10000, 0)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	results := []SearchResult{}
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
	unknownResults, err := d.searchUnknownAppearancesLocked("face", cameraID, dateFrom, dateTo)
	if err != nil {
		return nil, 0, err
	}
	results = append(results, unknownResults...)
	sort.Slice(results, func(i, j int) bool {
		if results[i].StartTime == results[j].StartTime {
			return results[i].Confidence > results[j].Confidence
		}
		return results[i].StartTime > results[j].StartTime
	})
	total := len(results)
	if offset >= total {
		return []SearchResult{}, total, nil
	}
	end := offset + pageSize
	if end > total {
		end = total
	}
	return results[offset:end], total, nil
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
	if bodyID == 0 && linkedPersonID == 0 {
		unknownResults, err := d.searchUnknownAppearancesLocked("body", cameraID, dateFrom, dateTo)
		if err != nil {
			return nil, 0, err
		}
		results = append(results, unknownResults...)
		sort.Slice(results, func(i, j int) bool {
			if results[i].StartTime == results[j].StartTime {
				return results[i].Confidence > results[j].Confidence
			}
			return results[i].StartTime > results[j].StartTime
		})
		total = len(results)
		if offset >= total {
			return []SearchResult{}, total, nil
		}
		end := offset + pageSize
		if end > total {
			end = total
		}
		return results[offset:end], total, nil
	}
	return results, total, nil
}

func (d *Database) SearchRawFaces(personID, cameraID int, dateFrom, dateTo string, page, pageSize int) ([]SearchResult, int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.searchRawDetectionsLocked("face", personID, 0, 0, cameraID, dateFrom, dateTo, page, pageSize)
}

func (d *Database) SearchRawBodies(bodyID, linkedPersonID, cameraID int, dateFrom, dateTo string, page, pageSize int) ([]SearchResult, int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.searchRawDetectionsLocked("body", 0, bodyID, linkedPersonID, cameraID, dateFrom, dateTo, page, pageSize)
}

func (d *Database) searchRawDetectionsLocked(identityType string, personID, bodyID, linkedPersonID, cameraID int, dateFrom, dateTo string, page, pageSize int) ([]SearchResult, int, error) {
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)
	if pageSize < 1 {
		pageSize = 50
	}
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * pageSize
	detectionType := "face"
	identityColumn := "person_id"
	identityJoin := "LEFT JOIN persons p ON d.person_id = p.id"
	labelExpr := "COALESCE(p.label, '')"
	extraWhere := ""
	args := []any{cameraID, cameraID, dateFrom, dateFrom, dateTo, dateTo}
	if identityType == "body" {
		detectionType = "person"
		identityColumn = "body_identity_id"
		identityJoin = "LEFT JOIN body_identities b ON d.body_identity_id = b.id LEFT JOIN persons p ON b.linked_face_person_id = p.id"
		labelExpr = "COALESCE(b.label, '')"
		if linkedPersonID > 0 {
			extraWhere += " AND b.linked_face_person_id = ?"
			args = append(args, linkedPersonID)
		}
		if bodyID > 0 {
			extraWhere += " AND d.body_identity_id = ?"
			args = append(args, bodyID)
		}
	} else if personID > 0 {
		extraWhere += " AND d.person_id = ?"
		args = append(args, personID)
	}

	baseWhere := fmt.Sprintf(`d.detection_type = ?
		AND (? = 0 OR d.camera_id = ?)
		AND (? = '' OR d.timestamp >= ?)
		AND (? = '' OR d.timestamp <= ?)%s`, extraWhere)
	countArgs := append([]any{detectionType}, args...)
	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*)
		FROM detections d
		JOIN video_files vf ON d.video_file_id = vf.id
		%s
		WHERE %s`, identityJoin, baseWhere)
	if err := d.conn.QueryRow(countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataArgs := append(countArgs, pageSize, offset)
	dataSQL := fmt.Sprintf(`SELECT d.id, d.video_file_id, d.camera_id, COALESCE(c.name,''), COALESCE(d.timestamp,''),
			COALESCE(d.frame_offset_sec,0), COALESCE(d.confidence,0), COALESCE(d.thumbnail_path,''),
			COALESCE(d.bbox,'[]'), COALESCE(vf.file_path,''), COALESCE(vf.file_name,''), COALESCE(vf.status,''),
			d.%s, %s
		FROM detections d
		JOIN video_files vf ON d.video_file_id = vf.id
		LEFT JOIN cameras c ON d.camera_id = c.id
		%s
		WHERE %s
		ORDER BY d.timestamp DESC, d.id DESC
		LIMIT ? OFFSET ?`, identityColumn, labelExpr, identityJoin, baseWhere)
	rows, err := d.conn.Query(dataSQL, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	results := []SearchResult{}
	for rows.Next() {
		var item SearchResult
		var bboxRaw string
		var clusteredID sql.NullInt64
		var clusteredLabel string
		if err := rows.Scan(&item.RawDetectionID, &item.VideoFileID, &item.CameraID, &item.CameraName, &item.Timestamp,
			&item.FrameOffsetSec, &item.Confidence, &item.ThumbnailURL, &bboxRaw, &item.VideoFile, &item.FileName,
			&item.Status, &clusteredID, &clusteredLabel); err != nil {
			return nil, 0, err
		}
		item.ID = item.RawDetectionID
		item.StartTime = item.Timestamp
		item.EndTime = item.Timestamp
		item.StartOffsetSec = item.FrameOffsetSec
		item.EndOffsetSec = item.FrameOffsetSec
		item.DurationSec = 1
		item.DetectionCount = 1
		item.BBox = parseJSONFloatArray(bboxRaw)
		item.IdentityType = identityType
		item.Raw = true
		if clusteredID.Valid {
			id := int(clusteredID.Int64)
			item.ClusteredIdentityID = &id
			item.ClusteredIdentityLabel = clusteredLabel
			item.IdentityLabel = clusteredLabel
			if identityType == "face" {
				item.PersonLabel = clusteredLabel
			}
		}
		if item.IdentityLabel == "" {
			if identityType == "body" {
				item.IdentityLabel = "未聚类人形"
			} else {
				item.IdentityLabel = "未聚类人脸"
				item.PersonLabel = item.IdentityLabel
			}
		}
		results = append(results, item)
	}
	return results, total, rows.Err()
}

func (d *Database) SearchRawEventEvidence(eventType, severity string, cameraID int, dateFrom, dateTo string, reviewed *bool, page, pageSize int) ([]SearchResult, int, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo = normalizeDateRange(dateFrom, dateTo)
	if pageSize < 1 {
		pageSize = 50
	}
	if page < 1 {
		page = 1
	}

	events, err := d.GetEvents(eventType, severity, cameraID, dateFrom, dateTo, reviewed)
	if err != nil {
		return nil, 0, err
	}
	results := []SearchResult{}
	for _, event := range events {
		rows, err := d.rawEventEvidenceRowsLocked(event)
		if err != nil {
			return nil, 0, err
		}
		results = append(results, rows...)
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Timestamp == results[j].Timestamp {
			return results[i].RawDetectionID > results[j].RawDetectionID
		}
		return results[i].Timestamp > results[j].Timestamp
	})
	total := len(results)
	offset := (page - 1) * pageSize
	if offset >= total {
		return []SearchResult{}, total, nil
	}
	end := offset + pageSize
	if end > total {
		end = total
	}
	return results[offset:end], total, nil
}

func (d *Database) rawEventEvidenceRowsLocked(event EventResult) ([]SearchResult, error) {
	var detectionIDs string
	var eventBBox string
	if err := d.conn.QueryRow("SELECT COALESCE(detection_ids,'[]'), COALESCE(bbox,'[]') FROM events WHERE id = ?", event.ID).Scan(&detectionIDs, &eventBBox); err != nil {
		return nil, err
	}
	ids := parseJSONIntArray(detectionIDs)
	queryArgs := []any{}
	query := `SELECT d.id, d.video_file_id, d.camera_id, COALESCE(c.name,''), COALESCE(d.timestamp,''), COALESCE(d.frame_offset_sec,0),
			COALESCE(d.confidence,0), COALESCE(d.thumbnail_path,''), COALESCE(d.bbox,'[]'), COALESCE(vf.file_path,''), COALESCE(vf.file_name,''), COALESCE(vf.status,'')
		FROM detections d
		JOIN video_files vf ON d.video_file_id = vf.id
		LEFT JOIN cameras c ON d.camera_id = c.id
		WHERE d.detection_type = 'person'`
	if len(ids) > 0 {
		placeholders := make([]string, 0, len(ids))
		for _, id := range ids {
			placeholders = append(placeholders, "?")
			queryArgs = append(queryArgs, id)
		}
		query += fmt.Sprintf(" AND d.id IN (%s)", strings.Join(placeholders, ","))
	} else {
		query += " AND d.video_file_id = ? AND d.frame_offset_sec >= ? AND d.frame_offset_sec <= ?"
		queryArgs = append(queryArgs, event.VideoFileID, event.StartOffsetSec, event.EndOffsetSec)
	}
	query += " ORDER BY d.frame_offset_sec, d.id"
	rows, err := d.conn.Query(query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []SearchResult{}
	for rows.Next() {
		var item SearchResult
		var bboxRaw string
		if err := rows.Scan(&item.RawDetectionID, &item.VideoFileID, &item.CameraID, &item.CameraName, &item.Timestamp,
			&item.FrameOffsetSec, &item.Confidence, &item.ThumbnailURL, &bboxRaw, &item.VideoFile, &item.FileName, &item.Status); err != nil {
			return nil, err
		}
		item.ID = event.ID*1000000 + item.RawDetectionID
		item.EventID = event.ID
		item.EventType = event.EventType
		item.Severity = event.Severity
		item.Reviewed = event.Reviewed
		item.PersonLabels = event.PersonLabels
		item.StartTime = item.Timestamp
		item.EndTime = item.Timestamp
		item.StartOffsetSec = item.FrameOffsetSec
		item.EndOffsetSec = item.FrameOffsetSec
		item.DurationSec = 1
		item.DetectionCount = 1
		item.BBox = parseJSONFloatArray(bboxRaw)
		item.IdentityType = "event"
		item.IdentityLabel = eventTypeLabel(event.EventType)
		item.Raw = true
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(results) == 0 && eventBBox != "" && event.VideoFileID > 0 {
		results = append(results, SearchResult{
			ID:             event.ID * 1000000,
			EventID:        event.ID,
			VideoFileID:    event.VideoFileID,
			CameraID:       event.CameraID,
			CameraName:     event.CameraName,
			Timestamp:      event.StartTime,
			StartTime:      event.StartTime,
			EndTime:        event.StartTime,
			VideoFile:      event.FileName,
			FileName:       event.FileName,
			FrameOffsetSec: event.StartOffsetSec,
			StartOffsetSec: event.StartOffsetSec,
			EndOffsetSec:   event.StartOffsetSec,
			DurationSec:    1,
			DetectionCount: 1,
			Confidence:     event.Confidence,
			ThumbnailURL:   event.SnapshotURL,
			BBox:           parseJSONFloatArray(eventBBox),
			IdentityType:   "event",
			IdentityLabel:  eventTypeLabel(event.EventType),
			Raw:            true,
			EventType:      event.EventType,
			Severity:       event.Severity,
			Reviewed:       event.Reviewed,
			PersonLabels:   event.PersonLabels,
		})
	}
	return results, nil
}

func (d *Database) searchUnknownAppearancesLocked(identityType string, cameraID int, dateFrom, dateTo string) ([]SearchResult, error) {
	detectionType := "face"
	nullField := "person_id"
	identityLabel := "未识别人脸"
	if identityType == "body" {
		detectionType = "person"
		nullField = "body_identity_id"
		identityLabel = "未识别人形"
	}

	rows, err := d.conn.Query(fmt.Sprintf(`
		SELECT d.id, d.video_file_id, d.camera_id, COALESCE(c.name,''), COALESCE(d.timestamp,''), COALESCE(d.frame_offset_sec,0),
		       COALESCE(d.confidence,0), COALESCE(d.thumbnail_path,''), COALESCE(vf.file_path,''), COALESCE(vf.file_name,''), COALESCE(vf.status,'')
		FROM detections d
		JOIN video_files vf ON d.video_file_id = vf.id
		LEFT JOIN cameras c ON d.camera_id = c.id
		WHERE d.detection_type = ?
		  AND d.%s IS NULL
		  AND (? = 0 OR d.camera_id = ?)
		  AND (? = '' OR d.timestamp >= ?)
		  AND (? = '' OR d.timestamp <= ?)
		ORDER BY d.video_file_id, d.timestamp, d.id`, nullField),
		detectionType,
		cameraID, cameraID,
		dateFrom, dateFrom,
		dateTo, dateTo,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	raw := []unknownAppearanceRow{}
	for rows.Next() {
		var item unknownAppearanceRow
		if err := rows.Scan(&item.id, &item.videoFileID, &item.cameraID, &item.cameraName, &item.timestamp, &item.frameOffsetSec,
			&item.confidence, &item.thumbnail, &item.filePath, &item.fileName, &item.status); err != nil {
			return nil, err
		}
		raw = append(raw, item)
	}
	return collapseUnknownRows(raw, identityType, identityLabel), nil
}

func collapseUnknownRows(rows []unknownAppearanceRow, identityType, identityLabel string) []SearchResult {
	results := make([]SearchResult, 0)
	if len(rows) == 0 {
		return results
	}

	type bucket struct {
		videoFileID    int
		cameraID       int
		cameraName     string
		startTime      string
		endTime        string
		videoFile      string
		fileName       string
		startOffsetSec float64
		endOffsetSec   float64
		detectionCount int
		confidence     float64
		thumbnail      string
		status         string
	}

	const maxGapSec = 10.0
	var current *bucket
	flush := func() {
		if current == nil {
			return
		}
		results = append(results, SearchResult{
			ID:             -len(results) - 1,
			AppearanceID:   0,
			VideoFileID:    current.videoFileID,
			CameraName:     current.cameraName,
			Timestamp:      current.startTime,
			StartTime:      current.startTime,
			EndTime:        current.endTime,
			VideoFile:      current.videoFile,
			FileName:       current.fileName,
			FrameOffsetSec: current.startOffsetSec,
			StartOffsetSec: current.startOffsetSec,
			EndOffsetSec:   current.endOffsetSec,
			DurationSec:    math.Max(1, current.endOffsetSec-current.startOffsetSec),
			DetectionCount: current.detectionCount,
			Confidence:     current.confidence,
			ThumbnailURL:   current.thumbnail,
			IdentityLabel:  identityLabel,
			IdentityType:   identityType,
			Status:         current.status,
		})
		current = nil
	}

	for _, row := range rows {
		if current == nil || current.videoFileID != row.videoFileID || row.frameOffsetSec-current.endOffsetSec > maxGapSec {
			flush()
			current = &bucket{
				videoFileID:    row.videoFileID,
				cameraID:       row.cameraID,
				cameraName:     row.cameraName,
				startTime:      row.timestamp,
				endTime:        row.timestamp,
				videoFile:      row.filePath,
				fileName:       row.fileName,
				startOffsetSec: row.frameOffsetSec,
				endOffsetSec:   row.frameOffsetSec,
				detectionCount: 1,
				confidence:     row.confidence,
				thumbnail:      row.thumbnail,
				status:         row.status,
			}
			continue
		}
		current.endTime = row.timestamp
		current.endOffsetSec = row.frameOffsetSec
		current.detectionCount++
		if row.confidence >= current.confidence {
			current.confidence = row.confidence
			if row.thumbnail != "" {
				current.thumbnail = row.thumbnail
			}
		}
	}
	flush()
	return results
}

func (d *Database) GetUnknownAppearanceSummaries(identityType string, cameraID int, date string) ([]SearchResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	dateFrom, dateTo := normalizeDateRange(date, date)
	return d.searchUnknownAppearancesLocked(identityType, cameraID, dateFrom, dateTo)
}

func (d *Database) GetAnalysisTasksPage(cameraID int, status string, date string, limit int, offset int) (*AnalysisTaskPage, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := d.conn.QueryRow(`
		SELECT COUNT(*)
		FROM analysis_tasks t
		LEFT JOIN video_files vf ON t.video_file_id = vf.id
		WHERE (? = 0 OR vf.camera_id = ?)
		  AND (? = '' OR t.status = ?)
		  AND (? = '' OR date(COALESCE(vf.start_time, '')) = ?)`,
		cameraID, cameraID, status, status, date, date,
	).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := d.conn.Query(`
		SELECT t.id, t.video_file_id, vf.camera_id, COALESCE(c.name, ''), COALESCE(vf.file_path, ''),
		       COALESCE(vf.file_name, ''), COALESCE(vf.start_time, ''), COALESCE(t.task_type, ''), COALESCE(t.status, ''),
		       COALESCE(t.priority, 0), COALESCE(t.retry_count, 0), COALESCE(t.error_message, ''),
		       COALESCE(t.created_at, ''), COALESCE(t.started_at, ''), COALESCE(t.completed_at, ''),
		       COALESCE(t.performance_json, '')
		FROM analysis_tasks t
		LEFT JOIN video_files vf ON t.video_file_id = vf.id
		LEFT JOIN cameras c ON vf.camera_id = c.id
		WHERE (? = 0 OR vf.camera_id = ?)
		  AND (? = '' OR t.status = ?)
		  AND (? = '' OR date(COALESCE(vf.start_time, '')) = ?)
		ORDER BY t.id DESC
		LIMIT ? OFFSET ?`,
		cameraID, cameraID, status, status, date, date, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []AnalysisTaskResult{}
	for rows.Next() {
		var item AnalysisTaskResult
		var performanceJSON string
		if err := rows.Scan(
			&item.ID, &item.VideoFileID, &item.CameraID, &item.CameraName, &item.FilePath,
			&item.FileName, &item.VideoStartTime, &item.TaskType, &item.Status, &item.Priority, &item.RetryCount,
			&item.ErrorMessage, &item.CreatedAt, &item.StartedAt, &item.CompletedAt, &performanceJSON,
		); err != nil {
			return nil, err
		}
		if performanceJSON != "" {
			var performance map[string]any
			if err := json.Unmarshal([]byte(performanceJSON), &performance); err == nil {
				item.Performance = performance
			}
		}
		results = append(results, item)
	}
	if results == nil {
		results = []AnalysisTaskResult{}
	}
	return &AnalysisTaskPage{Items: results, Total: total, Limit: limit, Offset: offset}, nil
}

func (d *Database) GetAnalysisTasks(cameraID int, status string, limit int) ([]AnalysisTaskResult, error) {
	page, err := d.GetAnalysisTasksPage(cameraID, status, "", limit, 0)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (d *Database) GetAnalysisTaskSummariesPage(cameraID int, status string, date string, limit int, offset int) (*AnalysisTaskSummaryPage, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}

	filterSQL := `
		FROM analysis_tasks t
		LEFT JOIN video_files vf ON t.video_file_id = vf.id
		LEFT JOIN cameras c ON vf.camera_id = c.id
		WHERE (? = 0 OR vf.camera_id = ?)
		  AND (? = '' OR t.status = ?)
		  AND (? = '' OR date(COALESCE(vf.start_time, '')) = ?)`
	filterArgs := []any{cameraID, cameraID, status, status, date, date}

	var total int
	if err := d.conn.QueryRow(`
		SELECT COUNT(*) FROM (
			SELECT vf.camera_id `+filterSQL+`
			GROUP BY vf.camera_id
		)`, filterArgs...).Scan(&total); err != nil {
		return nil, err
	}

	args := append([]any{}, filterArgs...)
	args = append(args, limit, offset)
	rows, err := d.conn.Query(`
		SELECT vf.camera_id,
		       COALESCE(c.name, ''),
		       COUNT(*) AS task_count,
		       COUNT(DISTINCT vf.id) AS video_count,
		       COALESCE(GROUP_CONCAT(DISTINCT date(COALESCE(vf.start_time, ''))), ''),
		       SUM(CASE WHEN t.status = 'pending' THEN 1 ELSE 0 END),
		       SUM(CASE WHEN t.status = 'processing' THEN 1 ELSE 0 END),
		       SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END),
		       SUM(CASE WHEN t.status = 'error' THEN 1 ELSE 0 END)
		`+filterSQL+`
		GROUP BY vf.camera_id, c.name
		ORDER BY MAX(t.created_at) DESC, vf.camera_id DESC
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}

	items := []AnalysisTaskSummary{}
	for rows.Next() {
		var item AnalysisTaskSummary
		var datesRaw string
		var pending, processing, done, errorCount int
		if err := rows.Scan(&item.CameraID, &item.CameraName, &item.TaskCount, &item.VideoCount, &datesRaw, &pending, &processing, &done, &errorCount); err != nil {
			return nil, err
		}
		item.Dates = splitCSVNonEmpty(datesRaw)
		item.StatusCounts = map[string]int{
			"pending":    pending,
			"processing": processing,
			"done":       done,
			"error":      errorCount,
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		latest, err := d.getLatestTaskForCameraLocked(items[i].CameraID, status, date)
		if err != nil {
			return nil, err
		}
		items[i].LatestTask = latest
	}
	if items == nil {
		items = []AnalysisTaskSummary{}
	}
	return &AnalysisTaskSummaryPage{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (d *Database) getLatestTaskForCameraLocked(cameraID int, status string, date string) (*AnalysisTaskResult, error) {
	row := d.conn.QueryRow(`
		SELECT t.id, t.video_file_id, vf.camera_id, COALESCE(c.name, ''), COALESCE(vf.file_path, ''),
		       COALESCE(vf.file_name, ''), COALESCE(vf.start_time, ''), COALESCE(t.task_type, ''), COALESCE(t.status, ''),
		       COALESCE(t.priority, 0), COALESCE(t.retry_count, 0), COALESCE(t.error_message, ''),
		       COALESCE(t.created_at, ''), COALESCE(t.started_at, ''), COALESCE(t.completed_at, ''),
		       COALESCE(t.performance_json, '')
		FROM analysis_tasks t
		LEFT JOIN video_files vf ON t.video_file_id = vf.id
		LEFT JOIN cameras c ON vf.camera_id = c.id
		WHERE vf.camera_id = ?
		  AND (? = '' OR t.status = ?)
		  AND (? = '' OR date(COALESCE(vf.start_time, '')) = ?)
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT 1`, cameraID, status, status, date, date)
	var item AnalysisTaskResult
	var performanceJSON string
	if err := row.Scan(
		&item.ID, &item.VideoFileID, &item.CameraID, &item.CameraName, &item.FilePath,
		&item.FileName, &item.VideoStartTime, &item.TaskType, &item.Status, &item.Priority, &item.RetryCount,
		&item.ErrorMessage, &item.CreatedAt, &item.StartedAt, &item.CompletedAt, &performanceJSON,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if performanceJSON != "" {
		var performance map[string]any
		if err := json.Unmarshal([]byte(performanceJSON), &performance); err == nil {
			item.Performance = performance
		}
	}
	return &item, nil
}

func splitCSVNonEmpty(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	sort.Strings(out)
	return out
}

func sqlPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}

func (d *Database) ListVideoFilesForCameraDates(cameraIDs []int, dates []string) ([]VideoFile, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if len(cameraIDs) == 0 || len(dates) == 0 {
		return []VideoFile{}, nil
	}

	args := make([]any, 0, len(cameraIDs)+len(dates))
	for _, cameraID := range cameraIDs {
		args = append(args, cameraID)
	}
	for _, date := range dates {
		args = append(args, date)
	}

	query := fmt.Sprintf(`
		SELECT id, root_id, camera_id, file_path, file_name, COALESCE(start_time,''), COALESCE(end_time,''),
		       COALESCE(duration_sec,0), file_size, status, analyzed_frames,
		       total_frames_estimate, COALESCE(last_analyzed_offset,0), COALESCE(created_at,'')
		FROM video_files
		WHERE camera_id IN (%s)
		  AND date(COALESCE(start_time, '')) IN (%s)
		ORDER BY camera_id, start_time, id`,
		sqlPlaceholders(len(cameraIDs)),
		sqlPlaceholders(len(dates)),
	)

	rows, err := d.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]VideoFile, 0)
	for rows.Next() {
		var item VideoFile
		if err := rows.Scan(
			&item.ID, &item.RootID, &item.CameraID, &item.FilePath, &item.FileName, &item.StartTime,
			&item.EndTime, &item.DurationSec, &item.FileSize, &item.Status,
			&item.AnalyzedFrames, &item.TotalFramesEstimate, &item.LastAnalyzedOffset, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if items == nil {
		items = []VideoFile{}
	}
	return items, nil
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

// InsertVideoFile inserts or reuses a video file record for the same camera and path.
func (d *Database) InsertVideoFile(vf *VideoFile) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	_, err := d.conn.Exec(`
		INSERT OR IGNORE INTO video_files (root_id, camera_id, file_path, file_name, start_time, duration_sec, file_size, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		vf.RootID, vf.CameraID, vf.FilePath, vf.FileName, vf.StartTime, vf.DurationSec, vf.FileSize, vf.Status)
	if err != nil {
		return err
	}
	return d.conn.QueryRow(`
		SELECT id, root_id, camera_id, file_path, file_name, COALESCE(start_time,''), COALESCE(end_time,''),
		       COALESCE(duration_sec,0), file_size, status, analyzed_frames,
		       total_frames_estimate, COALESCE(last_analyzed_offset,0), COALESCE(created_at,'')
		FROM video_files
		WHERE camera_id = ? AND file_path = ?`,
		vf.CameraID, vf.FilePath,
	).Scan(&vf.ID, &vf.RootID, &vf.CameraID, &vf.FilePath, &vf.FileName, &vf.StartTime,
		&vf.EndTime, &vf.DurationSec, &vf.FileSize, &vf.Status,
		&vf.AnalyzedFrames, &vf.TotalFramesEstimate, &vf.LastAnalyzedOffset, &vf.CreatedAt)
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

// ClaimNextPendingTask atomically moves one pending task to processing and returns it.
func (d *Database) ClaimNextPendingTask() (*AnalysisTaskClaim, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var task AnalysisTaskClaim
	err = tx.QueryRow(`
		SELECT id, video_file_id, task_type, status, created_at
		FROM analysis_tasks
		WHERE status = 'pending'
		ORDER BY priority, created_at, id
		LIMIT 1`).Scan(&task.ID, &task.VideoFileID, &task.TaskType, &task.Status, &task.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	res, err := tx.Exec(`
		UPDATE analysis_tasks
		SET status = 'processing',
		    error_message = '',
		    started_at = COALESCE(started_at, datetime('now')),
		    completed_at = NULL
		WHERE id = ? AND status = 'pending'`, task.ID)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	task.Status = "processing"
	return &task, nil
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
		if err := clearVideoAnalysisOutputsTx(tx, task.videoFileID, true); err != nil {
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
// does not already have a task of the same type. Explicit reruns use the
// rerun path, so scanner/watch indexing stays idempotent for existing videos.
func (d *Database) EnsureAnalysisTask(videoFileID int, taskType string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	var count int
	if err := d.conn.QueryRow(
		"SELECT COUNT(*) FROM analysis_tasks WHERE video_file_id = ? AND task_type = ?",
		videoFileID, taskType,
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

func rerunVideoFileTx(tx *sql.Tx, videoFileID int) (int, int, string, error) {
	var cameraID int
	var startTime string
	var endTime string
	var durationSec float64
	if err := tx.QueryRow(`
		SELECT vf.camera_id, COALESCE(vf.start_time, ''), COALESCE(vf.end_time, ''), COALESCE(vf.duration_sec, 0)
		FROM video_files vf
		WHERE vf.id = ?`, videoFileID).Scan(&cameraID, &startTime, &endTime, &durationSec); err != nil {
		return 0, 0, "", err
	}

	_ = endTime
	_ = durationSec
	if err := clearVideoAnalysisOutputsTx(tx, videoFileID, true); err != nil {
		return 0, 0, "", err
	}
	summaryDate := ""
	if len(startTime) >= len("2006-01-02") {
		summaryDate = startTime[:len("2006-01-02")]
		if _, err := tx.Exec("DELETE FROM summaries WHERE date = ? AND camera_id = ?", summaryDate, cameraID); err != nil {
			return 0, 0, "", err
		}
	}
	if _, err := tx.Exec(`
		UPDATE video_files
		SET status = 'pending', analyzed_frames = 0, last_analyzed_offset = 0
		WHERE id = ?`, videoFileID); err != nil {
		return 0, 0, "", err
	}
	if _, err := tx.Exec("DELETE FROM analysis_tasks WHERE video_file_id = ?", videoFileID); err != nil {
		return 0, 0, "", err
	}
	res, err := tx.Exec("INSERT INTO analysis_tasks (video_file_id, task_type, status) VALUES (?, 'analyze', 'pending')", videoFileID)
	if err != nil {
		return 0, 0, "", err
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return 0, 0, "", err
	}
	return int(newID), cameraID, summaryDate, nil
}

func clearVideoAnalysisOutputsTx(tx *sql.Tx, videoFileID int, includeLegacyEvents bool) error {
	var cameraID int
	var startTime string
	var endTime string
	var durationSec float64
	if err := tx.QueryRow(`
		SELECT camera_id, COALESCE(start_time, ''), COALESCE(end_time, ''), COALESCE(duration_sec, 0)
		FROM video_files
		WHERE id = ?`, videoFileID).Scan(&cameraID, &startTime, &endTime, &durationSec); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM events WHERE video_file_id = ?", videoFileID); err != nil {
		return err
	}
	if includeLegacyEvents {
		detectionIDs := map[int]struct{}{}
		rows, err := tx.Query("SELECT id FROM detections WHERE video_file_id = ?", videoFileID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			detectionIDs[id] = struct{}{}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		eventIDs, err := eventIDsReferencingDetections(tx, detectionIDs)
		if err != nil {
			return err
		}
		for _, eventID := range eventIDs {
			if _, err := tx.Exec("DELETE FROM events WHERE id = ?", eventID); err != nil {
				return err
			}
		}
		if startTime != "" {
			eventEndTime := endTime
			if eventEndTime == "" && durationSec > 0 {
				if parsed, err := time.Parse(time.RFC3339, startTime); err == nil {
					eventEndTime = parsed.Add(time.Duration(durationSec * float64(time.Second))).Format(time.RFC3339)
				}
			}
			if eventEndTime == "" {
				if err := tx.QueryRow(
					"SELECT COALESCE(MAX(timestamp), '') FROM detections WHERE video_file_id = ?",
					videoFileID,
				).Scan(&eventEndTime); err != nil {
					return err
				}
			}
			if eventEndTime != "" {
				if _, err := tx.Exec(
					`DELETE FROM events
					 WHERE COALESCE(video_file_id, 0) = 0
					   AND camera_id = ?
					   AND start_time >= ?
					   AND start_time <= ?`,
					cameraID, startTime, eventEndTime,
				); err != nil {
					return err
				}
			}
		}
	}
	if _, err := tx.Exec("DELETE FROM detections WHERE video_file_id = ?", videoFileID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM identity_appearances WHERE video_file_id = ?", videoFileID); err != nil {
		return err
	}
	if len(startTime) >= len("2006-01-02") {
		if _, err := tx.Exec("DELETE FROM summaries WHERE date = ? AND camera_id = ?", startTime[:len("2006-01-02")], cameraID); err != nil {
			return err
		}
	}
	return nil
}

func (d *Database) RerunAnalysisVideoFile(videoFileID int) (int, int, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return 0, 0, "", err
	}
	defer tx.Rollback()

	newID, cameraID, summaryDate, err := rerunVideoFileTx(tx, videoFileID)
	if err != nil {
		return 0, 0, "", err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, "", err
	}
	return newID, cameraID, summaryDate, nil
}

// RerunAnalysisTask clears analysis outputs for the task's video and creates a
// fresh pending task. It returns the new task id.
func (d *Database) RerunAnalysisTask(taskID int) (int, error) {
	d.mu.RLock()
	var videoFileID int
	err := d.conn.QueryRow("SELECT video_file_id FROM analysis_tasks WHERE id = ?", taskID).Scan(&videoFileID)
	d.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	newTaskID, _, _, err := d.RerunAnalysisVideoFile(videoFileID)
	if err != nil {
		return 0, err
	}
	return newTaskID, nil
}

// ReaggregateAnalysisTask rebuilds face/body identities and appearances for the
// task's video using the latest clustering settings, without re-running model
// inference or deleting detections/events.
func (d *Database) ReaggregateVideoFile(videoFileID int) (int, int, string, error) {
	d.mu.RLock()
	var cameraID int
	var startTime string
	err := d.conn.QueryRow(`
		SELECT vf.camera_id, COALESCE(vf.start_time, '')
		FROM video_files vf
		WHERE vf.id = ?`, videoFileID).Scan(&cameraID, &startTime)
	d.mu.RUnlock()
	if err != nil {
		return 0, 0, "", err
	}

	faceSettings := d.GetFaceClusterSettings()
	bodySettings := d.GetBodyClusterSettings()
	if err := d.ReclusterFacesForVideo(videoFileID, faceSettings); err != nil {
		return 0, 0, "", err
	}
	if err := d.ReclusterBodiesForVideo(videoFileID, bodySettings); err != nil {
		return 0, 0, "", err
	}
	if err := d.RebuildIdentityAppearancesForVideo(videoFileID, 10); err != nil {
		return 0, 0, "", err
	}

	summaryDate := ""
	if len(startTime) >= len("2006-01-02") {
		summaryDate = startTime[:len("2006-01-02")]
	}
	return videoFileID, cameraID, summaryDate, nil
}

func (d *Database) ReaggregateAnalysisTask(taskID int) (int, int, string, error) {
	d.mu.RLock()
	var videoFileID int
	err := d.conn.QueryRow("SELECT video_file_id FROM analysis_tasks WHERE id = ?", taskID).Scan(&videoFileID)
	d.mu.RUnlock()
	if err != nil {
		return 0, 0, "", err
	}
	return d.ReaggregateVideoFile(videoFileID)
}

func eventIDsReferencingDetections(tx *sql.Tx, detectionIDs map[int]struct{}) ([]int, error) {
	if len(detectionIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query("SELECT id, COALESCE(detection_ids, '[]') FROM events")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var eventID int
		var raw string
		if err := rows.Scan(&eventID, &raw); err != nil {
			return nil, err
		}
		var refs []int
		if err := json.Unmarshal([]byte(raw), &refs); err != nil {
			continue
		}
		for _, ref := range refs {
			if _, ok := detectionIDs[ref]; ok {
				ids = append(ids, eventID)
				break
			}
		}
	}
	return ids, nil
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

	return insertDetectionExec(d.conn, det)
}

func (d *Database) InsertDetections(detections []*Detection) error {
	if len(detections) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.conn.Begin()
	if err != nil {
		return err
	}
	for _, det := range detections {
		if err := insertDetectionExec(tx, det); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

type detectionExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertDetectionExec(exec detectionExecer, det *Detection) error {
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

	res, err := exec.Exec(`
		INSERT INTO detections (video_file_id, camera_id, timestamp, frame_offset_sec,
		                        detection_type, bbox, confidence, person_id, face_embedding, body_identity_id, body_embedding, body_match_confidence, pose_keypoints, thumbnail_path)
		VALUES (?, ?, `+timestampExpr+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		det.ID = int(id)
	}
	return nil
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
	assignedPoints := map[int]bool{}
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
			assignedPoints[pointID] = true
		}
	}
	candidateClusters := dbscanEmbeddings(embeddings, settings.ClusterDistanceThreshold, 1)
	for _, cluster := range candidateClusters {
		if cluster.Label < 0 {
			continue
		}
		pointIDs := make([]int, 0, len(cluster.PointIDs))
		for _, pointID := range cluster.PointIDs {
			if !assignedPoints[pointID] {
				pointIDs = append(pointIDs, pointID)
			}
		}
		if len(pointIDs) == 0 {
			continue
		}
		representative := bestFaceClusterDetection(detections, pointIDs)
		clusterEmbedding := averageFaceEmbedding(detections, pointIDs)
		if len(clusterEmbedding) == 0 {
			clusterEmbedding = representative.Embedding
		}
		personID, err := d.matchOrCreateFacePersonTx(tx, clusterEmbedding, representative.ThumbnailPath, settings.ClusterDistanceThreshold)
		if err != nil {
			return err
		}
		for _, pointID := range pointIDs {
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
	assignedPoints := map[int]bool{}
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
			assignedPoints[pointID] = true
		}
	}
	candidateClusters := dbscanEmbeddings(embeddings, settings.ClusterDistanceThreshold, 1)
	for _, cluster := range candidateClusters {
		if cluster.Label < 0 {
			continue
		}
		pointIDs := make([]int, 0, len(cluster.PointIDs))
		for _, pointID := range cluster.PointIDs {
			if !assignedPoints[pointID] {
				pointIDs = append(pointIDs, pointID)
			}
		}
		if len(pointIDs) == 0 {
			continue
		}
		representative := bestBodyClusterDetection(detections, pointIDs)
		clusterEmbedding := averageBodyEmbedding(detections, pointIDs)
		if len(clusterEmbedding) == 0 {
			clusterEmbedding = representative.Embedding
		}
		bodyID, score, err := d.matchOrCreateBodyIdentityTx(tx, clusterEmbedding, representative.ThumbnailPath, settings.ClusterDistanceThreshold)
		if err != nil {
			return err
		}
		for _, pointID := range pointIDs {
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

// CompleteVideoFileAnalysis marks a video as analyzed and records final progress.
func (d *Database) CompleteVideoFileAnalysis(id int, analyzedFrames int, offset float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec(
		`UPDATE video_files
		SET status = 'done',
		    analyzed_frames = ?,
		    last_analyzed_offset = ?,
		    duration_sec = CASE WHEN COALESCE(duration_sec, 0) <= 0 THEN ? ELSE duration_sec END
		WHERE id = ?`,
		analyzedFrames, offset, offset, id,
	)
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
func (d *Database) UpdateAnalysisTaskStatus(id int, status string, errMsg string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var (
		result sql.Result
		err    error
	)
	switch status {
	case "processing":
		result, err = d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, started_at = COALESCE(started_at, datetime('now')), completed_at = NULL WHERE id = ?", status, errMsg, id)
	case "done", "error":
		result, err = d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, completed_at = datetime('now') WHERE id = ?", status, errMsg, id)
	default:
		result, err = d.conn.Exec("UPDATE analysis_tasks SET status = ?, error_message = ?, started_at = NULL, completed_at = NULL WHERE id = ?", status, errMsg, id)
	}
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (d *Database) UpdateAnalysisTaskPerformance(id int, performanceJSON string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("UPDATE analysis_tasks SET performance_json = ? WHERE id = ?", performanceJSON, id)
	return err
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
	if event.BBox == "" {
		event.BBox = "[]"
	}
	if event.EvidenceJSON == "" {
		event.EvidenceJSON = "{}"
	}
	if event.ReviewStatus == "" {
		event.ReviewStatus = "unreviewed"
	}
	res, err := d.conn.Exec(`
		INSERT INTO events (video_file_id, camera_id, event_type, severity, start_time, end_time, person_ids, detection_ids, bbox, confidence, snapshot_path, reviewed, evidence_json, review_status, rule_version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.VideoFileID, event.CameraID, event.EventType, event.Severity, event.StartTime, event.EndTime,
		event.PersonIDs, event.DetectionIDs, event.BBox, event.Confidence, event.SnapshotPath, event.Reviewed,
		event.EvidenceJSON, event.ReviewStatus, event.RuleVersion)
	if err == nil {
		if id, idErr := res.LastInsertId(); idErr == nil {
			event.ID = int(id)
		}
	}
	return err
}

func (d *Database) DeleteEventsForVideo(videoFileID int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec("DELETE FROM events WHERE video_file_id = ?", videoFileID)
	return err
}

func (d *Database) GetDangerObservationsForVideo(videoFileID int) ([]DangerObservation, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.conn.Query(`
		SELECT d.id,
		       d.video_file_id,
		       d.camera_id,
		       COALESCE(d.timestamp, ''),
		       COALESCE(d.frame_offset_sec, 0),
		       COALESCE(d.bbox, '[]'),
		       COALESCE(d.confidence, 0),
		       COALESCE(d.body_identity_id, 0),
		       COALESCE(b.linked_face_person_id, 0),
		       COALESCE(NULLIF(p.category, ''), NULLIF(b.category, ''), 'unknown'),
		       COALESCE(d.thumbnail_path, '')
		FROM detections d
		LEFT JOIN body_identities b ON d.body_identity_id = b.id AND COALESCE(b.is_merged, 0) = 0
		LEFT JOIN persons p ON b.linked_face_person_id = p.id AND COALESCE(p.is_merged, 0) = 0
		WHERE d.video_file_id = ? AND d.detection_type = 'person'
		ORDER BY d.frame_offset_sec, d.id`, videoFileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	observations := make([]DangerObservation, 0)
	for rows.Next() {
		var obs DangerObservation
		if err := rows.Scan(
			&obs.DetectionID,
			&obs.VideoFileID,
			&obs.CameraID,
			&obs.Timestamp,
			&obs.FrameOffsetSec,
			&obs.BBox,
			&obs.Confidence,
			&obs.BodyIdentityID,
			&obs.LinkedPersonID,
			&obs.Category,
			&obs.ThumbnailPath,
		); err != nil {
			return nil, err
		}
		observations = append(observations, obs)
	}
	return observations, rows.Err()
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
		"fps":                                1,
		"frame_interval_sec":                 1,
		"frame_extraction_mode":              "fps",
		"seek_batch_size":                    4,
		"summary_time":                       "08:00",
		"detection_confidence":               0.5,
		"face_confidence":                    0.65,
		"face_min_cluster_samples":           5,
		"face_cluster_distance_threshold":    0.42,
		"body_confidence":                    0.45,
		"body_min_cluster_samples":           4,
		"body_cluster_distance_threshold":    0.28,
		"danger_zone_confidence":             0.85,
		"fall_aspect_ratio_threshold":        1.5,
		"fall_confidence":                    0.65,
		"child_alone_confidence":             0.8,
		"stranger_near_child_distance_ratio": 0.15,
		"stranger_near_child_confidence":     0.7,
		"danger_min_event_frames":            2,
		"danger_fall_min_duration_sec":       3,
		"danger_zone_min_duration_sec":       1,
		"danger_still_min_duration_sec":      60,
		"inference_backend_mode":             "auto",
		"inference_gpu_device_id":            "",
		"inference_gpu_device_name":          "",
		"max_gpu_workers":                    1,
		"retention_days":                     90,
		"thumbnail_retention":                30,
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

func (d *Database) GetDangerRuleSettings() DangerRuleSettings {
	settings, err := d.GetSettings()
	if err != nil {
		return DangerRuleSettings{
			DangerZoneConfidence:           0.85,
			FallAspectRatioThreshold:       1.5,
			FallConfidence:                 0.65,
			ChildAloneConfidence:           0.8,
			StrangerNearChildDistanceRatio: 0.15,
			StrangerNearChildConfidence:    0.7,
		}
	}
	return DangerRuleSettings{
		DangerZoneConfidence:           floatValue(settings["danger_zone_confidence"], 0.85),
		FallAspectRatioThreshold:       floatValue(settings["fall_aspect_ratio_threshold"], 1.5),
		FallConfidence:                 floatValue(settings["fall_confidence"], 0.65),
		ChildAloneConfidence:           floatValue(settings["child_alone_confidence"], 0.8),
		StrangerNearChildDistanceRatio: floatValue(settings["stranger_near_child_distance_ratio"], 0.15),
		StrangerNearChildConfidence:    floatValue(settings["stranger_near_child_confidence"], 0.7),
		DangerMinEventFrames:           intValue(settings["danger_min_event_frames"], 2),
		DangerFallMinDurationSec:       floatValue(settings["danger_fall_min_duration_sec"], 3),
		DangerZoneMinDurationSec:       floatValue(settings["danger_zone_min_duration_sec"], 1),
		DangerStillMinDurationSec:      floatValue(settings["danger_still_min_duration_sec"], 60),
	}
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
	rows, err := d.conn.Query("SELECT id, label, category, face_embedding, thumbnail_path, face_count, is_merged, created_at FROM persons WHERE face_embedding IS NOT NULL AND COALESCE(is_merged, 0) = 0")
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
