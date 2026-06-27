package workers

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
)

type Scanner struct {
	db           *db.Database
	defaultRoot  string
	extensions   map[string]bool
	reFileTime   *regexp.Regexp
	analysisGate func() error
}

type ScanRequest struct {
	RootIDs   []int    `json:"root_ids"`
	CameraIDs []int    `json:"camera_ids"`
	Dates     []string `json:"dates"`
	Mode      string   `json:"mode"`
}

type ScanResult struct {
	CamerasFound   int              `json:"cameras_found"`
	NewVideos      int              `json:"new_videos"`
	ExistingVideos int              `json:"existing_videos"`
	TotalVideos    int              `json:"total_videos"`
	QueuedTasks    int              `json:"queued_tasks"`
	Errors         []string         `json:"errors"`
	Roots          []RootScanResult `json:"roots"`
}

type RootScanResult struct {
	RootID         int      `json:"root_id"`
	RootName       string   `json:"root_name"`
	RootPath       string   `json:"root_path"`
	CamerasFound   int      `json:"cameras_found"`
	NewVideos      int      `json:"new_videos"`
	ExistingVideos int      `json:"existing_videos"`
	TotalVideos    int      `json:"total_videos"`
	QueuedTasks    int      `json:"queued_tasks"`
	Errors         []string `json:"errors"`
}

type ScanCandidates struct {
	VideoRoots []RootCandidate `json:"video_roots"`
}

type RootCandidate struct {
	ID      int               `json:"id"`
	Name    string            `json:"name"`
	Path    string            `json:"path"`
	Cameras []CameraCandidate `json:"cameras"`
}

type CameraCandidate struct {
	Name  string   `json:"name"`
	Dates []string `json:"dates"`
}

func NewScanner(database *db.Database, videoRoot string, exts []string) *Scanner {
	extMap := make(map[string]bool)
	for _, e := range exts {
		extMap[strings.ToLower(e)] = true
	}
	return &Scanner{
		db:          database,
		defaultRoot: videoRoot,
		extensions:  extMap,
		reFileTime:  regexp.MustCompile(`-(\d{8})-(\d{6})-\d+\.mp4$`),
	}
}

func (s *Scanner) SetAnalysisGate(gate func() error) {
	s.analysisGate = gate
}

func (s *Scanner) Scan() *ScanResult {
	return s.ScanWithRequest(ScanRequest{Mode: "all"})
}

func (s *Scanner) ScanWithRequest(req ScanRequest) *ScanResult {
	res := &ScanResult{}
	roots, err := s.effectiveRoots()
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		return res
	}
	_ = s.db.CleanupLegacyCameraDuplicates()
	rootSet := intSet(req.RootIDs)
	cameraSet := intSet(req.CameraIDs)
	dateSet := stringSet(req.Dates)

	for _, root := range roots {
		if !root.Enabled {
			continue
		}
		if len(rootSet) > 0 && !rootSet[root.ID] {
			continue
		}
		rootRes := s.scanRoot(root, cameraSet, dateSet, req.Mode)
		res.CamerasFound += rootRes.CamerasFound
		res.NewVideos += rootRes.NewVideos
		res.ExistingVideos += rootRes.ExistingVideos
		res.TotalVideos += rootRes.TotalVideos
		res.QueuedTasks += rootRes.QueuedTasks
		res.Errors = append(res.Errors, rootRes.Errors...)
		res.Roots = append(res.Roots, rootRes)

		var lastErr *string
		if len(rootRes.Errors) > 0 {
			last := strings.Join(rootRes.Errors, "; ")
			lastErr = &last
		}
		_ = s.db.UpdateVideoRootScanState(root.ID, time.Now().Format(time.RFC3339), lastErr)
	}
	return res
}

func (s *Scanner) GetScanCandidates() (*ScanCandidates, error) {
	roots, err := s.effectiveRoots()
	if err != nil {
		return nil, err
	}
	result := &ScanCandidates{VideoRoots: []RootCandidate{}}
	for _, root := range roots {
		rootCand := RootCandidate{ID: root.ID, Name: root.Name, Path: root.Path}
		entries, err := os.ReadDir(root.Path)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if shouldSkipSystemDir(name) {
				continue
			}
			camPath := filepath.Join(root.Path, name)
			dateDirs, err := os.ReadDir(camPath)
			if err != nil {
				continue
			}
			dates := make([]string, 0, len(dateDirs))
			for _, dd := range dateDirs {
				if dd.IsDir() && len(dd.Name()) >= 8 && !strings.HasPrefix(dd.Name(), "@") && !strings.HasPrefix(dd.Name(), ".") {
					dates = append(dates, dd.Name())
				}
			}
			sort.Strings(dates)
			rootCand.Cameras = append(rootCand.Cameras, CameraCandidate{Name: name, Dates: dates})
		}
		sort.Slice(rootCand.Cameras, func(i, j int) bool { return rootCand.Cameras[i].Name < rootCand.Cameras[j].Name })
		result.VideoRoots = append(result.VideoRoots, rootCand)
	}
	return result, nil
}

func (s *Scanner) scanRoot(root db.VideoRoot, cameraSet map[int]bool, dateSet map[string]bool, mode string) RootScanResult {
	rootRes := RootScanResult{RootID: root.ID, RootName: root.Name, RootPath: root.Path}
	entries, err := os.ReadDir(root.Path)
	if err != nil {
		rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("read video root %s: %v", root.Path, err))
		return rootRes
	}

	existingCams, _ := s.db.GetCameras()
	cameraNameToID := map[string]int{}
	for _, cam := range existingCams {
		if cam.RootID == root.ID {
			cameraNameToID[cam.Name] = cam.ID
		}
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if shouldSkipSystemDir(name) {
			continue
		}

		cam, err := s.db.FindOrCreateCamera(root.ID, name, filepath.Join(root.Path, name))
		if err != nil {
			rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("register camera %s: %v", name, err))
			continue
		}
		cameraNameToID[name] = cam.ID
		if len(cameraSet) > 0 && !cameraSet[cam.ID] {
			continue
		}

		rootRes.CamerasFound++
		camPath := filepath.Join(root.Path, name)
		dateDirs, err := os.ReadDir(camPath)
		if err != nil {
			rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("read camera dir %s: %v", name, err))
			continue
		}

		for _, dd := range dateDirs {
			if !dd.IsDir() || strings.HasPrefix(dd.Name(), "@") || strings.HasPrefix(dd.Name(), ".") || len(dd.Name()) < 8 {
				continue
			}
			if len(dateSet) > 0 && !dateSet[dd.Name()] {
				continue
			}
			dateDirPath := filepath.Join(camPath, dd.Name())
			files, err := os.ReadDir(dateDirPath)
			if err != nil {
				rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("read date dir %s: %v", dd.Name(), err))
				continue
			}
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				ext := strings.ToLower(filepath.Ext(f.Name()))
				if !s.extensions[ext] {
					continue
				}
				filePath := filepath.Join(dateDirPath, f.Name())
				if s.analysisGate != nil {
					if err := s.analysisGate(); err != nil {
						rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("skip video %s: %v", f.Name(), err))
						continue
					}
				}
				info, err := f.Info()
				if err != nil {
					continue
				}
				existing, _ := s.db.FindVideoFileByPath(filePath)
				if existing != nil {
					rootRes.ExistingVideos++
					rootRes.TotalVideos++
					if existing.CameraID != cam.ID || existing.RootID != root.ID {
						if err := s.db.ReassignCameraReferences(existing.CameraID, cam.ID, root.ID); err != nil {
							rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("remap camera refs for %s: %v", f.Name(), err))
							continue
						}
						existing.CameraID = cam.ID
						existing.RootID = root.ID
					}
					if existing.Status != "done" {
						if err := s.db.UpdateVideoFileStatus(existing.ID, "pending"); err != nil {
							rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("reset video %s: %v", f.Name(), err))
							continue
						}
						if created, err := s.db.EnsureAnalysisTask(existing.ID, "analyze"); err != nil {
							rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("ensure task %s: %v", f.Name(), err))
						} else if created {
							rootRes.QueuedTasks++
						}
					}
					continue
				}
				vf := &db.VideoFile{
					RootID:    root.ID,
					CameraID:  cam.ID,
					FilePath:  filePath,
					FileName:  f.Name(),
					StartTime: s.ParseFileTime(f.Name()),
					FileSize:  info.Size(),
					Status:    "pending",
				}
				if err := s.db.InsertVideoFile(vf); err != nil {
					rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("insert video %s: %v", f.Name(), err))
					continue
				}
				if created, err := s.db.EnsureAnalysisTask(vf.ID, "analyze"); err != nil {
					rootRes.Errors = append(rootRes.Errors, fmt.Sprintf("ensure task %s: %v", f.Name(), err))
				} else if created {
					rootRes.QueuedTasks++
				}
				rootRes.NewVideos++
				rootRes.TotalVideos++
			}
		}
	}
	return rootRes
}

func (s *Scanner) IndexFile(root db.VideoRoot, filePath string) error {
	if !s.extensions[strings.ToLower(filepath.Ext(filePath))] {
		return nil
	}
	if s.analysisGate != nil {
		if err := s.analysisGate(); err != nil {
			return err
		}
	}
	existing, _ := s.db.FindVideoFileByPath(filePath)
	if existing != nil {
		return nil
	}

	rel, err := filepath.Rel(root.Path, filePath)
	if err != nil {
		return err
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) < 3 {
		return nil
	}
	cameraName := parts[0]
	cam, err := s.db.FindOrCreateCamera(root.ID, cameraName, filepath.Join(root.Path, cameraName))
	if err != nil {
		return err
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	vf := &db.VideoFile{
		RootID:    root.ID,
		CameraID:  cam.ID,
		FilePath:  filePath,
		FileName:  filepath.Base(filePath),
		StartTime: s.ParseFileTime(filepath.Base(filePath)),
		FileSize:  info.Size(),
		Status:    "pending",
	}
	if err := s.db.InsertVideoFile(vf); err != nil {
		return err
	}
	_, err = s.db.EnsureAnalysisTask(vf.ID, "analyze")
	return err
}

func (s *Scanner) ParseFileTime(filename string) string {
	matches := s.reFileTime.FindStringSubmatch(filename)
	if len(matches) < 3 {
		return ""
	}
	dateStr := matches[1]
	timeStr := matches[2]
	t, err := time.Parse("20060102 150405", dateStr+" "+timeStr)
	if err != nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (s *Scanner) effectiveRoots() ([]db.VideoRoot, error) {
	roots, err := s.db.ListVideoRoots()
	if err != nil {
		return nil, err
	}
	if len(roots) > 0 {
		return roots, nil
	}
	if s.defaultRoot == "" {
		return []db.VideoRoot{}, nil
	}
	roots, err = s.db.UpsertVideoRoots([]db.VideoRoot{{
		Name:    filepath.Base(s.defaultRoot),
		Path:    s.defaultRoot,
		Enabled: true,
	}})
	if err != nil {
		return nil, err
	}
	return roots, nil
}

func intSet(items []int) map[int]bool {
	if len(items) == 0 {
		return nil
	}
	out := make(map[int]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}

func stringSet(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}

func shouldSkipSystemDir(name string) bool {
	lower := strings.ToLower(name)
	return name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || strings.HasSuffix(lower, ".bak")
}
