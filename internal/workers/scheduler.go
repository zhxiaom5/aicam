package workers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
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
	s.safeProcessPending()

	for {
		select {
		case <-ticker.C:
			s.safeProcessPending()
		case <-s.stopCh:
			log.Println("scheduler stopped")
			return
		}
	}
}

func (s *Scheduler) safeProcessPending() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("scheduler: recovered panic in processPending: %v\n%s", r, debug.Stack())
		}
	}()
	s.processPending()
}

func (s *Scheduler) processPending() {
	for {
		task, err := s.db.ClaimNextPendingTask()
		if err != nil {
			log.Printf("scheduler: claim pending task: %v", err)
			return
		}
		if task == nil {
			return
		}
		log.Printf("scheduler: processing task %d (video_file=%d, type=%s)",
			task.ID, task.VideoFileID, task.TaskType)
		s.processTask(task)
	}
}

func (s *Scheduler) processTask(task *db.AnalysisTaskClaim) {
	var (
		vf            *db.VideoFile
		taskFinalized bool
		stage         = "prepare"
	)
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("scheduler recovered panic during %s for task %d: %v", stage, task.ID, r)
			log.Printf("%s\n%s", msg, debug.Stack())
			if taskFinalized {
				return
			}
			if vf != nil {
				if updateErr := s.db.UpdateVideoFileStatus(vf.ID, "error"); updateErr != nil {
					log.Printf("scheduler: update video %d error after panic: %v", vf.ID, updateErr)
				}
			}
			if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "error", msg); updateErr != nil {
				log.Printf("scheduler: update task %d panic status: %v", task.ID, updateErr)
			}
		}
	}()

	stage = "load video"
	var err error
	vf, err = s.db.GetVideoFileByID(task.VideoFileID)
	if err != nil {
		log.Printf("scheduler: get video %d: %v", task.VideoFileID, err)
		if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "error", fmt.Sprintf("get video: %v", err)); updateErr != nil {
			log.Printf("scheduler: update task %d error status: %v", task.ID, updateErr)
		}
		taskFinalized = true
		return
	}

	stage = "validate gpu"
	if err := ValidateGPUOnly(s.statusClient); err != nil {
		log.Printf("scheduler: refusing task %d: %v", task.ID, err)
		_ = s.db.UpdateVideoFileStatus(vf.ID, "error")
		if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "error", err.Error()); updateErr != nil {
			log.Printf("scheduler: update task %d error status: %v", task.ID, updateErr)
		}
		taskFinalized = true
		return
	}

	stage = "mark processing"
	if err := s.db.UpdateVideoFileStatus(vf.ID, "processing"); err != nil {
		log.Printf("scheduler: update video %d processing: %v", vf.ID, err)
		if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "error", fmt.Sprintf("update video processing: %v", err)); updateErr != nil {
			log.Printf("scheduler: update task %d error status: %v", task.ID, updateErr)
		}
		taskFinalized = true
		return
	}

	stage = "analyze"
	start := time.Now()
	performance, err := s.analyzer.AnalyzeVideo(vf)
	duration := time.Since(start)
	if performance != nil {
		if payload, marshalErr := json.Marshal(performance); marshalErr == nil {
			if updateErr := s.db.UpdateAnalysisTaskPerformance(task.ID, string(payload)); updateErr != nil {
				log.Printf("scheduler: update task %d performance: %v", task.ID, updateErr)
			}
		}
	}

	if err != nil {
		log.Printf("scheduler: analyze video %d failed after %v: %v", vf.ID, duration, err)
		if updateErr := s.db.UpdateVideoFileStatus(vf.ID, "error"); updateErr != nil {
			log.Printf("scheduler: update video %d error: %v", vf.ID, updateErr)
		}
		if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "error", err.Error()); updateErr != nil {
			log.Printf("scheduler: update task %d error status: %v", task.ID, updateErr)
		}
		taskFinalized = true
		return
	}

	stage = "mark done"
	log.Printf("scheduler: video %d done in %v", vf.ID, duration)
	if updateErr := s.db.UpdateVideoFileStatus(vf.ID, "done"); updateErr != nil {
		log.Printf("scheduler: update video %d done: %v", vf.ID, updateErr)
	}
	if updateErr := s.db.UpdateAnalysisTaskStatus(task.ID, "done", ""); updateErr != nil {
		log.Printf("scheduler: update task %d done status: %v", task.ID, updateErr)
	}
	taskFinalized = true

	stage = "generate summary"
	if s.summaryWorker != nil && vf.StartTime != "" {
		date := frameTimestamp(vf.StartTime, 0)[:10]
		if _, err := s.summaryWorker.GenerateForDateRange(date, date, []int{vf.CameraID}); err != nil {
			log.Printf("scheduler: generate summary for camera %d on %s: %v", vf.CameraID, date, err)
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
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar detect status %d: %s", resp.StatusCode, string(body))
	}

	var result detectResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse detect response: %w", err)
	}
	return &result, nil
}

func (c *SidecarDetectClient) BatchDetect(frames []detectFrameRequest) ([]detectFrameResponse, map[string]float64, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, frame := range frames {
		part, err := writer.CreateFormFile("frames", fmt.Sprintf("%d.jpg", frame.FrameID))
		if err != nil {
			return nil, nil, fmt.Errorf("batch-detect multipart: %w", err)
		}
		if _, err := part.Write(frame.JPEGData); err != nil {
			return nil, nil, fmt.Errorf("batch-detect write frame: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("batch-detect close multipart: %w", err)
	}
	resp, err := c.client.Post(c.baseURL+"/batch-detect", writer.FormDataContentType(), &body)
	if err != nil {
		return nil, nil, fmt.Errorf("sidecar batch-detect: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		payload, _ := io.ReadAll(resp.Body)
		return nil, nil, fmt.Errorf("sidecar batch-detect status %d: %s", resp.StatusCode, string(payload))
	}
	var result batchDetectResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, nil, fmt.Errorf("parse batch-detect response: %w", err)
	}
	return result.Frames, result.Timings, nil
}

func (c *SidecarDetectClient) Recognize(faceJPEG []byte) (*recognizeResponse, error) {
	resp, err := c.client.Post(c.baseURL+"/recognize", "application/octet-stream", bytes.NewReader(faceJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar recognize status %d: %s", resp.StatusCode, string(body))
	}

	var result recognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse recognize response: %w", err)
	}
	return &result, nil
}

func (c *SidecarDetectClient) BatchRecognize(crops []recognizeRequest) (map[int]*recognizeResponse, map[string]float64, error) {
	return c.batchRecognize("/batch-recognize", crops)
}

func (c *SidecarDetectClient) RecognizeBody(bodyJPEG []byte) (*recognizeResponse, error) {
	resp, err := c.client.Post(c.baseURL+"/recognize-body", "application/octet-stream", bytes.NewReader(bodyJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize-body: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar recognize-body status %d: %s", resp.StatusCode, string(body))
	}

	var result recognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("parse recognize-body response: %w", err)
	}
	return &result, nil
}

func (c *SidecarDetectClient) BatchRecognizeBody(crops []recognizeRequest) (map[int]*recognizeResponse, map[string]float64, error) {
	return c.batchRecognize("/batch-recognize-body", crops)
}

func (c *SidecarDetectClient) batchRecognize(path string, crops []recognizeRequest) (map[int]*recognizeResponse, map[string]float64, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, crop := range crops {
		name := fmt.Sprintf("%d.jpg", crop.CropID)
		part, err := writer.CreateFormFile("crops", name)
		if err != nil {
			return nil, nil, fmt.Errorf("batch-recognize multipart: %w", err)
		}
		if _, err := part.Write(crop.JPEGData); err != nil {
			return nil, nil, fmt.Errorf("batch-recognize write crop: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("batch-recognize close multipart: %w", err)
	}
	resp, err := c.client.Post(c.baseURL+path, writer.FormDataContentType(), &body)
	if err != nil {
		return nil, nil, fmt.Errorf("sidecar batch-recognize: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		payload, _ := io.ReadAll(resp.Body)
		return nil, nil, fmt.Errorf("sidecar batch-recognize status %d: %s", resp.StatusCode, string(payload))
	}
	var result batchRecognizeResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, nil, fmt.Errorf("parse batch-recognize response: %w", err)
	}
	out := make(map[int]*recognizeResponse, len(result.Crops))
	for _, crop := range result.Crops {
		if crop.Error != "" {
			continue
		}
		embedding := append([]float32(nil), crop.Embedding...)
		out[crop.CropID] = &recognizeResponse{Embedding: embedding}
	}
	return out, result.Timings, nil
}
