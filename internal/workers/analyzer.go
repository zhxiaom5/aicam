package workers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/engine"
)

const ffmpegPipeBufferSize = 4 * 1024 * 1024
const analyzerDetectBatchSize = 4
const analyzerFrameQueueSize = 32
const defaultSeekBatchSize = 4

// Analyzer combines FFmpeg frame extraction with sidecar inference.
type Analyzer struct {
	db            *db.Database
	sidecarURL    string
	fps           int
	frameMode     string
	thumbnailDir  string
	sidecarClient detectClient
	ruleEngine    *engine.RuleEngine
}

type recognizeResponse struct {
	Embedding []float32          `json:"embedding"`
	Timings   map[string]float64 `json:"timings"`
}

type detectResponse struct {
	Persons []struct {
		BBox       [4]float64 `json:"bbox"`
		Confidence float64    `json:"confidence"`
	} `json:"persons"`
	Faces []struct {
		BBox       [4]float64    `json:"bbox"`
		Keypoints  [5][2]float64 `json:"keypoints"`
		Confidence float64       `json:"confidence"`
	} `json:"faces"`
	Poses []struct {
		Keypoints  [17][3]float64 `json:"keypoints"`
		Confidence float64        `json:"confidence"`
	} `json:"poses"`
	Timings map[string]float64 `json:"timings"`
	Counts  map[string]int     `json:"counts"`
	Error   string             `json:"error"`
}

type detectClient interface {
	Detect(jpegData []byte) (*detectResponse, error)
	Recognize(faceJPEG []byte) (*recognizeResponse, error)
	RecognizeBody(bodyJPEG []byte) (*recognizeResponse, error)
}

type batchDetectClient interface {
	BatchDetect(frames []detectFrameRequest) ([]detectFrameResponse, map[string]float64, error)
}

type batchRecognizeClient interface {
	BatchRecognize(crops []recognizeRequest) (map[int]*recognizeResponse, map[string]float64, error)
	BatchRecognizeBody(crops []recognizeRequest) (map[int]*recognizeResponse, map[string]float64, error)
}

type detectFrameRequest struct {
	FrameID  int
	JPEGData []byte
}

type detectFrameResponse struct {
	FrameID int    `json:"frame_id"`
	Error   string `json:"error"`
	detectResponse
}

type batchDetectResponse struct {
	Frames  []detectFrameResponse `json:"frames"`
	Timings map[string]float64    `json:"timings"`
	Counts  map[string]int        `json:"counts"`
}

type recognizeRequest struct {
	CropID   int
	JPEGData []byte
}

type recognizeCropResponse struct {
	CropID    int       `json:"crop_id"`
	Embedding []float32 `json:"embedding"`
	Error     string    `json:"error"`
}

type batchRecognizeResponse struct {
	Crops   []recognizeCropResponse `json:"crops"`
	Timings map[string]float64      `json:"timings"`
	Counts  map[string]int          `json:"counts"`
}

type frameWorkItem struct {
	FrameID     int
	JPEGData    []byte
	FrameOffset float64
}

type ffmpegFrame struct {
	JPEGData     []byte
	ReadDuration time.Duration
	FrameOffset  float64
	HasOffset    bool
	Err          error
}

type embeddingJob struct {
	FrameIndex     int
	DetectionIndex int
	JPEGData       []byte
}

type preparedFrame struct {
	Item          frameWorkItem
	Start         time.Time
	Detections    []*db.Detection
	BodyJobs      []embeddingJob
	FaceJobs      []embeddingJob
	PersonResults []engine.PersonResult
	FaceResults   []engine.FaceResult
	PoseResults   []engine.PoseResult
	Timestamp     string
}

type AnalysisPerformance struct {
	Frames                int                `json:"frames"`
	PersonDetections      int                `json:"person_detections"`
	FaceDetections        int                `json:"face_detections"`
	PoseDetections        int                `json:"pose_detections"`
	BodyEmbeddings        int                `json:"body_embeddings"`
	FaceEmbeddings        int                `json:"face_embeddings"`
	Events                int                `json:"events"`
	VideoSecondsProcessed float64            `json:"video_seconds_processed"`
	WallSeconds           float64            `json:"wall_seconds"`
	VideoSecondsPerSecond float64            `json:"video_seconds_per_second"`
	StageMS               map[string]float64 `json:"stage_ms"`
	SlowestStage          string             `json:"slowest_stage"`
	FrameP50MS            float64            `json:"frame_p50_ms"`
	FrameP95MS            float64            `json:"frame_p95_ms"`
	SidecarTimingsMS      map[string]float64 `json:"sidecar_timings_ms"`
}

type performanceCollector struct {
	start   time.Time
	stage   map[string]time.Duration
	sidecar map[string]float64
	frameMS []float64
	summary AnalysisPerformance
}

func newPerformanceCollector() *performanceCollector {
	return &performanceCollector{
		start:   time.Now(),
		stage:   map[string]time.Duration{},
		sidecar: map[string]float64{},
	}
}

func (p *performanceCollector) addStage(name string, duration time.Duration) {
	p.stage[name] += duration
}

func (p *performanceCollector) addSidecarTimings(prefix string, timings map[string]float64) {
	for k, v := range timings {
		p.sidecar[prefix+"."+k] += v
	}
}

func (p *performanceCollector) addFrame(duration time.Duration) {
	p.frameMS = append(p.frameMS, float64(duration.Microseconds())/1000)
}

func (p *performanceCollector) finish(videoSeconds float64) *AnalysisPerformance {
	wall := time.Since(p.start).Seconds()
	stageMS := map[string]float64{}
	var slowest string
	var slowestMS float64
	for name, duration := range p.stage {
		ms := float64(duration.Microseconds()) / 1000
		stageMS[name] = ms
		if ms > slowestMS {
			slowest = name
			slowestMS = ms
		}
	}
	result := p.summary
	result.VideoSecondsProcessed = roundFloat(videoSeconds, 3)
	result.WallSeconds = roundFloat(wall, 3)
	if wall > 0 {
		result.VideoSecondsPerSecond = roundFloat(videoSeconds/wall, 3)
	}
	result.StageMS = stageMS
	result.SlowestStage = slowest
	result.FrameP50MS = percentile(p.frameMS, 0.50)
	result.FrameP95MS = percentile(p.frameMS, 0.95)
	result.SidecarTimingsMS = p.sidecar
	return &result
}

func NewAnalyzer(database *db.Database, sidecarBaseURL string, fps int, thumbnailDir string, client detectClient) *Analyzer {
	return &Analyzer{
		db:            database,
		sidecarURL:    sidecarBaseURL,
		fps:           fps,
		frameMode:     "fps",
		thumbnailDir:  thumbnailDir,
		sidecarClient: client,
		ruleEngine:    engine.NewRuleEngine(nil),
	}
}

func (a *Analyzer) SetFrameExtractionMode(mode string) {
	a.frameMode = normalizeFrameExtractionMode(mode)
}

// AnalyzeVideo extracts frames from a video file and runs inference.
// It supports resuming from a previous offset.
func (a *Analyzer) AnalyzeVideo(vf *db.VideoFile) (*AnalysisPerformance, error) {
	perf := newPerformanceCollector()
	if a.sidecarClient == nil {
		return perf.finish(0), fmt.Errorf("sidecar not available")
	}

	log.Printf("analyzing video %d: %s (offset %.1f)", vf.ID, vf.FileName, vf.LastAnalyzedOffset)
	faceSettings := a.db.GetFaceClusterSettings()
	bodySettings := a.db.GetBodyClusterSettings()
	dangerSettings := a.db.GetDangerRuleSettings()
	a.ruleEngine.SetSettings(engine.RuleSettings{
		DangerZoneConfidence:           dangerSettings.DangerZoneConfidence,
		FallAspectRatioThreshold:       dangerSettings.FallAspectRatioThreshold,
		FallConfidence:                 dangerSettings.FallConfidence,
		ChildAloneConfidence:           dangerSettings.ChildAloneConfidence,
		StrangerNearChildDistanceRatio: dangerSettings.StrangerNearChildDistanceRatio,
		StrangerNearChildConfidence:    dangerSettings.StrangerNearChildConfidence,
		DangerMinEventFrames:           dangerSettings.DangerMinEventFrames,
		DangerFallMinDurationSec:       dangerSettings.DangerFallMinDurationSec,
		DangerZoneMinDurationSec:       dangerSettings.DangerZoneMinDurationSec,
		DangerStillMinDurationSec:      dangerSettings.DangerStillMinDurationSec,
	})
	settings, _ := a.db.GetSettings()
	frameIntervalSec := frameIntervalSetting(settings, a.fps)
	frameMode := normalizeFrameExtractionMode(stringSetting(settings["frame_extraction_mode"], a.frameMode))
	seekBatchSize := seekBatchSizeSetting(settings)
	keyframeOffsets := []float64(nil)
	if frameMode == "keyframe" {
		var err error
		keyframeOffsets, err = keyframePacketOffsets(vf.FilePath, vf.LastAnalyzedOffset)
		if err != nil {
			log.Printf("  keyframe timestamp probe failed, using sequential offsets: %v", err)
		}
	}

	var cmd *exec.Cmd
	var frameStream <-chan ffmpegFrame
	var stderr *bytes.Buffer
	var readErr error
	if frameMode == "seek" {
		duration := vf.DurationSec
		if duration <= 0 {
			var err error
			duration, err = GetVideoDuration(vf.FilePath)
			if err != nil {
				return perf.finish(0), fmt.Errorf("video duration for seek extraction: %w", err)
			}
		}
		frameStream = streamSeekJPEGFrames(vf.FilePath, vf.LastAnalyzedOffset, duration, frameIntervalSec, seekBatchSize, analyzerFrameQueueSize)
	} else {
		args := buildFFmpegFrameArgs(vf.FilePath, vf.LastAnalyzedOffset, frameIntervalSec, frameMode)
		cmd = exec.Command("ffmpeg", args...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return perf.finish(0), fmt.Errorf("ffmpeg stdout pipe: %w", err)
		}

		// Capture stderr for diagnostics
		stderr = new(bytes.Buffer)
		cmd.Stderr = stderr

		if err := cmd.Start(); err != nil {
			return perf.finish(0), fmt.Errorf("ffmpeg start: %w", err)
		}
		frameStream = streamJPEGFrames(newFrameReader(stdout), analyzerFrameQueueSize)
	}

	frameCount := 0
	nextFrameOffset := vf.LastAnalyzedOffset
	processedOffset := vf.LastAnalyzedOffset
	frameDuration := frameIntervalSec
	batch := make([]frameWorkItem, 0, analyzerDetectBatchSize)
	flushBatch := func() {
		if len(batch) == 0 {
			return
		}
		detectStart := time.Now()
		detected := a.detectBatch(batch)
		perf.addStage("sidecar_detect_ms", time.Since(detectStart))
		prepared := make([]*preparedFrame, 0, len(batch))
		for _, item := range batch {
			result, ok := detected[item.FrameID]
			if !ok || result == nil {
				log.Printf("  sidecar detect missing frame %d", item.FrameID)
				continue
			}
			if result.Error != "" {
				log.Printf("  sidecar detect error on frame %d: %s", item.FrameID, result.Error)
				continue
			}
			perf.addSidecarTimings("detect", result.Timings)
			frameStart := time.Now()
			frame, ok := a.prepareDetectedFrame(vf, item, result, faceSettings, bodySettings, perf)
			if !ok {
				continue
			}
			frame.Start = frameStart
			prepared = append(prepared, frame)
		}
		a.fillBatchEmbeddings(prepared, perf)
		for _, frame := range prepared {
			a.insertPreparedFrame(vf, frame, perf)
			frameCount++
			perf.summary.Frames++
			processedOffset = frame.Item.FrameOffset + frameDuration
			perf.addFrame(time.Since(frame.Start))
			if frameCount%30 == 0 {
				a.db.UpdateVideoFileProgress(vf.ID, processedOffset)
				partial := perf.finish(processedOffset - vf.LastAnalyzedOffset)
				log.Printf("  progress video=%d frames=%d speed=%.2fx slowest=%s p95=%.1fms",
					vf.ID, frameCount, partial.VideoSecondsPerSecond, partial.SlowestStage, partial.FrameP95MS)
			}
		}
		batch = batch[:0]
	}

	for frame := range frameStream {
		perf.addStage("ffmpeg_read_ms", frame.ReadDuration)
		if frame.Err == io.EOF {
			break
		}
		if frame.Err != nil {
			log.Printf("  read frame error: %v", frame.Err)
			readErr = frame.Err
			break
		}

		// Skip empty frames
		if len(frame.JPEGData) < 100 {
			continue
		}
		batch = append(batch, frameWorkItem{
			FrameID:     len(batch),
			JPEGData:    frame.JPEGData,
			FrameOffset: frameOffsetForFrame(frame, frameMode, frameCount+len(batch), nextFrameOffset, keyframeOffsets),
		})
		if frameMode == "fps" || len(keyframeOffsets) == 0 {
			nextFrameOffset += frameDuration
		}
		if len(batch) >= analyzerDetectBatchSize {
			flushBatch()
		}
	}
	flushBatch()

	if cmd != nil {
		if err := cmd.Wait(); err != nil {
			message := strings.TrimSpace(stderr.String())
			if frameCount > 0 && isTolerableFFmpegTerminalError(message) {
				log.Printf("  ffmpeg finished with tolerable tail error after %d frames: %s", frameCount, message)
			} else {
				if message != "" {
					return perf.finish(processedOffset - vf.LastAnalyzedOffset), fmt.Errorf("ffmpeg failed: %w: %s", err, message)
				}
				return perf.finish(processedOffset - vf.LastAnalyzedOffset), fmt.Errorf("ffmpeg failed: %w", err)
			}
		}
	}
	if readErr != nil {
		return perf.finish(processedOffset - vf.LastAnalyzedOffset), readErr
	}
	if frameCount == 0 {
		message := ""
		if stderr != nil {
			message = strings.TrimSpace(stderr.String())
		}
		if message != "" {
			return perf.finish(0), fmt.Errorf("no frames extracted from %s: %s", vf.FileName, message)
		}
		return perf.finish(0), fmt.Errorf("no frames extracted from %s", vf.FileName)
	}

	reclusterStart := time.Now()
	if err := a.db.ReclusterBodiesForVideo(vf.ID, bodySettings); err != nil {
		log.Printf("  recluster bodies: %v", err)
	}
	if err := a.db.ReclusterFacesForVideo(vf.ID, faceSettings); err != nil {
		log.Printf("  recluster faces: %v", err)
	}
	perf.addStage("recluster_ms", time.Since(reclusterStart))

	ruleStart := time.Now()
	eventCount, err := a.evaluateAndInsertDangerEvents(vf)
	if err != nil {
		log.Printf("  danger rule aggregation: %v", err)
	} else {
		perf.summary.Events = eventCount
	}
	perf.addStage("rule_engine_ms", time.Since(ruleStart))

	if err := a.db.CompleteVideoFileAnalysis(vf.ID, frameCount, processedOffset); err != nil {
		log.Printf("  update video completion: %v", err)
	}

	result := perf.finish(processedOffset - vf.LastAnalyzedOffset)
	log.Printf("  done: %d frames analyzed from %s speed=%.2fx slowest=%s p50=%.1fms p95=%.1fms",
		frameCount, vf.FileName, result.VideoSecondsPerSecond, result.SlowestStage, result.FrameP50MS, result.FrameP95MS)
	return result, nil
}

func buildFFmpegFrameArgs(filePath string, offset float64, frameIntervalSec float64, frameMode string) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
	}
	args = append(args, ffmpegHardwareAccelArgs()...)
	if frameMode == "keyframe" {
		args = append(args, "-skip_frame", "nokey")
	}
	args = append(args,
		"-ss", fmt.Sprintf("%.1f", offset),
		"-i", filePath,
	)
	filter := fmt.Sprintf("fps=%s,scale=1280:720", ffmpegFPSForInterval(frameIntervalSec))
	if frameMode == "keyframe" {
		filter = "scale=1280:720,setpts=N/TB"
	}
	args = append(args,
		"-vf", filter,
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-",
	)
	return args
}

func ffmpegHardwareAccelArgs() []string {
	if runtime.GOOS == "darwin" {
		return []string{"-hwaccel", "videotoolbox"}
	}
	return nil
}

func ffmpegFPSForInterval(intervalSec float64) string {
	if intervalSec <= 0 {
		intervalSec = 1
	}
	fps := 1.0 / intervalSec
	return strconv.FormatFloat(fps, 'f', -1, 64)
}

func frameOffsetForMode(frameMode string, frameIndex int, sequentialOffset float64, keyframeOffsets []float64) float64 {
	if frameMode == "keyframe" && frameIndex >= 0 && frameIndex < len(keyframeOffsets) {
		return keyframeOffsets[frameIndex]
	}
	return sequentialOffset
}

func frameOffsetForFrame(frame ffmpegFrame, frameMode string, frameIndex int, sequentialOffset float64, keyframeOffsets []float64) float64 {
	if frame.HasOffset {
		return frame.FrameOffset
	}
	return frameOffsetForMode(frameMode, frameIndex, sequentialOffset, keyframeOffsets)
}

func normalizeFrameExtractionMode(mode string) string {
	if mode == "keyframe" || mode == "seek" {
		return mode
	}
	return "fps"
}

func keyframePacketOffsets(filePath string, minOffset float64) ([]float64, error) {
	args := []string{
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags",
		"-of", "csv=p=0",
		filePath,
	}
	out, err := exec.Command("ffprobe", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe keyframes: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	offsets := make([]float64, 0)
	for _, line := range lines {
		fields := strings.Split(line, ",")
		if len(fields) < 2 || !strings.Contains(fields[len(fields)-1], "K") {
			continue
		}
		pts, err := strconv.ParseFloat(fields[0], 64)
		if err != nil || pts < minOffset {
			continue
		}
		offsets = append(offsets, pts)
	}
	return offsets, nil
}

func stringSetting(value interface{}, fallback string) string {
	if s, ok := value.(string); ok && s != "" {
		return s
	}
	return fallback
}

func intSetting(value interface{}, fallback int) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n)
		}
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func frameIntervalSetting(settings map[string]interface{}, fallbackFPS int) float64 {
	interval := floatSetting(settings["frame_interval_sec"], 0)
	if interval > 0 {
		return interval
	}
	fps := intSetting(settings["fps"], fallbackFPS)
	if fps <= 0 {
		return 1
	}
	return 1.0 / float64(fps)
}

func seekBatchSizeSetting(settings map[string]interface{}) int {
	size := intSetting(settings["seek_batch_size"], defaultSeekBatchSize)
	if size < 1 {
		return 1
	}
	if size > 16 {
		return 16
	}
	return size
}

func floatSetting(value interface{}, fallback float64) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		if n, err := v.Float64(); err == nil {
			return n
		}
	case string:
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			return n
		}
	}
	return fallback
}

func (a *Analyzer) detectBatch(batch []frameWorkItem) map[int]*detectResponse {
	results := make(map[int]*detectResponse, len(batch))
	if client, ok := a.sidecarClient.(batchDetectClient); ok && len(batch) > 1 {
		requests := make([]detectFrameRequest, 0, len(batch))
		for _, item := range batch {
			requests = append(requests, detectFrameRequest{FrameID: item.FrameID, JPEGData: item.JPEGData})
		}
		frames, timings, err := client.BatchDetect(requests)
		if err == nil {
			for _, frame := range frames {
				resp := frame.detectResponse
				resp.Error = frame.Error
				if len(resp.Timings) == 0 && len(timings) > 0 {
					resp.Timings = map[string]float64{"batch_total_ms": timings["total_ms"]}
				}
				results[frame.FrameID] = &resp
			}
			return results
		}
		log.Printf("  batch detect failed, falling back to per-frame detect: %v", err)
	}
	for _, item := range batch {
		result, err := a.sidecarClient.Detect(item.JPEGData)
		if err != nil {
			results[item.FrameID] = &detectResponse{Error: err.Error()}
			continue
		}
		results[item.FrameID] = result
	}
	return results
}

func (a *Analyzer) prepareDetectedFrame(vf *db.VideoFile, item frameWorkItem, result *detectResponse, faceSettings db.FaceClusterSettings, bodySettings db.BodyClusterSettings, perf *performanceCollector) (*preparedFrame, bool) {
	detectionTimestamp := frameTimestamp(vf.StartTime, item.FrameOffset)
	personResults := make([]engine.PersonResult, 0, len(result.Persons))
	faceResults := make([]engine.FaceResult, 0, len(result.Faces))
	poseResults := make([]engine.PoseResult, 0, len(result.Poses))
	frameDetections := make([]*db.Detection, 0, len(result.Persons)+len(result.Faces)+len(result.Poses))
	var decodedFrame image.Image
	bodyJobs := make([]embeddingJob, 0)
	faceJobs := make([]embeddingJob, 0)

	for _, p := range result.Persons {
		thumbnailPath := ""
		var bodyJPEG []byte
		if p.Confidence >= bodySettings.ConfidenceThreshold && (p.BBox[3]-p.BBox[1]) >= 80 {
			cropStart := time.Now()
			var cropErr error
			decodedFrame, cropErr = ensureDecodedFrame(decodedFrame, item.JPEGData)
			if cropErr == nil {
				bodyJPEG, cropErr = cropRegionFromImage(decodedFrame, p.BBox, 0.05, 48, 96)
			}
			perf.addStage("crop_ms", time.Since(cropStart))
			if cropErr == nil {
				thumbStart := time.Now()
				if savedPath, saveErr := a.saveThumbnail("body", bodyJPEG); saveErr == nil {
					thumbnailPath = savedPath
				}
				perf.addStage("thumbnail_write_ms", time.Since(thumbStart))
			}
		}
		bboxJSON, _ := json.Marshal(p.BBox)
		personResults = append(personResults, engine.PersonResult{BBox: p.BBox})
		frameDetections = append(frameDetections, &db.Detection{
			VideoFileID:    vf.ID,
			CameraID:       vf.CameraID,
			Timestamp:      detectionTimestamp,
			FrameOffsetSec: item.FrameOffset,
			DetectionType:  "person",
			BBox:           string(bboxJSON),
			Confidence:     p.Confidence,
			ThumbnailPath:  thumbnailPath,
		})
		if len(bodyJPEG) > 0 {
			bodyJobs = append(bodyJobs, embeddingJob{DetectionIndex: len(frameDetections) - 1, JPEGData: bodyJPEG})
		}
		perf.summary.PersonDetections++
	}

	for _, f := range result.Faces {
		if f.Confidence < faceSettings.ConfidenceThreshold {
			continue
		}
		faceResults = append(faceResults, engine.FaceResult{BBox: f.BBox})
		cropStart := time.Now()
		var err error
		decodedFrame, err = ensureDecodedFrame(decodedFrame, item.JPEGData)
		var faceJPEG []byte
		if err == nil {
			faceJPEG, err = cropFaceFromImage(decodedFrame, f.BBox, 0.2)
		}
		perf.addStage("crop_ms", time.Since(cropStart))
		if err != nil {
			log.Printf("  crop face: %v", err)
			continue
		}
		thumbnailPath := ""
		thumbStart := time.Now()
		if savedPath, saveErr := a.saveThumbnail("face", faceJPEG); saveErr == nil {
			thumbnailPath = savedPath
		}
		perf.addStage("thumbnail_write_ms", time.Since(thumbStart))

		bboxJSON, _ := json.Marshal(f.BBox)
		frameDetections = append(frameDetections, &db.Detection{
			VideoFileID:    vf.ID,
			CameraID:       vf.CameraID,
			Timestamp:      detectionTimestamp,
			FrameOffsetSec: item.FrameOffset,
			DetectionType:  "face",
			BBox:           string(bboxJSON),
			Confidence:     f.Confidence,
			ThumbnailPath:  thumbnailPath,
		})
		faceJobs = append(faceJobs, embeddingJob{DetectionIndex: len(frameDetections) - 1, JPEGData: faceJPEG})
		perf.summary.FaceDetections++
	}

	for _, p := range result.Poses {
		kpsJSON, _ := json.Marshal(p.Keypoints)
		poseResults = append(poseResults, engine.PoseResult{Keypoints: p.Keypoints})
		frameDetections = append(frameDetections, &db.Detection{
			VideoFileID:    vf.ID,
			CameraID:       vf.CameraID,
			Timestamp:      detectionTimestamp,
			FrameOffsetSec: item.FrameOffset,
			DetectionType:  "pose",
			BBox:           "[]",
			Confidence:     p.Confidence,
			PoseKeypoints:  string(kpsJSON),
		})
		perf.summary.PoseDetections++
	}
	return &preparedFrame{
		Item:          item,
		Detections:    frameDetections,
		BodyJobs:      bodyJobs,
		FaceJobs:      faceJobs,
		PersonResults: personResults,
		FaceResults:   faceResults,
		PoseResults:   poseResults,
		Timestamp:     detectionTimestamp,
	}, true
}

func (a *Analyzer) insertPreparedFrame(vf *db.VideoFile, frame *preparedFrame, perf *performanceCollector) {
	dbStart := time.Now()
	if err := a.db.InsertDetections(frame.Detections); err != nil {
		log.Printf("  insert detections: %v", err)
	}
	perf.addStage("db_write_ms", time.Since(dbStart))
}

func (a *Analyzer) evaluateAndInsertDangerEvents(vf *db.VideoFile) (int, error) {
	if err := a.db.DeleteEventsForVideo(vf.ID); err != nil {
		return 0, err
	}
	observations, err := a.db.GetDangerObservationsForVideo(vf.ID)
	if err != nil {
		return 0, err
	}
	frames := dangerFramesFromDB(observations)
	if len(frames) == 0 {
		return 0, nil
	}
	zones, err := a.cameraDangerZones()
	if err != nil {
		log.Printf("  load camera danger zones: %v", err)
	}
	a.ruleEngine = engine.NewRuleEngine(zones)
	dangerSettings := a.db.GetDangerRuleSettings()
	a.ruleEngine.SetSettings(engine.RuleSettings{
		DangerZoneConfidence:           dangerSettings.DangerZoneConfidence,
		FallAspectRatioThreshold:       dangerSettings.FallAspectRatioThreshold,
		FallConfidence:                 dangerSettings.FallConfidence,
		ChildAloneConfidence:           dangerSettings.ChildAloneConfidence,
		StrangerNearChildDistanceRatio: dangerSettings.StrangerNearChildDistanceRatio,
		StrangerNearChildConfidence:    dangerSettings.StrangerNearChildConfidence,
		DangerMinEventFrames:           dangerSettings.DangerMinEventFrames,
		DangerFallMinDurationSec:       dangerSettings.DangerFallMinDurationSec,
		DangerZoneMinDurationSec:       dangerSettings.DangerZoneMinDurationSec,
		DangerStillMinDurationSec:      dangerSettings.DangerStillMinDurationSec,
	})
	events := a.ruleEngine.EvaluateVideo(engine.VideoEvaluation{
		VideoFileID: vf.ID,
		CameraID:    vf.CameraID,
		FrameWidth:  1280,
		FrameHeight: 720,
		Frames:      frames,
	})
	for _, candidate := range events {
		bboxJSON := "[]"
		if candidate.HasBBox {
			if encoded, err := json.Marshal(candidate.BBox); err == nil {
				bboxJSON = string(encoded)
			}
		}
		idsJSON := "[]"
		if len(candidate.DetectionIDs) > 0 {
			if encoded, err := json.Marshal(candidate.DetectionIDs); err == nil {
				idsJSON = string(encoded)
			}
		}
		if err := a.db.InsertEvent(&db.Event{
			VideoFileID:  vf.ID,
			CameraID:     vf.CameraID,
			EventType:    candidate.EventType,
			Severity:     candidate.Severity,
			StartTime:    candidate.StartTime,
			EndTime:      candidate.EndTime,
			DetectionIDs: idsJSON,
			BBox:         bboxJSON,
			Confidence:   candidate.Confidence,
			SnapshotPath: bestSnapshotPath(observations, candidate.DetectionIDs),
			EvidenceJSON: candidate.EvidenceJSON,
			ReviewStatus: candidate.ReviewStatus,
			RuleVersion:  candidate.RuleVersion,
		}); err != nil {
			return 0, err
		}
	}
	return len(events), nil
}

func dangerFramesFromDB(observations []db.DangerObservation) []engine.FrameObservation {
	byOffset := map[float64]*engine.FrameObservation{}
	offsets := make([]float64, 0)
	for _, obs := range observations {
		frame, ok := byOffset[obs.FrameOffsetSec]
		if !ok {
			frame = &engine.FrameObservation{
				OffsetSec: obs.FrameOffsetSec,
				Timestamp: obs.Timestamp,
			}
			byOffset[obs.FrameOffsetSec] = frame
			offsets = append(offsets, obs.FrameOffsetSec)
		}
		var bbox [4]float64
		if err := json.Unmarshal([]byte(obs.BBox), &bbox); err != nil {
			continue
		}
		frame.Persons = append(frame.Persons, engine.PersonObservation{
			DetectionID:    obs.DetectionID,
			PersonID:       obs.LinkedPersonID,
			BodyIdentityID: obs.BodyIdentityID,
			Category:       obs.Category,
			BBox:           bbox,
			Confidence:     obs.Confidence,
		})
	}
	sort.Float64s(offsets)
	frames := make([]engine.FrameObservation, 0, len(offsets))
	for _, offset := range offsets {
		frames = append(frames, *byOffset[offset])
	}
	return frames
}

func bestSnapshotPath(observations []db.DangerObservation, detectionIDs []int) string {
	if len(detectionIDs) == 0 {
		return ""
	}
	allowed := map[int]struct{}{}
	for _, id := range detectionIDs {
		allowed[id] = struct{}{}
	}
	bestPath := ""
	bestConfidence := -1.0
	for _, obs := range observations {
		if _, ok := allowed[obs.DetectionID]; !ok || obs.ThumbnailPath == "" {
			continue
		}
		if obs.Confidence > bestConfidence {
			bestConfidence = obs.Confidence
			bestPath = obs.ThumbnailPath
		}
	}
	return bestPath
}

func (a *Analyzer) cameraDangerZones() (map[int][]engine.Polygon, error) {
	cameras, err := a.db.GetCameras()
	if err != nil {
		return nil, err
	}
	result := make(map[int][]engine.Polygon)
	for _, camera := range cameras {
		zones := parseCameraDangerZones(camera.Config)
		if len(zones) > 0 {
			result[camera.ID] = zones
		}
	}
	return result, nil
}

func parseCameraDangerZones(config string) []engine.Polygon {
	if strings.TrimSpace(config) == "" {
		return nil
	}
	var raw struct {
		DangerZones []struct {
			Name    string       `json:"name"`
			Polygon [][2]float64 `json:"polygon"`
			Points  [][2]float64 `json:"points"`
			Type    string       `json:"type"`
		} `json:"danger_zones"`
	}
	if err := json.Unmarshal([]byte(config), &raw); err != nil {
		return nil
	}
	zones := make([]engine.Polygon, 0, len(raw.DangerZones))
	for _, zone := range raw.DangerZones {
		points := zone.Polygon
		if len(points) == 0 {
			points = zone.Points
		}
		if len(points) < 3 {
			continue
		}
		zones = append(zones, engine.Polygon{Name: zone.Name, Points: points})
	}
	return zones
}

func detectionIDsForEventBBox(bbox [4]float64, detections []*db.Detection) []int {
	ids := []int{}
	for _, det := range detections {
		if det == nil || det.ID <= 0 || det.DetectionType != "person" {
			continue
		}
		var detBBox [4]float64
		if err := json.Unmarshal([]byte(det.BBox), &detBBox); err != nil {
			continue
		}
		if bboxClose(bbox, detBBox, 1.0) {
			ids = append(ids, det.ID)
		}
	}
	return ids
}

func bboxClose(a, b [4]float64, tolerance float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > tolerance {
			return false
		}
	}
	return true
}

func (a *Analyzer) fillBatchEmbeddings(frames []*preparedFrame, perf *performanceCollector) {
	a.fillBodyEmbeddings(frames, perf)
	a.fillFaceEmbeddings(frames, perf)
}

func (a *Analyzer) fillBodyEmbeddings(frames []*preparedFrame, perf *performanceCollector) {
	jobs := collectEmbeddingJobs(frames, true)
	if len(jobs) == 0 {
		return
	}
	start := time.Now()
	if client, ok := a.sidecarClient.(batchRecognizeClient); ok && len(jobs) > 1 {
		requests := make([]recognizeRequest, 0, len(jobs))
		indexes := map[int]embeddingJob{}
		for idx, job := range jobs {
			requests = append(requests, recognizeRequest{CropID: idx, JPEGData: job.JPEGData})
			indexes[idx] = job
		}
		results, timings, err := client.BatchRecognizeBody(requests)
		perf.addStage("body_recognize_ms", time.Since(start))
		if err == nil {
			perf.addSidecarTimings("body", timings)
			for cropID, result := range results {
				if result != nil && len(result.Embedding) > 0 {
					job := indexes[cropID]
					frames[job.FrameIndex].Detections[job.DetectionIndex].BodyEmbedding = engine.EncodeEmbedding(result.Embedding)
					perf.summary.BodyEmbeddings++
				}
			}
			return
		}
		log.Printf("  batch recognize-body failed, falling back to single crop: %v", err)
	} else {
		perf.addStage("body_recognize_ms", 0)
	}
	for _, job := range jobs {
		singleStart := time.Now()
		result, err := a.sidecarClient.RecognizeBody(job.JPEGData)
		perf.addStage("body_recognize_ms", time.Since(singleStart))
		if err == nil && len(result.Embedding) > 0 {
			perf.addSidecarTimings("body", result.Timings)
			frames[job.FrameIndex].Detections[job.DetectionIndex].BodyEmbedding = engine.EncodeEmbedding(result.Embedding)
			perf.summary.BodyEmbeddings++
		}
	}
}

func (a *Analyzer) fillFaceEmbeddings(frames []*preparedFrame, perf *performanceCollector) {
	jobs := collectEmbeddingJobs(frames, false)
	if len(jobs) == 0 {
		return
	}
	start := time.Now()
	if client, ok := a.sidecarClient.(batchRecognizeClient); ok && len(jobs) > 1 {
		requests := make([]recognizeRequest, 0, len(jobs))
		indexes := map[int]embeddingJob{}
		for idx, job := range jobs {
			requests = append(requests, recognizeRequest{CropID: idx, JPEGData: job.JPEGData})
			indexes[idx] = job
		}
		results, timings, err := client.BatchRecognize(requests)
		perf.addStage("face_recognize_ms", time.Since(start))
		if err == nil {
			perf.addSidecarTimings("face", timings)
			for cropID, result := range results {
				if result != nil && len(result.Embedding) > 0 {
					job := indexes[cropID]
					frames[job.FrameIndex].Detections[job.DetectionIndex].FaceEmbedding = engine.EncodeEmbedding(result.Embedding)
					perf.summary.FaceEmbeddings++
				}
			}
			return
		}
		log.Printf("  batch recognize failed, falling back to single crop: %v", err)
	} else {
		perf.addStage("face_recognize_ms", 0)
	}
	for _, job := range jobs {
		singleStart := time.Now()
		result, err := a.sidecarClient.Recognize(job.JPEGData)
		perf.addStage("face_recognize_ms", time.Since(singleStart))
		if err == nil && len(result.Embedding) > 0 {
			perf.addSidecarTimings("face", result.Timings)
			frames[job.FrameIndex].Detections[job.DetectionIndex].FaceEmbedding = engine.EncodeEmbedding(result.Embedding)
			perf.summary.FaceEmbeddings++
		}
	}
}

func collectEmbeddingJobs(frames []*preparedFrame, body bool) []embeddingJob {
	var jobs []embeddingJob
	for frameIndex, frame := range frames {
		source := frame.FaceJobs
		if body {
			source = frame.BodyJobs
		}
		for _, job := range source {
			job.FrameIndex = frameIndex
			jobs = append(jobs, job)
		}
	}
	return jobs
}

func newFrameReader(r io.Reader) *bufio.Reader {
	return bufio.NewReaderSize(r, ffmpegPipeBufferSize)
}

func streamJPEGFrames(r io.Reader, queueSize int) <-chan ffmpegFrame {
	if queueSize < 1 {
		queueSize = 1
	}
	frames := make(chan ffmpegFrame, queueSize)
	go func() {
		defer close(frames)
		for {
			start := time.Now()
			jpegData, err := nextJPEG(r)
			frames <- ffmpegFrame{
				JPEGData:     jpegData,
				ReadDuration: time.Since(start),
				Err:          err,
			}
			if err != nil {
				return
			}
		}
	}()
	return frames
}

func streamSeekJPEGFrames(filePath string, startOffset, duration, intervalSec float64, batchSize, queueSize int) <-chan ffmpegFrame {
	if queueSize < 1 {
		queueSize = 1
	}
	if intervalSec <= 0 {
		intervalSec = 1
	}
	if batchSize < 1 {
		batchSize = 1
	}
	frames := make(chan ffmpegFrame, queueSize)
	go func() {
		defer close(frames)
		for batchOffsets := range seekOffsetBatches(startOffset, duration, intervalSec, batchSize) {
			start := time.Now()
			jpegs, err := extractSeekJPEGFrames(filePath, batchOffsets)
			readDuration := time.Since(start)
			if err != nil {
				frames <- ffmpegFrame{ReadDuration: readDuration, FrameOffset: batchOffsets[0], HasOffset: true, Err: err}
				return
			}
			if len(jpegs) == 0 {
				frames <- ffmpegFrame{ReadDuration: readDuration, FrameOffset: batchOffsets[0], HasOffset: true, Err: io.EOF}
				return
			}
			for idx, jpegData := range jpegs {
				if idx >= len(batchOffsets) {
					break
				}
				frames <- ffmpegFrame{
					JPEGData:     jpegData,
					ReadDuration: readDurationForBatchFrame(readDuration, idx, len(jpegs)),
					FrameOffset:  batchOffsets[idx],
					HasOffset:    true,
				}
			}
			if len(jpegs) < len(batchOffsets) {
				frames <- ffmpegFrame{FrameOffset: batchOffsets[len(jpegs)], HasOffset: true, Err: io.EOF}
				return
			}
		}
		frames <- ffmpegFrame{Err: io.EOF}
	}()
	return frames
}

func extractSeekJPEGFrame(filePath string, offset float64) ([]byte, error) {
	frames, err := extractSeekJPEGFrames(filePath, []float64{offset})
	if err != nil {
		return nil, err
	}
	if len(frames) == 0 {
		return nil, io.EOF
	}
	return frames[0], nil
}

func seekOffsetBatches(startOffset, duration, intervalSec float64, batchSize int) <-chan []float64 {
	out := make(chan []float64)
	go func() {
		defer close(out)
		if intervalSec <= 0 {
			intervalSec = 1
		}
		if batchSize < 1 {
			batchSize = 1
		}
		batch := make([]float64, 0, batchSize)
		for offset := startOffset; offset < duration; offset += intervalSec {
			batch = append(batch, offset)
			if len(batch) >= batchSize {
				out <- append([]float64(nil), batch...)
				batch = batch[:0]
			}
		}
		if len(batch) > 0 {
			out <- append([]float64(nil), batch...)
		}
	}()
	return out
}

func extractSeekJPEGFrames(filePath string, offsets []float64) ([][]byte, error) {
	if len(offsets) == 0 {
		return nil, io.EOF
	}
	tmpDir, err := os.MkdirTemp("", "aicam-seek-*")
	if err != nil {
		return nil, fmt.Errorf("create seek temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	outputPaths := make([]string, 0, len(offsets))
	for idx := range offsets {
		outputPaths = append(outputPaths, filepath.Join(tmpDir, fmt.Sprintf("%03d.jpg", idx)))
	}
	args := buildSeekBatchArgs(filePath, offsets, outputPaths)
	out, err := exec.Command("ffmpeg", args...).CombinedOutput()

	frames := make([][]byte, 0, len(outputPaths))
	for _, outputPath := range outputPaths {
		jpegData, err := os.ReadFile(outputPath)
		if err != nil {
			if os.IsNotExist(err) {
				return frames, nil
			}
			return nil, fmt.Errorf("read seek output %s: %w", outputPath, err)
		}
		if len(jpegData) == 0 {
			return frames, nil
		}
		frames = append(frames, jpegData)
	}
	if err != nil {
		message := strings.TrimSpace(string(out))
		if len(frames) > 0 && isTolerableFFmpegTerminalError(message) {
			log.Printf("  ffmpeg seek batch finished with tolerable tail error after %d/%d frames: %s", len(frames), len(offsets), message)
			return frames, nil
		}
		if message != "" {
			return frames, fmt.Errorf("ffmpeg seek frames %s: %w: %s", formatOffsets(offsets), err, message)
		}
		return frames, fmt.Errorf("ffmpeg seek frames %s: %w", formatOffsets(offsets), err)
	}
	return frames, nil
}

func isTolerableFFmpegTerminalError(message string) bool {
	message = strings.ToLower(message)
	if message == "" {
		return false
	}
	return strings.Contains(message, "after eof") ||
		strings.Contains(message, "error marking filters as finished") ||
		strings.Contains(message, "cannot determine format of input stream")
}

func buildSeekBatchArgs(filePath string, offsets []float64, outputPaths []string) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
	}
	for _, offset := range offsets {
		args = append(args,
			"-ss", fmt.Sprintf("%.3f", offset),
			"-i", filePath,
		)
	}
	for idx := range offsets {
		outputPath := ""
		if idx < len(outputPaths) {
			outputPath = outputPaths[idx]
		}
		args = append(args,
			"-map", fmt.Sprintf("%d:v:0", idx),
			"-frames:v", "1",
			"-vf", "scale=1280:720",
			outputPath,
		)
	}
	return args
}

func formatOffsets(offsets []float64) string {
	parts := make([]string, 0, len(offsets))
	for _, offset := range offsets {
		parts = append(parts, fmt.Sprintf("%.3f", offset))
	}
	return strings.Join(parts, ",")
}

func readDurationForBatchFrame(duration time.Duration, index, count int) time.Duration {
	if count <= 0 {
		return duration
	}
	if index == 0 {
		return duration
	}
	return 0
}

func splitJPEGFrames(r io.Reader) ([][]byte, error) {
	frames := make([][]byte, 0)
	reader := newFrameReader(r)
	for {
		frame, err := nextJPEG(reader)
		if err != nil {
			if err == io.EOF {
				return frames, nil
			}
			return frames, err
		}
		frames = append(frames, frame)
	}
}

// nextJPEG reads the next complete JPEG frame from an ffmpeg pipe.
func nextJPEG(r io.Reader) ([]byte, error) {
	var frame bytes.Buffer
	buf := make([]byte, 1)

	// Find SOI (FF D8)
	for {
		_, err := r.Read(buf)
		if err != nil {
			return nil, err
		}
		if buf[0] == 0xFF {
			frame.WriteByte(0xFF)
			_, err := r.Read(buf)
			if err != nil {
				return nil, err
			}
			frame.WriteByte(buf[0])
			if buf[0] == 0xD8 {
				break
			}
			frame.Reset()
		}
	}

	// Read until EOI (FF D9)
	for {
		_, err := r.Read(buf)
		if err != nil {
			return nil, err
		}
		frame.WriteByte(buf[0])
		if buf[0] == 0xFF {
			_, err := r.Read(buf)
			if err != nil {
				return nil, err
			}
			frame.WriteByte(buf[0])
			if buf[0] == 0xD9 {
				break
			}
		}
	}

	return frame.Bytes(), nil
}

// GetVideoDuration returns the duration of a video file in seconds.
func GetVideoDuration(path string) (float64, error) {
	cmd := exec.Command("ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "csv=p=0",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe: %w", err)
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// cropFaceFromJPEG crops a face region from a JPEG frame and re-encodes as JPEG.
func cropFaceFromJPEG(jpegData []byte, bbox [4]float64, padding float64) ([]byte, error) {
	return cropRegionFromJPEG(jpegData, bbox, padding, 10, 10)
}

func cropFaceFromImage(img image.Image, bbox [4]float64, padding float64) ([]byte, error) {
	return cropRegionFromImage(img, bbox, padding, 10, 10)
}

func (a *Analyzer) saveThumbnail(prefix string, jpegData []byte) (string, error) {
	if len(jpegData) == 0 || a.thumbnailDir == "" {
		return "", nil
	}
	if err := os.MkdirAll(a.thumbnailDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%d.jpg", prefix, time.Now().UnixNano())
	target := filepath.Join(a.thumbnailDir, name)
	if err := os.WriteFile(target, jpegData, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func cropRegionFromJPEG(jpegData []byte, bbox [4]float64, padding float64, minWidth, minHeight int) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(jpegData))
	if err != nil {
		return nil, fmt.Errorf("decode jpeg: %w", err)
	}
	return cropRegionFromImage(img, bbox, padding, minWidth, minHeight)
}

func ensureDecodedFrame(img image.Image, jpegData []byte) (image.Image, error) {
	if img != nil {
		return img, nil
	}
	decoded, err := jpeg.Decode(bytes.NewReader(jpegData))
	if err != nil {
		return nil, fmt.Errorf("decode jpeg: %w", err)
	}
	return decoded, nil
}

func cropRegionFromImage(img image.Image, bbox [4]float64, padding float64, minWidth, minHeight int) ([]byte, error) {
	bounds := img.Bounds()

	w := bbox[2] - bbox[0]
	h := bbox[3] - bbox[1]
	padX := w * padding
	padY := h * padding

	x1 := clampInt(int(bbox[0]-padX), 0, bounds.Max.X)
	y1 := clampInt(int(bbox[1]-padY), 0, bounds.Max.Y)
	x2 := clampInt(int(bbox[2]+padX), x1, bounds.Max.X)
	y2 := clampInt(int(bbox[3]+padY), y1, bounds.Max.Y)

	if x2-x1 < minWidth || y2-y1 < minHeight {
		return nil, fmt.Errorf("crop too small: %dx%d", x2-x1, y2-y1)
	}

	type subImager interface {
		SubImage(r image.Rectangle) image.Image
	}
	cropped := img.(subImager).SubImage(image.Rect(x1, y1, x2, y2))

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, cropped, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("encode crop: %w", err)
	}
	return buf.Bytes(), nil
}

func percentile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copied := append([]float64(nil), values...)
	sort.Float64s(copied)
	idx := int(math.Ceil(q*float64(len(copied)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(copied) {
		idx = len(copied) - 1
	}
	return roundFloat(copied[idx], 3)
}

func roundFloat(v float64, places int) float64 {
	scale := math.Pow10(places)
	return math.Round(v*scale) / scale
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func frameTimestamp(startTime string, offset float64) string {
	if startTime == "" {
		return time.Now().UTC().Format(time.RFC3339)
	}

	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		time.RFC3339Nano,
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, startTime); err == nil {
			return parsed.Add(time.Duration(offset * float64(time.Second))).UTC().Format(time.RFC3339)
		}
	}
	return time.Now().UTC().Format(time.RFC3339)
}
