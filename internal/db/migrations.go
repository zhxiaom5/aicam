package db

const schema = `
CREATE TABLE IF NOT EXISTS cameras (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    root_id INTEGER DEFAULT 0,
    ss_camera_id INTEGER,
    name TEXT NOT NULL,
    source_path TEXT DEFAULT '',
    rtsp_url TEXT DEFAULT '',
    enabled INTEGER DEFAULT 1,
    config TEXT DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS video_roots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    path TEXT NOT NULL UNIQUE,
    enabled INTEGER DEFAULT 1,
    watch_enabled INTEGER DEFAULT 0,
    last_scan_at TEXT DEFAULT '',
    last_error TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS app_config (
    id INTEGER PRIMARY KEY DEFAULT 1,
    config TEXT NOT NULL DEFAULT '{}',
    updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS video_files (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    root_id INTEGER DEFAULT 0,
    camera_id INTEGER NOT NULL,
    file_path TEXT NOT NULL,
    file_name TEXT NOT NULL,
    start_time TEXT,
    end_time TEXT,
    duration_sec REAL DEFAULT 0,
    file_size INTEGER DEFAULT 0,
    status TEXT DEFAULT 'pending',
    analyzed_frames INTEGER DEFAULT 0,
    total_frames_estimate INTEGER DEFAULT 0,
    last_analyzed_offset REAL DEFAULT 0,
    created_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS persons (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    label TEXT NOT NULL,
    category TEXT DEFAULT 'unknown',
    face_embedding BLOB,
    thumbnail_path TEXT DEFAULT '',
    face_count INTEGER DEFAULT 0,
    is_merged INTEGER DEFAULT 0,
    created_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS body_identities (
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
);

CREATE TABLE IF NOT EXISTS detections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video_file_id INTEGER NOT NULL,
    camera_id INTEGER NOT NULL,
    timestamp TEXT,
    frame_offset_sec REAL DEFAULT 0,
    detection_type TEXT DEFAULT 'person',
    bbox TEXT DEFAULT '[]',
    confidence REAL DEFAULT 0,
    person_id INTEGER,
    face_embedding BLOB,
    body_identity_id INTEGER,
    body_embedding BLOB,
    body_match_confidence REAL DEFAULT 0,
    pose_keypoints TEXT DEFAULT '[]',
    thumbnail_path TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS identity_appearances (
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
);

CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video_file_id INTEGER DEFAULT 0,
    camera_id INTEGER NOT NULL,
    event_type TEXT NOT NULL,
    severity TEXT DEFAULT 'low',
    start_time TEXT,
    end_time TEXT,
    person_ids TEXT DEFAULT '[]',
    detection_ids TEXT DEFAULT '[]',
    bbox TEXT DEFAULT '[]',
    confidence REAL DEFAULT 0,
    snapshot_path TEXT DEFAULT '',
    reviewed INTEGER DEFAULT 0,
    evidence_json TEXT DEFAULT '{}',
    review_status TEXT DEFAULT 'unreviewed',
    rule_version TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS summaries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date TEXT NOT NULL,
    camera_id INTEGER,
    content TEXT DEFAULT '{}',
    generated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS analysis_tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video_file_id INTEGER NOT NULL,
    task_type TEXT DEFAULT 'analyze',
    status TEXT DEFAULT 'pending',
    priority INTEGER DEFAULT 0,
    retry_count INTEGER DEFAULT 0,
    error_message TEXT DEFAULT '',
    created_at TEXT DEFAULT (datetime('now')),
    started_at TEXT,
    completed_at TEXT,
    performance_json TEXT DEFAULT ''
);

`
