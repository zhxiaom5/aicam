package db

import "time"

type Camera struct {
	ID         int    `json:"id"`
	RootID     int    `json:"root_id"`
	SSCameraID int    `json:"ss_camera_id"`
	Name       string `json:"name"`
	SourcePath string `json:"source_path"`
	RTSPURL    string `json:"rtsp_url"`
	Enabled    bool   `json:"enabled"`
	Config     string `json:"config"`
}

type DeleteCameraResult struct {
	CameraID      int `json:"camera_id"`
	VideoFiles    int `json:"video_files"`
	Tasks         int `json:"tasks"`
	Detections    int `json:"detections"`
	Appearances   int `json:"appearances"`
	Events        int `json:"events"`
	Summaries     int `json:"summaries"`
	OrphanPersons int `json:"orphan_persons"`
	OrphanBodies  int `json:"orphan_bodies"`
}

type VideoRoot struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	Path         string  `json:"path"`
	Enabled      bool    `json:"enabled"`
	WatchEnabled bool    `json:"watch_enabled"`
	LastScanAt   string  `json:"last_scan_at"`
	LastError    *string `json:"last_error"`
}

type VideoFile struct {
	ID                  int     `json:"id"`
	RootID              int     `json:"root_id"`
	CameraID            int     `json:"camera_id"`
	FilePath            string  `json:"file_path"`
	FileName            string  `json:"file_name"`
	StartTime           string  `json:"start_time"`
	EndTime             string  `json:"end_time"`
	DurationSec         float64 `json:"duration_sec"`
	FileSize            int64   `json:"file_size"`
	Status              string  `json:"status"`
	AnalyzedFrames      int     `json:"analyzed_frames"`
	TotalFramesEstimate int     `json:"total_frames_estimate"`
	LastAnalyzedOffset  float64 `json:"last_analyzed_offset"`
	CreatedAt           string  `json:"created_at"`
}

type Person struct {
	ID            int    `json:"id"`
	Label         string `json:"label"`
	Category      string `json:"category"`
	FaceEmbedding []byte `json:"-"`
	ThumbnailPath string `json:"thumbnail_path"`
	FaceCount     int    `json:"face_count"`
	IsMerged      bool   `json:"is_merged"`
	CreatedAt     string `json:"created_at"`
}

type BodyIdentity struct {
	ID                      int    `json:"id"`
	Label                   string `json:"label"`
	Category                string `json:"category"`
	RepresentativeEmbedding []byte `json:"-"`
	ThumbnailPath           string `json:"thumbnail_path"`
	AppearanceCount         int    `json:"appearance_count"`
	LinkedFacePersonID      *int   `json:"linked_face_person_id"`
	LinkedFaceLabel         string `json:"linked_face_label"`
	LinkStatus              string `json:"link_status"`
	IsMerged                bool   `json:"is_merged"`
	CreatedAt               string `json:"created_at"`
}

type Detection struct {
	ID                  int     `json:"id"`
	VideoFileID         int     `json:"video_file_id"`
	CameraID            int     `json:"camera_id"`
	Timestamp           string  `json:"timestamp"`
	FrameOffsetSec      float64 `json:"frame_offset_sec"`
	DetectionType       string  `json:"detection_type"`
	BBox                string  `json:"bbox"`
	Confidence          float64 `json:"confidence"`
	PersonID            *int    `json:"person_id"`
	FaceEmbedding       []byte  `json:"-"`
	BodyIdentityID      *int    `json:"body_identity_id"`
	BodyEmbedding       []byte  `json:"-"`
	BodyMatchConfidence float64 `json:"body_match_confidence"`
	PoseKeypoints       string  `json:"pose_keypoints"`
	ThumbnailPath       string  `json:"thumbnail_path"`
}

type FaceClusterSettings struct {
	ConfidenceThreshold      float64 `json:"face_confidence"`
	MinClusterSamples        int     `json:"face_min_cluster_samples"`
	ClusterDistanceThreshold float64 `json:"face_cluster_distance_threshold"`
}

type BodyClusterSettings struct {
	ConfidenceThreshold      float64 `json:"body_confidence"`
	MinClusterSamples        int     `json:"body_min_cluster_samples"`
	ClusterDistanceThreshold float64 `json:"body_cluster_distance_threshold"`
}

type DangerRuleSettings struct {
	DangerZoneConfidence           float64 `json:"danger_zone_confidence"`
	FallAspectRatioThreshold       float64 `json:"fall_aspect_ratio_threshold"`
	FallConfidence                 float64 `json:"fall_confidence"`
	ChildAloneConfidence           float64 `json:"child_alone_confidence"`
	StrangerNearChildDistanceRatio float64 `json:"stranger_near_child_distance_ratio"`
	StrangerNearChildConfidence    float64 `json:"stranger_near_child_confidence"`
	DangerMinEventFrames           int     `json:"danger_min_event_frames"`
	DangerFallMinDurationSec       float64 `json:"danger_fall_min_duration_sec"`
	DangerZoneMinDurationSec       float64 `json:"danger_zone_min_duration_sec"`
	DangerStillMinDurationSec      float64 `json:"danger_still_min_duration_sec"`
}

type IdentityAppearance struct {
	ID              int     `json:"id"`
	IdentityType    string  `json:"identity_type"`
	PersonID        *int    `json:"person_id,omitempty"`
	BodyIdentityID  *int    `json:"body_identity_id,omitempty"`
	VideoFileID     int     `json:"video_file_id"`
	CameraID        int     `json:"camera_id"`
	StartTime       string  `json:"start_time"`
	EndTime         string  `json:"end_time"`
	StartOffsetSec  float64 `json:"start_offset_sec"`
	EndOffsetSec    float64 `json:"end_offset_sec"`
	DurationSec     float64 `json:"duration_sec"`
	DetectionCount  int     `json:"detection_count"`
	BestDetectionID *int    `json:"best_detection_id,omitempty"`
	Confidence      float64 `json:"confidence"`
	ThumbnailPath   string  `json:"thumbnail_path"`
	CreatedAt       string  `json:"created_at"`
}

type Event struct {
	ID           int     `json:"id"`
	VideoFileID  int     `json:"video_file_id"`
	CameraID     int     `json:"camera_id"`
	EventType    string  `json:"event_type"`
	Severity     string  `json:"severity"`
	StartTime    string  `json:"start_time"`
	EndTime      string  `json:"end_time"`
	PersonIDs    string  `json:"person_ids"`
	DetectionIDs string  `json:"detection_ids"`
	BBox         string  `json:"bbox"`
	Confidence   float64 `json:"confidence"`
	SnapshotPath string  `json:"snapshot_path"`
	Reviewed     bool    `json:"reviewed"`
	EvidenceJSON string  `json:"evidence_json"`
	ReviewStatus string  `json:"review_status"`
	RuleVersion  string  `json:"rule_version"`
}

type DangerObservation struct {
	DetectionID    int
	VideoFileID    int
	CameraID       int
	Timestamp      string
	FrameOffsetSec float64
	BBox           string
	Confidence     float64
	BodyIdentityID int
	LinkedPersonID int
	Category       string
	ThumbnailPath  string
}

type DailySummary struct {
	ID          int    `json:"id"`
	Date        string `json:"date"`
	CameraID    *int   `json:"camera_id"`
	Content     string `json:"content"`
	GeneratedAt string `json:"generated_at"`
}

// API response types
type PersonFace struct {
	ID             int     `json:"id"`
	Timestamp      string  `json:"timestamp"`
	FrameOffsetSec float64 `json:"frame_offset_sec"`
	ThumbnailPath  string  `json:"thumbnail_path"`
	Confidence     float64 `json:"confidence"`
	CameraName     string  `json:"camera_name"`
}

type SearchResult struct {
	ID                     int       `json:"id"`
	AppearanceID           int       `json:"appearance_id,omitempty"`
	RawDetectionID         int       `json:"raw_detection_id,omitempty"`
	VideoFileID            int       `json:"video_file_id"`
	CameraID               int       `json:"camera_id,omitempty"`
	CameraName             string    `json:"camera_name"`
	Timestamp              string    `json:"timestamp"`
	StartTime              string    `json:"start_time,omitempty"`
	EndTime                string    `json:"end_time,omitempty"`
	VideoFile              string    `json:"video_file"`
	FileName               string    `json:"file_name"`
	FrameOffsetSec         float64   `json:"frame_offset_sec"`
	StartOffsetSec         float64   `json:"start_offset_sec,omitempty"`
	EndOffsetSec           float64   `json:"end_offset_sec,omitempty"`
	DurationSec            float64   `json:"duration_sec,omitempty"`
	DetectionCount         int       `json:"detection_count,omitempty"`
	Confidence             float64   `json:"confidence"`
	ThumbnailURL           string    `json:"thumbnail_url"`
	BBox                   []float64 `json:"bbox,omitempty"`
	PersonLabel            string    `json:"person_label"`
	IdentityLabel          string    `json:"identity_label"`
	IdentityType           string    `json:"identity_type"`
	ClusteredIdentityID    *int      `json:"clustered_identity_id,omitempty"`
	ClusteredIdentityLabel string    `json:"clustered_identity_label,omitempty"`
	LinkedFacePersonID     *int      `json:"linked_face_person_id,omitempty"`
	LinkedFaceLabel        string    `json:"linked_face_label,omitempty"`
	Status                 string    `json:"status"`
	Raw                    bool      `json:"raw,omitempty"`
	EventID                int       `json:"event_id,omitempty"`
	EventType              string    `json:"event_type,omitempty"`
	Severity               string    `json:"severity,omitempty"`
	Reviewed               bool      `json:"reviewed,omitempty"`
	PersonLabels           []string  `json:"person_labels,omitempty"`
}

type PersonResult struct {
	PersonID     int    `json:"person_id"`
	Label        string `json:"label"`
	Category     string `json:"category"`
	Appearances  int    `json:"appearances"`
	FirstSeen    string `json:"first_seen"`
	LastSeen     string `json:"last_seen"`
	ThumbnailURL string `json:"thumbnail_url"`
}

type EventResult struct {
	ID             int      `json:"id"`
	CameraID       int      `json:"camera_id"`
	CameraName     string   `json:"camera_name"`
	EventType      string   `json:"event_type"`
	Severity       string   `json:"severity"`
	StartTime      string   `json:"start_time"`
	EndTime        string   `json:"end_time"`
	PersonLabels   []string `json:"person_labels"`
	Confidence     float64  `json:"confidence"`
	SnapshotURL    string   `json:"snapshot_url"`
	Reviewed       bool     `json:"reviewed"`
	VideoFileID    int      `json:"video_file_id"`
	FileName       string   `json:"file_name"`
	FrameOffsetSec float64  `json:"frame_offset_sec"`
	StartOffsetSec float64  `json:"start_offset_sec"`
	EndOffsetSec   float64  `json:"end_offset_sec"`
	EvidenceJSON   string   `json:"evidence_json"`
	ReviewStatus   string   `json:"review_status"`
	RuleVersion    string   `json:"rule_version"`
}

type VideoOverlayBox struct {
	DetectionID int       `json:"detection_id"`
	Type        string    `json:"type"`
	Label       string    `json:"label"`
	Confidence  float64   `json:"confidence"`
	BBox        []float64 `json:"bbox"`
}

type VideoOverlayFrame struct {
	FrameOffsetSec float64           `json:"frame_offset_sec"`
	Timestamp      string            `json:"timestamp"`
	Boxes          []VideoOverlayBox `json:"boxes"`
}

type VideoOverlayTimeline struct {
	VideoFileID      int                 `json:"video_file_id"`
	Mode             string              `json:"mode"`
	SourceID         int                 `json:"source_id"`
	CoordinateWidth  int                 `json:"coordinate_width"`
	CoordinateHeight int                 `json:"coordinate_height"`
	Frames           []VideoOverlayFrame `json:"frames"`
}

type AnalysisTaskResult struct {
	ID             int    `json:"id"`
	VideoFileID    int    `json:"video_file_id"`
	CameraID       int    `json:"camera_id"`
	CameraName     string `json:"camera_name"`
	FilePath       string `json:"file_path"`
	FileName       string `json:"file_name"`
	VideoStartTime string `json:"video_start_time"`
	TaskType       string `json:"task_type"`
	Status         string `json:"status"`
	Priority       int    `json:"priority"`
	RetryCount     int    `json:"retry_count"`
	ErrorMessage   string `json:"error_message"`
	CreatedAt      string `json:"created_at"`
	StartedAt      string `json:"started_at"`
	CompletedAt    string `json:"completed_at"`
	Performance    any    `json:"performance"`
}

type AnalysisTaskPage struct {
	Items  []AnalysisTaskResult `json:"items"`
	Total  int                  `json:"total"`
	Limit  int                  `json:"limit"`
	Offset int                  `json:"offset"`
}

type AnalysisTaskClaim struct {
	ID          int
	VideoFileID int
	TaskType    string
	Status      string
	CreatedAt   string
}

type AnalysisTaskSummary struct {
	CameraID           int                 `json:"camera_id"`
	CameraName         string              `json:"camera_name"`
	TaskCount          int                 `json:"task_count"`
	VideoCount         int                 `json:"video_count"`
	Dates              []string            `json:"dates"`
	StatusCounts       map[string]int      `json:"status_counts"`
	LatestTask         *AnalysisTaskResult `json:"latest_task,omitempty"`
	PerformanceSummary map[string]any      `json:"performance_summary,omitempty"`
}

type AnalysisTaskSummaryPage struct {
	Items  []AnalysisTaskSummary `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

type SystemStatus struct {
	CPUUtilization        float64   `json:"cpu_utilization"`
	GPUUtilization        float64   `json:"gpu_utilization"`
	GPUMemoryUsed         float64   `json:"gpu_memory_used"`
	GPUMemoryTotal        float64   `json:"gpu_memory_total"`
	GPUStatsAvailable     bool      `json:"gpu_stats_available"`
	GPUStatsNote          string    `json:"gpu_stats_note"`
	QueueLength           int       `json:"queue_length"`
	CamerasTotal          int       `json:"cameras_total"`
	CamerasAnalyzing      int       `json:"cameras_analyzing"`
	TotalVideosIndexed    int       `json:"total_videos_indexed"`
	CompletedTasks        int       `json:"completed_tasks"`
	TotalPersonDetections int       `json:"total_person_detections"`
	TotalPoseDetections   int       `json:"total_pose_detections"`
	TotalFacesDetected    int       `json:"total_faces_detected"`
	TotalFaceAppearances  int       `json:"total_face_appearances"`
	TotalBodyDetections   int       `json:"total_body_detections"`
	TotalBodyAppearances  int       `json:"total_body_appearances"`
	TotalBodyIdentities   int       `json:"total_body_identities"`
	LinkedBodyIdentities  int       `json:"linked_body_identities"`
	TotalEvents           int       `json:"total_events"`
	DBSize                string    `json:"db_size"`
	StorageUsed           string    `json:"storage_used"`
	StorageTotal          string    `json:"storage_total"`
	LastError             *string   `json:"last_error"`
	Uptime                string    `json:"uptime"`
	StartTime             time.Time `json:"-"`
}
