package workers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/aicam/internal/db"
)

// Scheduler coordinates the analysis pipeline.
type Scheduler struct {
	db            *db.Database
	analyzer      *Analyzer
	summaryWorker *SummaryWorker
	statusClient  statusClient
	interval      time.Duration
	stopCh        chan struct{}
}

func NewScheduler(database *db.Database, analyzer *Analyzer, summaryWorker *SummaryWorker, statusClient statusClient, interval time.Duration) *Scheduler {
	return &Scheduler{
		db:            database,
		analyzer:      analyzer,
		summaryWorker: summaryWorker,
		statusClient:  statusClient,
		interval:      interval,
		stopCh:        make(chan struct{}),
	}
}

// Start begins the scheduling loop in a goroutine.
func (s *Scheduler) Start() {
	if recovered, err := s.db.ResetInterruptedAnalysisTasks(); err != nil {
		log.Printf("scheduler: recover interrupted tasks: %v", err)
	} else if recovered > 0 {
		log.Printf("scheduler: requeued %d interrupted tasks", recovered)
	}
	go s.loop()
}

// Stop signals the scheduler to stop.
func (s *Scheduler) Stop() {
	close(s.stopCh)
}

func (s *Scheduler) loop() {
	log.Printf("scheduler started (interval=%v)", s.interval)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	// Run immediately on start
	s.processPending()

	for {
		select {
		case <-ticker.C:
			s.processPending()
		case <-s.stopCh:
			log.Println("scheduler stopped")
			return
		}
	}
}

func (s *Scheduler) processPending() {
	tasks, err := s.db.GetAnalysisTasksByStatus("pending")
	if err != nil {
		log.Printf("scheduler: get pending tasks: %v", err)
		return
	}

	for _, task := range tasks {
		log.Printf("scheduler: processing task %d (video_file=%d, type=%s)",
			task.ID, task.VideoFileID, task.TaskType)

		vf, err := s.db.GetVideoFileByID(task.VideoFileID)
		if err != nil {
			log.Printf("scheduler: get video %d: %v", task.VideoFileID, err)
			s.db.UpdateAnalysisTaskStatus(task.ID, "error", fmt.Sprintf("get video: %v", err))
			continue
		}

		if err := ValidateGPUOnly(s.statusClient); err != nil {
			log.Printf("scheduler: refusing task %d: %v", task.ID, err)
			_ = s.db.UpdateVideoFileStatus(vf.ID, "error")
			s.db.UpdateAnalysisTaskStatus(task.ID, "error", err.Error())
			continue
		}

		// Update status to processing
		s.db.UpdateVideoFileStatus(vf.ID, "processing")
		s.db.UpdateAnalysisTaskStatus(task.ID, "processing", "")

		// Analyze
		start := time.Now()
		err = s.analyzer.AnalyzeVideo(vf)
		duration := time.Since(start)

		if err != nil {
			log.Printf("scheduler: analyze video %d failed after %v: %v", vf.ID, duration, err)
			s.db.UpdateVideoFileStatus(vf.ID, "error")
			s.db.UpdateAnalysisTaskStatus(task.ID, "error", err.Error())
		} else {
			log.Printf("scheduler: video %d done in %v", vf.ID, duration)
			s.db.UpdateVideoFileStatus(vf.ID, "done")
			s.db.UpdateAnalysisTaskStatus(task.ID, "done", "")
			if s.summaryWorker != nil && vf.StartTime != "" {
				date := frameTimestamp(vf.StartTime, 0)[:10]
				if _, err := s.summaryWorker.GenerateForDateRange(date, date, []int{vf.CameraID}); err != nil {
					log.Printf("scheduler: generate summary for camera %d on %s: %v", vf.CameraID, date, err)
				}
			}
		}
	}
}

// SidecarDetectClient calls the Python sidecar HTTP API for inference.
type SidecarDetectClient struct {
	baseURL string
	client  *http.Client
}

func NewSidecarDetectClient(baseURL string) *SidecarDetectClient {
	return &SidecarDetectClient{baseURL: baseURL, client: &http.Client{Timeout: 30 * time.Second}}
}

func (c *SidecarDetectClient) Detect(jpegData []byte) (*detectResponse, error) {
	resp, err := c.client.Post(c.baseURL+"/detect", "application/octet-stream", bytes.NewReader(jpegData))
	if err != nil {
		return nil, fmt.Errorf("sidecar detect: %w", err)
	}
	defer resp.Body.Close()

	var result detectResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse detect response: %w", err)
	}
	return &result, nil
}

func (c *SidecarDetectClient) Recognize(faceJPEG []byte) (*recognizeResponse, error) {
	resp, err := c.client.Post(c.baseURL+"/recognize", "application/octet-stream", bytes.NewReader(faceJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize: %w", err)
	}
	defer resp.Body.Close()

	var result recognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse recognize response: %w", err)
	}
	return &result, nil
}

func (c *SidecarDetectClient) RecognizeBody(bodyJPEG []byte) (*recognizeResponse, error) {
	resp, err := c.client.Post(c.baseURL+"/recognize-body", "application/octet-stream", bytes.NewReader(bodyJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize-body: %w", err)
	}
	defer resp.Body.Close()

	var result recognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse recognize-body response: %w", err)
	}
	return &result, nil
}
