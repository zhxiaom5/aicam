package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Database struct {
	conn      *sql.DB
	mu        sync.RWMutex
	startedAt time.Time
}

func Open(dbPath string) (*Database, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	conn, err := sql.Open("sqlite", dbPath+"?_journal_mode=WAL")
	if err != nil {
		return nil, err
	}

	conn.SetMaxOpenConns(1)

	db := &Database{conn: conn, startedAt: time.Now()}
	if err := db.migrate(); err != nil {
		return nil, err
	}
	return db, nil
}

func CloneSnapshot(sourcePath string, targetPath string) error {
	sourcePath = filepath.Clean(sourcePath)
	targetPath = filepath.Clean(targetPath)
	if sourcePath == targetPath {
		return nil
	}
	if _, err := os.Stat(sourcePath); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return err
	}
	if _, err := os.Stat(targetPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	conn, err := sql.Open("sqlite", sourcePath+"?_journal_mode=WAL")
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	quotedTarget := "'" + strings.ReplaceAll(targetPath, "'", "''") + "'"
	if _, err := conn.Exec("VACUUM INTO " + quotedTarget); err != nil {
		return err
	}
	return nil
}

func (d *Database) migrate() error {
	if _, err := d.conn.Exec(schema); err != nil {
		return err
	}

	migrations := []struct {
		table  string
		column string
		sql    string
	}{
		{"cameras", "root_id", "ALTER TABLE cameras ADD COLUMN root_id INTEGER DEFAULT 0"},
		{"cameras", "source_path", "ALTER TABLE cameras ADD COLUMN source_path TEXT DEFAULT ''"},
		{"video_files", "root_id", "ALTER TABLE video_files ADD COLUMN root_id INTEGER DEFAULT 0"},
		{"detections", "face_embedding", "ALTER TABLE detections ADD COLUMN face_embedding BLOB"},
		{"detections", "body_identity_id", "ALTER TABLE detections ADD COLUMN body_identity_id INTEGER"},
		{"detections", "body_embedding", "ALTER TABLE detections ADD COLUMN body_embedding BLOB"},
		{"detections", "body_match_confidence", "ALTER TABLE detections ADD COLUMN body_match_confidence REAL DEFAULT 0"},
		{"events", "video_file_id", "ALTER TABLE events ADD COLUMN video_file_id INTEGER DEFAULT 0"},
		{"events", "bbox", "ALTER TABLE events ADD COLUMN bbox TEXT DEFAULT '[]'"},
		{"events", "evidence_json", "ALTER TABLE events ADD COLUMN evidence_json TEXT DEFAULT '{}'"},
		{"events", "review_status", "ALTER TABLE events ADD COLUMN review_status TEXT DEFAULT 'unreviewed'"},
		{"events", "rule_version", "ALTER TABLE events ADD COLUMN rule_version TEXT DEFAULT ''"},
		{"analysis_tasks", "performance_json", "ALTER TABLE analysis_tasks ADD COLUMN performance_json TEXT DEFAULT ''"},
	}

	for _, m := range migrations {
		ok, err := d.hasColumn(m.table, m.column)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if _, err := d.conn.Exec(m.sql); err != nil {
			return err
		}
	}

	if _, err := d.conn.Exec(`CREATE TABLE IF NOT EXISTS body_identities (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		label TEXT NOT NULL,
		category TEXT DEFAULT 'unknown',
		representative_embedding BLOB,
		thumbnail_path TEXT DEFAULT '',
		appearance_count INTEGER DEFAULT 0,
		linked_face_person_id INTEGER,
		link_status TEXT DEFAULT 'unlinked',
		is_merged INTEGER DEFAULT 0,
		created_at TEXT DEFAULT (datetime('now'))
	)`); err != nil {
		return err
	}

	if _, err := d.conn.Exec(`CREATE TABLE IF NOT EXISTS identity_appearances (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		identity_type TEXT NOT NULL,
		person_id INTEGER,
		body_identity_id INTEGER,
		video_file_id INTEGER NOT NULL,
		camera_id INTEGER NOT NULL,
		start_time TEXT,
		end_time TEXT,
		start_offset_sec REAL DEFAULT 0,
		end_offset_sec REAL DEFAULT 0,
		duration_sec REAL DEFAULT 0,
		detection_count INTEGER DEFAULT 0,
		best_detection_id INTEGER,
		confidence REAL DEFAULT 0,
		thumbnail_path TEXT DEFAULT '',
		created_at TEXT DEFAULT (datetime('now'))
	)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`CREATE INDEX IF NOT EXISTS idx_identity_appearances_lookup
		ON identity_appearances(identity_type, video_file_id, camera_id, start_time)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`CREATE TEMP TABLE IF NOT EXISTS duplicate_video_file_map (
		old_id INTEGER PRIMARY KEY,
		keep_id INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`DELETE FROM duplicate_video_file_map`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`INSERT INTO duplicate_video_file_map (old_id, keep_id)
		SELECT vf.id, grouped.keep_id
		FROM video_files vf
		JOIN (
			SELECT camera_id, file_path, MIN(id) AS keep_id, COUNT(*) AS count
			FROM video_files
			GROUP BY camera_id, file_path
			HAVING count > 1
		) grouped ON grouped.camera_id = vf.camera_id AND grouped.file_path = vf.file_path
		WHERE vf.id != grouped.keep_id`); err != nil {
		return err
	}
	for _, stmt := range []string{
		`UPDATE analysis_tasks
		 SET video_file_id = (SELECT keep_id FROM duplicate_video_file_map WHERE old_id = analysis_tasks.video_file_id)
		 WHERE video_file_id IN (SELECT old_id FROM duplicate_video_file_map)`,
		`UPDATE detections
		 SET video_file_id = (SELECT keep_id FROM duplicate_video_file_map WHERE old_id = detections.video_file_id)
		 WHERE video_file_id IN (SELECT old_id FROM duplicate_video_file_map)`,
		`UPDATE identity_appearances
		 SET video_file_id = (SELECT keep_id FROM duplicate_video_file_map WHERE old_id = identity_appearances.video_file_id)
		 WHERE video_file_id IN (SELECT old_id FROM duplicate_video_file_map)`,
		`UPDATE events
		 SET video_file_id = (SELECT keep_id FROM duplicate_video_file_map WHERE old_id = events.video_file_id)
		 WHERE video_file_id IN (SELECT old_id FROM duplicate_video_file_map)`,
	} {
		if _, err := d.conn.Exec(stmt); err != nil {
			return err
		}
	}
	if _, err := d.conn.Exec(`DELETE FROM video_files
		WHERE id NOT IN (
			SELECT MIN(id)
			FROM video_files
			GROUP BY camera_id, file_path
		)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_video_files_camera_path
		ON video_files(camera_id, file_path)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`CREATE INDEX IF NOT EXISTS idx_events_video_file_id
		ON events(video_file_id)`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`DELETE FROM analysis_tasks
		WHERE status IN ('pending', 'processing')
		  AND id NOT IN (
			SELECT MIN(id)
			FROM analysis_tasks
			WHERE status IN ('pending', 'processing')
			GROUP BY video_file_id, task_type
		  )`); err != nil {
		return err
	}
	if _, err := d.conn.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_analysis_tasks_active_video_type
		ON analysis_tasks(video_file_id, task_type)
		WHERE status IN ('pending', 'processing')`); err != nil {
		return err
	}

	return nil
}

func (d *Database) Close() error {
	return d.conn.Close()
}

func (d *Database) Conn() *sql.DB {
	return d.conn
}

func (d *Database) hasColumn(table, column string) (bool, error) {
	rows, err := d.conn.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, nil
}
