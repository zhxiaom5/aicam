package api

import (
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"encoding/json"

	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/zhxiaom5/aicam/internal/gpu"
	"github.com/zhxiaom5/aicam/internal/sidecar"
	"github.com/zhxiaom5/aicam/internal/workers"
)

type Handler struct {
	DB            *db.Database
	SidecarClient *sidecar.Client
	Scanner       *workers.Scanner
	Watcher       *workers.RootWatcher
	SummaryWorker *workers.SummaryWorker
	Password      string
	ThumbnailDir  string
	FrontendFS    http.Handler
}

func NewRouter(h *Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/api/system/status", h.getSystemStatus)
	r.Get("/api/system/timeline", h.getTimeline)
	r.Get("/api/system/inference-status", h.getInferenceStatus)
	r.Get("/api/system/gpu-devices", h.getGPUDevices)
	r.Get("/api/system/cameras", h.getCameras)
	r.Delete("/api/system/cameras/{id}", h.deleteCamera)
	r.Get("/api/tasks", h.getTasks)
	r.Get("/api/tasks/summary", h.getTaskSummaries)
	r.Post("/api/tasks/batch/rerun", h.postBatchRerunTasks)
	r.Post("/api/tasks/batch/reaggregate", h.postBatchReaggregateTasks)
	r.Post("/api/tasks/{id}/rerun", h.postRerunTask)
	r.Post("/api/tasks/{id}/reaggregate", h.postReaggregateTask)
	r.Get("/api/system/scan-candidates", h.getScanCandidates)
	r.Get("/api/system/watch/status", h.getWatchStatus)
	r.Post("/api/system/validate-path", h.postValidatePath)
	r.Post("/api/system/rescan", h.postRescan)
	r.Post("/api/system/watch/start", h.postWatchStart)
	r.Post("/api/system/watch/stop", h.postWatchStop)

	r.Get("/api/search/faces", h.getSearchFaces)
	r.Get("/api/search/bodies", h.getSearchBodies)
	r.Get("/api/search/persons", h.getSearchPersons)
	r.Get("/api/search/events", h.getSearchEvents)
	r.Post("/api/events/{id}/review", h.postReviewEvent)
	r.Get("/api/thumbnails", h.getThumbnail)
	r.Get("/api/videos/{id}/overlay", h.getVideoOverlay)
	r.Get("/api/videos/{id}/stream", h.getVideoStream)

	r.Get("/api/persons", h.getPersons)
	r.Put("/api/persons/{id}", h.updatePerson)
	r.Post("/api/persons/merge", h.mergePersons)
	r.Get("/api/persons/{id}/faces", h.getPersonFaces)
	r.Get("/api/persons/{id}/chart", h.getPersonChart)
	r.Get("/api/bodies", h.getBodies)
	r.Put("/api/bodies/{id}", h.updateBody)
	r.Post("/api/bodies/merge", h.mergeBodies)
	r.Get("/api/bodies/{id}/detections", h.getBodyDetections)
	r.Get("/api/bodies/{id}/chart", h.getBodyChart)
	r.Post("/api/bodies/{id}/link-face", h.linkBodyFace)
	r.Post("/api/bodies/{id}/unlink-face", h.unlinkBodyFace)

	r.Get("/api/settings", h.getSettings)
	r.Put("/api/settings", h.updateSettings)

	r.Get("/api/summaries", h.getSummaries)
	r.Post("/api/summaries/generate", h.postGenerateSummary)

	// Serve React frontend (placeholder)
	if h.FrontendFS != nil {
		r.Handle("/*", h.FrontendFS)
	} else {
		r.HandleFunc("/*", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("AiCam Server Running"))
		})
	}

	return r
}

func parseInt(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	var v int
	if _, err := fmt.Sscanf(s, "%d", &v); err != nil {
		return defaultVal
	}
	return v
}

func parseFloat(s string, defaultVal float64) float64 {
	if s == "" {
		return defaultVal
	}
	var v float64
	if _, err := fmt.Sscanf(s, "%f", &v); err != nil {
		return defaultVal
	}
	return v
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeJSONStatus(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func asString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asBool(v interface{}, fallback bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return fallback
}

func (h *Handler) getSystemStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, h.DB.GetSystemStatus())
}

func (h *Handler) getGPUDevices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, gpu.DetectDevices())
}

func (h *Handler) getCameras(w http.ResponseWriter, r *http.Request) {
	cams, _ := h.DB.GetCameras()
	writeJSON(w, cams)
}

func (h *Handler) deleteCamera(w http.ResponseWriter, r *http.Request) {
	cameraID := parseInt(chi.URLParam(r, "id"), 0)
	if cameraID <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid camera id"})
		return
	}
	result, err := h.DB.DeleteCameraCascade(cameraID)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrCameraNotFound):
			writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "camera not found"})
		case errors.Is(err, db.ErrCameraHasProcessingTasks):
			writeJSONStatus(w, http.StatusConflict, map[string]string{"error": "该摄像头正在分析中，稍后再删"})
		default:
			writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "deleted": result})
}

func (h *Handler) getTasks(w http.ResponseWriter, r *http.Request) {
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	status := r.URL.Query().Get("status")
	date := r.URL.Query().Get("date")
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	offset := parseInt(r.URL.Query().Get("offset"), 0)

	page, err := h.DB.GetAnalysisTasksPage(cameraID, status, date, limit, offset)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, page)
}

func (h *Handler) getTaskSummaries(w http.ResponseWriter, r *http.Request) {
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	status := r.URL.Query().Get("status")
	date := r.URL.Query().Get("date")
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	offset := parseInt(r.URL.Query().Get("offset"), 0)

	page, err := h.DB.GetAnalysisTaskSummariesPage(cameraID, status, date, limit, offset)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, page)
}

func (h *Handler) postRerunTask(w http.ResponseWriter, r *http.Request) {
	taskID := parseInt(chi.URLParam(r, "id"), 0)
	if taskID <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid task id"})
		return
	}
	newTaskID, err := h.DB.RerunAnalysisTask(taskID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "task_id": newTaskID})
}

func (h *Handler) postReaggregateTask(w http.ResponseWriter, r *http.Request) {
	taskID := parseInt(chi.URLParam(r, "id"), 0)
	if taskID <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid task id"})
		return
	}
	videoFileID, cameraID, summaryDate, err := h.DB.ReaggregateAnalysisTask(taskID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if h.SummaryWorker != nil && summaryDate != "" && cameraID > 0 {
		if _, err := h.SummaryWorker.GenerateForDateRange(summaryDate, summaryDate, []int{cameraID}); err != nil {
			writeJSON(w, map[string]any{
				"status":        "warning",
				"video_file_id": videoFileID,
				"message":       fmt.Sprintf("reaggregate completed but summary refresh failed: %v", err),
			})
			return
		}
	}
	writeJSON(w, map[string]any{"status": "ok", "video_file_id": videoFileID})
}

func (h *Handler) postBatchRerunTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CameraIDs []int    `json:"camera_ids"`
		Dates     []string `json:"dates"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	body.CameraIDs = uniqueInts(body.CameraIDs)
	body.Dates = uniqueNonEmptyStrings(body.Dates)
	if len(body.CameraIDs) == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "camera_ids is required"})
		return
	}
	if len(body.Dates) == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "dates is required"})
		return
	}
	videos, err := h.DB.ListVideoFilesForCameraDates(body.CameraIDs, body.Dates)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	results := make([]map[string]any, 0, len(videos))
	successCount := 0
	for _, video := range videos {
		newTaskID, _, _, err := h.DB.RerunAnalysisVideoFile(video.ID)
		if err != nil {
			results = append(results, map[string]any{
				"video_file_id": video.ID,
				"camera_id":     video.CameraID,
				"date":          dateOnly(video.StartTime),
				"status":        "error",
				"error":         err.Error(),
			})
			continue
		}
		successCount++
		results = append(results, map[string]any{
			"video_file_id": video.ID,
			"camera_id":     video.CameraID,
			"date":          dateOnly(video.StartTime),
			"status":        "ok",
			"new_task_id":   newTaskID,
		})
	}
	writeJSON(w, map[string]any{
		"status":        "ok",
		"success_count": successCount,
		"failure_count": len(videos) - successCount,
		"results":       results,
	})
}

func (h *Handler) postBatchReaggregateTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CameraIDs []int    `json:"camera_ids"`
		Dates     []string `json:"dates"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	body.CameraIDs = uniqueInts(body.CameraIDs)
	body.Dates = uniqueNonEmptyStrings(body.Dates)
	if len(body.CameraIDs) == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "camera_ids is required"})
		return
	}
	if len(body.Dates) == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "dates is required"})
		return
	}
	videos, err := h.DB.ListVideoFilesForCameraDates(body.CameraIDs, body.Dates)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	results := make([]map[string]any, 0, len(videos))
	successCount := 0
	summaryTargets := map[string][]int{}
	for _, video := range videos {
		videoFileID, cameraID, summaryDate, err := h.DB.ReaggregateVideoFile(video.ID)
		if err != nil {
			results = append(results, map[string]any{
				"video_file_id": video.ID,
				"camera_id":     video.CameraID,
				"date":          dateOnly(video.StartTime),
				"status":        "error",
				"error":         err.Error(),
			})
			continue
		}
		if summaryDate != "" && cameraID > 0 {
			summaryTargets[summaryDate] = append(summaryTargets[summaryDate], cameraID)
		}
		successCount++
		results = append(results, map[string]any{
			"video_file_id": videoFileID,
			"camera_id":     cameraID,
			"date":          summaryDate,
			"status":        "ok",
		})
	}
	if h.SummaryWorker != nil {
		for summaryDate, cameraIDs := range summaryTargets {
			cameraIDs = uniqueInts(cameraIDs)
			if _, err := h.SummaryWorker.GenerateForDateRange(summaryDate, summaryDate, cameraIDs); err != nil {
				results = append(results, map[string]any{
					"date":       summaryDate,
					"camera_ids": cameraIDs,
					"status":     "warning",
					"error":      err.Error(),
				})
			}
		}
	}
	writeJSON(w, map[string]any{
		"status":        "ok",
		"success_count": successCount,
		"failure_count": len(videos) - successCount,
		"results":       results,
	})
}

func uniqueInts(values []int) []int {
	seen := make(map[int]struct{}, len(values))
	result := make([]int, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Ints(result)
	return result
}

func uniqueNonEmptyStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func dateOnly(value string) string {
	if len(value) >= len("2006-01-02") {
		return value[:len("2006-01-02")]
	}
	return value
}

func (h *Handler) getScanCandidates(w http.ResponseWriter, r *http.Request) {
	if h.Scanner == nil {
		writeJSON(w, map[string]interface{}{"video_roots": []struct{}{}})
		return
	}
	candidates, err := h.Scanner.GetScanCandidates()
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, candidates)
}

func (h *Handler) getWatchStatus(w http.ResponseWriter, r *http.Request) {
	if h.Watcher == nil {
		writeJSON(w, workers.WatchStatus{})
		return
	}
	writeJSON(w, h.Watcher.Status())
}

func (h *Handler) postValidatePath(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]interface{}{"valid": false, "error": "invalid body"})
		return
	}
	info, err := os.Stat(body.Path)
	if err != nil {
		writeJSON(w, map[string]interface{}{"valid": false, "error": err.Error()})
		return
	}
	if !info.IsDir() {
		writeJSON(w, map[string]interface{}{"valid": false, "error": "path is not a directory"})
		return
	}
	if _, err := os.ReadDir(body.Path); err != nil {
		writeJSON(w, map[string]interface{}{"valid": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"valid": true})
}

func (h *Handler) postRescan(w http.ResponseWriter, r *http.Request) {
	if h.Scanner == nil {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "message": "scanner not configured"})
		return
	}
	if err := workers.ValidateGPUOnly(h.SidecarClient); err != nil {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "message": err.Error()})
		return
	}
	var req workers.ScanRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	result := h.Scanner.ScanWithRequest(req)
	if len(result.Errors) > 0 {
		writeJSON(w, map[string]interface{}{
			"status":  "ok",
			"message": "rescan completed with errors",
			"result":  result,
		})
		return
	}
	if h.SummaryWorker != nil && strings.EqualFold(req.Mode, "history") {
		for _, date := range normalizeHistorySummaryDates(req.Dates) {
			if _, err := h.SummaryWorker.GenerateForDateRange(date, date, req.CameraIDs); err != nil {
				writeJSON(w, map[string]interface{}{
					"status":  "warning",
					"message": fmt.Sprintf("rescan completed but summary backfill failed for %s: %v", date, err),
					"result":  result,
				})
				return
			}
		}
	}
	writeJSON(w, map[string]interface{}{
		"status":  "ok",
		"message": "rescan completed",
		"result":  result,
	})
}

func normalizeHistorySummaryDates(rawDates []string) []string {
	if len(rawDates) == 0 {
		return nil
	}
	uniq := map[string]struct{}{}
	for _, raw := range rawDates {
		if len(raw) < 8 {
			continue
		}
		if t, err := time.Parse("20060102", raw[:8]); err == nil {
			uniq[t.Format("2006-01-02")] = struct{}{}
		}
	}
	out := make([]string, 0, len(uniq))
	for date := range uniq {
		out = append(out, date)
	}
	sort.Strings(out)
	return out
}

func (h *Handler) postWatchStart(w http.ResponseWriter, r *http.Request) {
	if h.Watcher == nil {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "message": "watcher not configured"})
		return
	}
	if err := workers.ValidateGPUOnly(h.SidecarClient); err != nil {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "message": err.Error()})
		return
	}
	if err := h.Watcher.Start(); err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"status": "error", "message": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"status": "ok", "watch": h.Watcher.Status()})
}

func (h *Handler) postWatchStop(w http.ResponseWriter, r *http.Request) {
	if h.Watcher == nil {
		writeJSON(w, map[string]string{"status": "error", "message": "watcher not configured"})
		return
	}
	if err := h.Watcher.Stop(); err != nil {
		writeJSON(w, map[string]string{"status": "error", "message": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"status": "ok", "watch": h.Watcher.Status()})
}

func (h *Handler) getSearchFaces(w http.ResponseWriter, r *http.Request) {
	personID := parseInt(r.URL.Query().Get("person_id"), 0)
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	dateFrom := r.URL.Query().Get("date_from")
	dateTo := r.URL.Query().Get("date_to")
	page := parseInt(r.URL.Query().Get("page"), 1)
	pageSize := parseInt(r.URL.Query().Get("page_size"), 50)

	var (
		results []db.SearchResult
		total   int
		err     error
	)
	if r.URL.Query().Get("view") == "raw" {
		results, total, err = h.DB.SearchRawFaces(personID, cameraID, dateFrom, dateTo, page, pageSize)
	} else {
		results, total, err = h.DB.SearchFaces(personID, cameraID, dateFrom, dateTo, page, pageSize)
	}
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{
		"total": total, "page": page, "page_size": pageSize,
		"results": results,
	})
}

func (h *Handler) getVideoStream(w http.ResponseWriter, r *http.Request) {
	videoFileID := parseInt(chi.URLParam(r, "id"), 0)
	if videoFileID <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid video file id"})
		return
	}
	vf, err := h.DB.GetVideoFileByID(videoFileID)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "video file not found"})
		return
	}
	file, err := os.Open(vf.FilePath)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, fs.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeJSONStatus(w, status, map[string]string{"error": err.Error()})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if contentType := mime.TypeByExtension(filepath.Ext(vf.FileName)); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, vf.FileName, info.ModTime(), file)
}

func (h *Handler) getThumbnail(w http.ResponseWriter, r *http.Request) {
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "missing thumbnail path"})
		return
	}
	if h.ThumbnailDir == "" {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]string{"error": "thumbnail storage not configured"})
		return
	}

	target := rawPath
	if !filepath.IsAbs(target) {
		target = filepath.Join(h.ThumbnailDir, filepath.Base(target))
	}
	cleanTarget := filepath.Clean(target)
	baseDir, err := filepath.Abs(h.ThumbnailDir)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	targetAbs, err := filepath.Abs(cleanTarget)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !strings.HasPrefix(targetAbs, baseDir+string(os.PathSeparator)) && targetAbs != baseDir {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{"error": "thumbnail path outside storage"})
		return
	}

	file, err := os.Open(targetAbs)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, fs.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeJSONStatus(w, status, map[string]string{"error": err.Error()})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, filepath.Base(targetAbs), info.ModTime(), file)
}

func (h *Handler) getSearchPersons(w http.ResponseWriter, r *http.Request) {
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	dateFrom := r.URL.Query().Get("date_from")
	dateTo := r.URL.Query().Get("date_to")
	category := r.URL.Query().Get("category")

	results, err := h.DB.SearchPersons(cameraID, dateFrom, dateTo, category)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"results": results})
}

func (h *Handler) getSearchBodies(w http.ResponseWriter, r *http.Request) {
	bodyID := parseInt(r.URL.Query().Get("body_id"), 0)
	linkedPersonID := parseInt(r.URL.Query().Get("linked_person_id"), 0)
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	dateFrom := r.URL.Query().Get("date_from")
	dateTo := r.URL.Query().Get("date_to")
	page := parseInt(r.URL.Query().Get("page"), 1)
	pageSize := parseInt(r.URL.Query().Get("page_size"), 50)

	var (
		results []db.SearchResult
		total   int
		err     error
	)
	if r.URL.Query().Get("view") == "raw" {
		results, total, err = h.DB.SearchRawBodies(bodyID, linkedPersonID, cameraID, dateFrom, dateTo, page, pageSize)
	} else {
		results, total, err = h.DB.SearchBodies(bodyID, linkedPersonID, cameraID, dateFrom, dateTo, page, pageSize)
	}
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{
		"total": total, "page": page, "page_size": pageSize,
		"results": results,
	})
}

func (h *Handler) getSearchEvents(w http.ResponseWriter, r *http.Request) {
	eventType := r.URL.Query().Get("event_type")
	cameraID := parseInt(r.URL.Query().Get("camera_id"), 0)
	severity := r.URL.Query().Get("severity")
	dateFrom := r.URL.Query().Get("date_from")
	dateTo := r.URL.Query().Get("date_to")
	page := parseInt(r.URL.Query().Get("page"), 1)
	if page < 1 {
		page = 1
	}
	pageSize := parseInt(r.URL.Query().Get("page_size"), 50)
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	var reviewed *bool
	if rv := r.URL.Query().Get("reviewed"); rv != "" {
		b := rv == "true" || rv == "1"
		reviewed = &b
	}

	if r.URL.Query().Get("view") == "raw" {
		results, total, err := h.DB.SearchRawEventEvidence(eventType, severity, cameraID, dateFrom, dateTo, reviewed, page, pageSize)
		if err != nil {
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]interface{}{
			"total": total, "page": page, "page_size": pageSize,
			"results": results,
		})
		return
	}

	results, err := h.DB.GetEvents(eventType, severity, cameraID, dateFrom, dateTo, reviewed)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	if results == nil {
		results = []db.EventResult{}
	}
	total := len(results)
	offset := (page - 1) * pageSize
	if offset >= total {
		results = []db.EventResult{}
	} else {
		end := offset + pageSize
		if end > total {
			end = total
		}
		results = results[offset:end]
	}
	writeJSON(w, map[string]interface{}{
		"total": total, "page": page, "page_size": pageSize,
		"results": results,
	})
}

func (h *Handler) getVideoOverlay(w http.ResponseWriter, r *http.Request) {
	videoFileID := parseInt(chi.URLParam(r, "id"), 0)
	if videoFileID <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid video id"})
		return
	}
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	appearanceID := parseInt(r.URL.Query().Get("appearance_id"), 0)
	eventID := parseInt(r.URL.Query().Get("event_id"), 0)
	startOffsetSec := parseFloat(r.URL.Query().Get("start_offset_sec"), 0)
	endOffsetSec := parseFloat(r.URL.Query().Get("end_offset_sec"), 0)
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))

	timeline, err := h.DB.GetVideoOverlayTimeline(videoFileID, mode, appearanceID, eventID, startOffsetSec, endOffsetSec, scope)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, timeline)
}

func (h *Handler) postReviewEvent(w http.ResponseWriter, r *http.Request) {
	eventID := parseInt(chi.URLParam(r, "id"), 0)
	if eventID == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid event id"})
		return
	}
	var payload struct {
		Reviewed *bool `json:"reviewed"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&payload)
	}
	reviewed := true
	if payload.Reviewed != nil {
		reviewed = *payload.Reviewed
	}
	if err := h.DB.UpdateEventReviewed(eventID, reviewed); err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "reviewed": reviewed})
}

func (h *Handler) getPersons(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	persons, err := h.DB.GetPersons(category)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	if persons == nil {
		persons = []db.Person{}
	}
	writeJSON(w, persons)
}

func (h *Handler) getBodies(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	items, err := h.DB.GetBodies(category)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	if items == nil {
		items = []db.BodyIdentity{}
	}
	writeJSON(w, items)
}

func (h *Handler) updatePerson(w http.ResponseWriter, r *http.Request) {
	id := parseInt(chi.URLParam(r, "id"), 0)
	if id == 0 {
		writeJSON(w, map[string]string{"error": "invalid id"})
		return
	}
	var body struct {
		Label    string `json:"label"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]string{"error": "invalid body"})
		return
	}
	if err := h.DB.UpdatePerson(id, body.Label, body.Category); err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) updateBody(w http.ResponseWriter, r *http.Request) {
	id := parseInt(chi.URLParam(r, "id"), 0)
	if id == 0 {
		writeJSON(w, map[string]string{"error": "invalid id"})
		return
	}
	var body struct {
		Label    string `json:"label"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]string{"error": "invalid body"})
		return
	}
	if err := h.DB.UpdateBody(id, body.Label, body.Category); err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) mergePersons(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PersonIDs   []int  `json:"person_ids"`
		TargetID    int    `json:"target_id"`
		TargetLabel string `json:"target_label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]string{"error": "invalid body"})
		return
	}
	if err := h.DB.MergePersons(body.PersonIDs, body.TargetID, body.TargetLabel); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) mergeBodies(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BodyIDs     []int  `json:"body_ids"`
		TargetID    int    `json:"target_id"`
		TargetLabel string `json:"target_label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]string{"error": "invalid body"})
		return
	}
	if err := h.DB.MergeBodies(body.BodyIDs, body.TargetID, body.TargetLabel); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) getPersonFaces(w http.ResponseWriter, r *http.Request) {
	personID := parseInt(chi.URLParam(r, "id"), 0)
	if personID == 0 {
		writeJSON(w, map[string]string{"error": "invalid person_id"})
		return
	}
	results, err := h.DB.GetPersonFaces(personID)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, results)
}

func (h *Handler) getBodyDetections(w http.ResponseWriter, r *http.Request) {
	bodyID := parseInt(chi.URLParam(r, "id"), 0)
	if bodyID == 0 {
		writeJSON(w, []struct{}{})
		return
	}
	results, err := h.DB.GetBodyDetections(bodyID)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, results)
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.DB.GetSettings()
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, settings)
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var settings map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		writeJSON(w, map[string]string{"error": "invalid body"})
		return
	}
	if err := validateFaceRecognitionSettings(settings); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if rawCategories, ok := settings["identity_categories"]; ok {
		categories, err := validateIdentityCategories(rawCategories)
		if err != nil {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		settings["identity_categories"] = categories
	}
	if rawRoots, ok := settings["video_roots"]; ok {
		roots := make([]db.VideoRoot, 0)
		if arr, ok := rawRoots.([]interface{}); ok {
			for _, item := range arr {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				roots = append(roots, db.VideoRoot{
					Name:         asString(m["name"]),
					Path:         asString(m["path"]),
					Enabled:      asBool(m["enabled"], true),
					WatchEnabled: asBool(m["watch_enabled"], false),
				})
			}
		}
		if _, err := h.DB.UpsertVideoRoots(roots); err != nil {
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
	}
	if err := h.DB.SaveSettings(settings); err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func validateFaceRecognitionSettings(settings map[string]interface{}) error {
	if value, ok := settings["inference_backend_mode"]; ok {
		mode, ok := value.(string)
		if !ok || (mode != "auto" && mode != "mac_coreml" && mode != "nvidia_cuda") {
			return fmt.Errorf("inference_backend_mode must be auto, mac_coreml, or nvidia_cuda")
		}
	}
	if value, ok := settings["inference_gpu_device_id"]; ok {
		if _, ok := value.(string); !ok {
			return fmt.Errorf("inference_gpu_device_id must be a string")
		}
	}
	if value, ok := settings["inference_gpu_device_name"]; ok {
		if _, ok := value.(string); !ok {
			return fmt.Errorf("inference_gpu_device_name must be a string")
		}
	}
	if value, ok := settings["frame_extraction_mode"]; ok {
		mode, ok := value.(string)
		if !ok || (mode != "fps" && mode != "keyframe" && mode != "seek") {
			return fmt.Errorf("frame_extraction_mode must be fps, keyframe, or seek")
		}
	}
	if value, ok := settings["frame_interval_sec"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.2 || num > 60 {
			return fmt.Errorf("frame_interval_sec must be between 0.2 and 60")
		}
	}
	if value, ok := settings["seek_batch_size"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 1 || num > 16 || num != float64(int(num)) {
			return fmt.Errorf("seek_batch_size must be an integer between 1 and 16")
		}
	}
	if value, ok := settings["face_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.5 || num > 0.99 {
			return fmt.Errorf("face_confidence must be between 0.5 and 0.99")
		}
	}
	if value, ok := settings["face_min_cluster_samples"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 2 || num > 100 || num != float64(int(num)) {
			return fmt.Errorf("face_min_cluster_samples must be an integer between 2 and 100")
		}
	}
	if value, ok := settings["face_cluster_distance_threshold"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("face_cluster_distance_threshold must be between 0.1 and 1")
		}
	}
	if value, ok := settings["body_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.3 || num > 0.99 {
			return fmt.Errorf("body_confidence must be between 0.3 and 0.99")
		}
	}
	if value, ok := settings["body_min_cluster_samples"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 2 || num > 100 || num != float64(int(num)) {
			return fmt.Errorf("body_min_cluster_samples must be an integer between 2 and 100")
		}
	}
	if value, ok := settings["body_cluster_distance_threshold"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("body_cluster_distance_threshold must be between 0.1 and 1")
		}
	}
	if value, ok := settings["danger_zone_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("danger_zone_confidence must be between 0.1 and 1")
		}
	}
	if value, ok := settings["fall_aspect_ratio_threshold"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 1 || num > 5 {
			return fmt.Errorf("fall_aspect_ratio_threshold must be between 1 and 5")
		}
	}
	if value, ok := settings["fall_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("fall_confidence must be between 0.1 and 1")
		}
	}
	if value, ok := settings["child_alone_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("child_alone_confidence must be between 0.1 and 1")
		}
	}
	if value, ok := settings["stranger_near_child_distance_ratio"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.01 || num > 1 {
			return fmt.Errorf("stranger_near_child_distance_ratio must be between 0.01 and 1")
		}
	}
	if value, ok := settings["stranger_near_child_confidence"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0.1 || num > 1 {
			return fmt.Errorf("stranger_near_child_confidence must be between 0.1 and 1")
		}
	}
	if value, ok := settings["danger_min_event_frames"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 1 || num > 10 || num != float64(int(num)) {
			return fmt.Errorf("danger_min_event_frames must be an integer between 1 and 10")
		}
	}
	if value, ok := settings["danger_fall_min_duration_sec"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0 || num > 300 {
			return fmt.Errorf("danger_fall_min_duration_sec must be between 0 and 300")
		}
	}
	if value, ok := settings["danger_zone_min_duration_sec"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 0 || num > 300 {
			return fmt.Errorf("danger_zone_min_duration_sec must be between 0 and 300")
		}
	}
	if value, ok := settings["danger_still_min_duration_sec"]; ok {
		num, ok := numericSetting(value)
		if !ok || num < 5 || num > 3600 {
			return fmt.Errorf("danger_still_min_duration_sec must be between 5 and 3600")
		}
	}
	if value, ok := settings["identity_categories"]; ok {
		if _, err := validateIdentityCategories(value); err != nil {
			return err
		}
	}
	return nil
}

func validateIdentityCategories(raw interface{}) ([]db.IdentityCategory, error) {
	inputCategories := coerceIdentityCategoriesForValidation(raw)
	if len(inputCategories) == 0 {
		return nil, fmt.Errorf("identity_categories must include reserved categories")
	}
	categories := db.NormalizeIdentityCategories(raw)

	allowedValue := regexp.MustCompile(`^[a-z0-9_-]+$`)
	seen := make(map[string]struct{}, len(inputCategories))
	required := map[string]bool{
		"child":    false,
		"family":   false,
		"stranger": false,
		"unknown":  false,
	}

	for _, category := range inputCategories {
		value := strings.TrimSpace(category.Value)
		label := strings.TrimSpace(category.Label)
		if value == "" {
			return nil, fmt.Errorf("identity_categories value must not be empty")
		}
		if label == "" {
			return nil, fmt.Errorf("identity_categories label must not be empty")
		}
		if !allowedValue.MatchString(value) {
			return nil, fmt.Errorf("identity_categories value %q must contain only lowercase letters, numbers, underscores, or hyphens", value)
		}
		if _, exists := seen[value]; exists {
			return nil, fmt.Errorf("identity_categories value %q is duplicated", value)
		}
		seen[value] = struct{}{}
		if _, ok := required[value]; ok {
			required[value] = true
		}
	}

	for value, present := range required {
		if !present {
			return nil, fmt.Errorf("identity_categories must include reserved category %q", value)
		}
	}
	return categories, nil
}

func coerceIdentityCategoriesForValidation(raw interface{}) []db.IdentityCategory {
	switch values := raw.(type) {
	case []db.IdentityCategory:
		return values
	case []interface{}:
		items := make([]db.IdentityCategory, 0, len(values))
		for _, rawItem := range values {
			item, ok := rawItem.(map[string]interface{})
			if !ok {
				continue
			}
			items = append(items, db.IdentityCategory{
				Value:   asString(item["value"]),
				Label:   asString(item["label"]),
				Builtin: asBool(item["builtin"], false),
			})
		}
		return items
	case []map[string]interface{}:
		items := make([]db.IdentityCategory, 0, len(values))
		for _, item := range values {
			items = append(items, db.IdentityCategory{
				Value:   asString(item["value"]),
				Label:   asString(item["label"]),
				Builtin: asBool(item["builtin"], false),
			})
		}
		return items
	default:
		return nil
	}
}

func numericSetting(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil
	default:
		return 0, false
	}
}

func (h *Handler) getInferenceStatus(w http.ResponseWriter, r *http.Request) {
	settings := map[string]interface{}{}
	if h.DB != nil {
		if loaded, err := h.DB.GetSettings(); err == nil {
			settings = loaded
		}
	}
	config := map[string]string{
		"inference_backend_mode":  asString(settings["inference_backend_mode"]),
		"inference_gpu_device_id": asString(settings["inference_gpu_device_id"]),
	}
	if h.SidecarClient == nil {
		writeJSON(w, map[string]interface{}{
			"ready":  false,
			"config": config,
			"error":  "sidecar not configured",
		})
		return
	}
	st, err := h.SidecarClient.Status()
	if err != nil {
		writeJSON(w, map[string]interface{}{
			"ready":  false,
			"config": config,
			"error":  err.Error(),
		})
		return
	}
	if st.Config == nil {
		st.Config = config
	}
	writeJSON(w, st)
}

func (h *Handler) getSummaries(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		// Default to today
		date = time.Now().Format("2006-01-02")
	}

	// Optional camera_id filter
	var cameraID *int
	if cid := r.URL.Query().Get("camera_id"); cid != "" {
		var id int
		if _, err := fmt.Sscanf(cid, "%d", &id); err == nil {
			cameraID = &id
		}
	}

	results, err := h.DB.GetSummaries(date, cameraID)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	if results == nil {
		results = []db.DailySummary{}
	}
	writeJSON(w, results)
}

func (h *Handler) getTimeline(w http.ResponseWriter, r *http.Request) {
	data, err := h.DB.GetTimelineData()
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, data)
}

func (h *Handler) getPersonChart(w http.ResponseWriter, r *http.Request) {
	personID := parseInt(chi.URLParam(r, "id"), 0)
	if personID == 0 {
		writeJSON(w, []struct{}{})
		return
	}
	data, err := h.DB.GetPersonChart(personID)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, data)
}

func (h *Handler) getBodyChart(w http.ResponseWriter, r *http.Request) {
	bodyID := parseInt(chi.URLParam(r, "id"), 0)
	if bodyID == 0 {
		writeJSON(w, []struct{}{})
		return
	}
	data, err := h.DB.GetBodyChart(bodyID)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, data)
}

func (h *Handler) linkBodyFace(w http.ResponseWriter, r *http.Request) {
	bodyID := parseInt(chi.URLParam(r, "id"), 0)
	if bodyID == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid body id"})
		return
	}
	var payload struct {
		PersonID int `json:"person_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.PersonID == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := h.DB.LinkBodyToFace(bodyID, payload.PersonID); err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) unlinkBodyFace(w http.ResponseWriter, r *http.Request) {
	bodyID := parseInt(chi.URLParam(r, "id"), 0)
	if bodyID == 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid body id"})
		return
	}
	if err := h.DB.UnlinkBodyFromFace(bodyID); err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *Handler) postGenerateSummary(w http.ResponseWriter, r *http.Request) {
	if h.SummaryWorker == nil {
		writeJSON(w, map[string]string{"status": "error", "message": "summary worker not configured"})
		return
	}

	var req struct {
		DateFrom  string `json:"date_from"`
		DateTo    string `json:"date_to"`
		CameraIDs []int  `json:"camera_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]string{"status": "error", "message": "invalid request"})
		return
	}

	if req.DateFrom == "" {
		// Default to yesterday
		req.DateFrom = time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	}
	if req.DateTo == "" {
		req.DateTo = req.DateFrom
	}

	count, err := h.SummaryWorker.GenerateForDateRange(req.DateFrom, req.DateTo, req.CameraIDs)
	if err != nil {
		writeJSON(w, map[string]interface{}{
			"status": "error", "message": err.Error(),
		})
		return
	}

	writeJSON(w, map[string]interface{}{
		"status": "ok", "summaries_generated": count,
	})
}
