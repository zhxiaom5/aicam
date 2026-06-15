package workers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aicam/internal/db"
	"github.com/aicam/internal/engine"
)

// Analyzer combines FFmpeg frame extraction with sidecar inference.
type Analyzer struct {
	db            *db.Database
	sidecarURL    string
	fps           int
	thumbnailDir  string
	sidecarClient detectClient
	ruleEngine    *engine.RuleEngine
}

type recognizeResponse struct {
	Embedding []float32 `json:"embedding"`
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
}

type detectClient interface {
	Detect(jpegData []byte) (*detectResponse, error)
	Recognize(faceJPEG []byte) (*recognizeResponse, error)
	RecognizeBody(bodyJPEG []byte) (*recognizeResponse, error)
}

func NewAnalyzer(database *db.Database, sidecarBaseURL string, fps int, thumbnailDir string, client detectClient) *Analyzer {
	return &Analyzer{
		db:            database,
		sidecarURL:    sidecarBaseURL,
		fps:           fps,
		thumbnailDir:  thumbnailDir,
		sidecarClient: client,
		ruleEngine:    engine.NewRuleEngine(nil),
	}
}

// AnalyzeVideo extracts frames from a video file and runs inference.
// It supports resuming from a previous offset.
func (a *Analyzer) AnalyzeVideo(vf *db.VideoFile) error {
	if a.sidecarClient == nil {
		return fmt.Errorf("sidecar not available")
	}

	log.Printf("analyzing video %d: %s (offset %.1f)", vf.ID, vf.FileName, vf.LastAnalyzedOffset)
	faceSettings := a.db.GetFaceClusterSettings()
	bodySettings := a.db.GetBodyClusterSettings()

	// Build ffmpeg command with VideoToolbox hardware acceleration
	args := []string{
		"-hwaccel", "videotoolbox",
		"-ss", fmt.Sprintf("%.1f", vf.LastAnalyzedOffset),
		"-i", vf.FilePath,
		"-vf", fmt.Sprintf("fps=%d,scale=1280:720", a.fps),
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-",
	}

	cmd := exec.Command("ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}

	// Capture stderr for diagnostics
	stderr := new(bytes.Buffer)
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg start: %w", err)
	}

	frameCount := 0
	frameOffset := vf.LastAnalyzedOffset
	fpsDuration := 1.0 / float64(a.fps)

	for {
		jpegData, err := nextJPEG(stdout)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("  read frame error: %v", err)
			break
		}

		// Skip empty frames
		if len(jpegData) < 100 {
			continue
		}

		// Run sidecar inference
		result, err := a.sidecarClient.Detect(jpegData)
		if err != nil {
			log.Printf("  sidecar detect error on frame %d: %v", frameCount, err)
			continue
		}
		detectionTimestamp := frameTimestamp(vf.StartTime, frameOffset)
		personResults := make([]engine.PersonResult, 0, len(result.Persons))
		faceResults := make([]engine.FaceResult, 0, len(result.Faces))
		poseResults := make([]engine.PoseResult, 0, len(result.Poses))

		// Save person detections
		for _, p := range result.Persons {
			var bodyEmbeddingBytes []byte
			thumbnailPath := ""
			if p.Confidence >= bodySettings.ConfidenceThreshold && (p.BBox[3]-p.BBox[1]) >= 80 {
				bodyJPEG, cropErr := cropRegionFromJPEG(jpegData, p.BBox, 0.05, 48, 96)
				if cropErr == nil {
					if savedPath, saveErr := a.saveThumbnail("body", bodyJPEG); saveErr == nil {
						thumbnailPath = savedPath
					}
					bodyResult, recErr := a.sidecarClient.RecognizeBody(bodyJPEG)
					if recErr == nil && len(bodyResult.Embedding) > 0 {
						bodyEmbeddingBytes = engine.EncodeEmbedding(bodyResult.Embedding)
					}
				}
			}
			bboxJSON, _ := json.Marshal(p.BBox)
			personResults = append(personResults, engine.PersonResult{BBox: p.BBox})
			a.db.InsertDetection(&db.Detection{
				VideoFileID:    vf.ID,
				CameraID:       vf.CameraID,
				Timestamp:      detectionTimestamp,
				FrameOffsetSec: frameOffset,
				DetectionType:  "person",
				BBox:           string(bboxJSON),
				Confidence:     p.Confidence,
				BodyEmbedding:  bodyEmbeddingBytes,
				ThumbnailPath:  thumbnailPath,
			})
		}

		// Face recognition: crop, recognize, match/create person
		for _, f := range result.Faces {
			if f.Confidence < faceSettings.ConfidenceThreshold {
				continue
			}
			faceResults = append(faceResults, engine.FaceResult{BBox: f.BBox})
			faceJPEG, err := cropFaceFromJPEG(jpegData, f.BBox, 0.2)
			if err != nil {
				log.Printf("  crop face: %v", err)
				continue
			}
			thumbnailPath := ""
			if savedPath, saveErr := a.saveThumbnail("face", faceJPEG); saveErr == nil {
				thumbnailPath = savedPath
			}

			recResult, err := a.sidecarClient.Recognize(faceJPEG)
			if err != nil {
				log.Printf("  recognize: %v", err)
				continue
			}

			bboxJSON, _ := json.Marshal(f.BBox)
			a.db.InsertDetection(&db.Detection{
				VideoFileID:    vf.ID,
				CameraID:       vf.CameraID,
				Timestamp:      detectionTimestamp,
				FrameOffsetSec: frameOffset,
				DetectionType:  "face",
				BBox:           string(bboxJSON),
				Confidence:     f.Confidence,
				FaceEmbedding:  engine.EncodeEmbedding(recResult.Embedding),
				ThumbnailPath:  thumbnailPath,
			})
		}

		// Save pose detections
		for _, p := range result.Poses {
			kpsJSON, _ := json.Marshal(p.Keypoints)
			poseResults = append(poseResults, engine.PoseResult{Keypoints: p.Keypoints})
			a.db.InsertDetection(&db.Detection{
				VideoFileID:    vf.ID,
				CameraID:       vf.CameraID,
				Timestamp:      detectionTimestamp,
				FrameOffsetSec: frameOffset,
				DetectionType:  "pose",
				BBox:           "[]",
				Confidence:     p.Confidence,
				PoseKeypoints:  string(kpsJSON),
			})
		}

		for _, event := range a.ruleEngine.Evaluate(1280, 720, personResults, faceResults, poseResults, map[int]string{}) {
			snapshotPath := ""
			if savedPath, saveErr := a.saveThumbnail("event", jpegData); saveErr == nil {
				snapshotPath = savedPath
			}
			if err := a.db.InsertEvent(&db.Event{
				CameraID:     vf.CameraID,
				EventType:    event.EventType,
				Severity:     event.Severity,
				StartTime:    detectionTimestamp,
				EndTime:      detectionTimestamp,
				Confidence:   event.Confidence,
				SnapshotPath: snapshotPath,
			}); err != nil {
				log.Printf("  insert event: %v", err)
			}
		}

		frameCount++
		frameOffset += fpsDuration

		// Update progress every 30 frames
		if frameCount%30 == 0 {
			a.db.UpdateVideoFileProgress(vf.ID, frameOffset)
		}
	}

	_ = cmd.Wait()

	if err := a.db.ReclusterBodiesForVideo(vf.ID, bodySettings); err != nil {
		log.Printf("  recluster bodies: %v", err)
	}
	if err := a.db.ReclusterFacesForVideo(vf.ID, faceSettings); err != nil {
		log.Printf("  recluster faces: %v", err)
	}
	a.db.UpdateVideoFileStatus(vf.ID, "done")

	log.Printf("  done: %d frames analyzed from %s", frameCount, vf.FileName)
	return nil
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
