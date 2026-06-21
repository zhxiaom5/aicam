package engine

import (
	"encoding/json"
	"math"
	"sort"
)

// RuleEngine evaluates danger rules against detection results.
type RuleEngine struct {
	dangerZones map[int][]Polygon // camera_id -> danger zones
	settings    RuleSettings
}

type Polygon struct {
	Name   string
	Points [][2]float64 // [x,y] vertices
}

// EventCandidate represents a detected danger event.
type EventCandidate struct {
	VideoFileID  int
	CameraID     int
	EventType    string
	Severity     string
	Confidence   float64
	BBox         [4]float64
	HasBBox      bool
	StartTime    string
	EndTime      string
	StartOffset  float64
	EndOffset    float64
	DetectionIDs []int
	EvidenceJSON string
	ReviewStatus string
	RuleVersion  string
}

type RuleSettings struct {
	DangerZoneConfidence           float64
	FallAspectRatioThreshold       float64
	FallConfidence                 float64
	ChildAloneConfidence           float64
	StrangerNearChildDistanceRatio float64
	StrangerNearChildConfidence    float64
	DangerMinEventFrames           int
	DangerFallMinDurationSec       float64
	DangerZoneMinDurationSec       float64
	DangerStillMinDurationSec      float64
}

type VideoEvaluation struct {
	VideoFileID int
	CameraID    int
	FrameWidth  float64
	FrameHeight float64
	Frames      []FrameObservation
}

type FrameObservation struct {
	OffsetSec float64
	Timestamp string
	Persons   []PersonObservation
	Faces     []FaceObservation
	Poses     []PoseResult
}

type PersonObservation struct {
	DetectionID    int
	PersonID       int
	BodyIdentityID int
	Category       string
	BBox           [4]float64
	Confidence     float64
}

type FaceObservation struct {
	DetectionID int
	PersonID    int
	Category    string
	BBox        [4]float64
	Confidence  float64
}

type personTrack struct {
	ID           int
	Observations []trackObservation
	Category     string
}

type trackObservation struct {
	FrameIndex int
	Frame      FrameObservation
	Person     PersonObservation
}

const (
	ruleVersion              = "danger-rules-v2"
	defaultMaxTrackGapSec    = 10
	defaultMinEventFrames    = 2
	defaultMinFallDuration   = 3
	defaultMinZoneDuration   = 1
	defaultMinSemanticFrames = 2
	defaultMinStillDuration  = 60
	minPersonConfidence      = 0.30
	trackIoUThreshold        = 0.35
)

// NewRuleEngine creates a rule engine with the given zone config.
func NewRuleEngine(zones map[int][]Polygon) *RuleEngine {
	return &RuleEngine{
		dangerZones: zones,
		settings:    DefaultRuleSettings(),
	}
}

func DefaultRuleSettings() RuleSettings {
	return RuleSettings{
		DangerZoneConfidence:           0.85,
		FallAspectRatioThreshold:       1.5,
		FallConfidence:                 0.65,
		ChildAloneConfidence:           0.8,
		StrangerNearChildDistanceRatio: 0.15,
		StrangerNearChildConfidence:    0.7,
		DangerMinEventFrames:           2,
		DangerFallMinDurationSec:       3,
		DangerZoneMinDurationSec:       1,
		DangerStillMinDurationSec:      60,
	}
}

func (r *RuleEngine) SetSettings(settings RuleSettings) {
	defaults := DefaultRuleSettings()
	if settings.DangerZoneConfidence <= 0 {
		settings.DangerZoneConfidence = defaults.DangerZoneConfidence
	}
	if settings.FallAspectRatioThreshold <= 0 {
		settings.FallAspectRatioThreshold = defaults.FallAspectRatioThreshold
	}
	if settings.FallConfidence <= 0 {
		settings.FallConfidence = defaults.FallConfidence
	}
	if settings.ChildAloneConfidence <= 0 {
		settings.ChildAloneConfidence = defaults.ChildAloneConfidence
	}
	if settings.StrangerNearChildDistanceRatio <= 0 {
		settings.StrangerNearChildDistanceRatio = defaults.StrangerNearChildDistanceRatio
	}
	if settings.StrangerNearChildConfidence <= 0 {
		settings.StrangerNearChildConfidence = defaults.StrangerNearChildConfidence
	}
	if settings.DangerMinEventFrames <= 0 {
		settings.DangerMinEventFrames = defaults.DangerMinEventFrames
	}
	if settings.DangerFallMinDurationSec <= 0 {
		settings.DangerFallMinDurationSec = defaults.DangerFallMinDurationSec
	}
	if settings.DangerZoneMinDurationSec <= 0 {
		settings.DangerZoneMinDurationSec = defaults.DangerZoneMinDurationSec
	}
	if settings.DangerStillMinDurationSec <= 0 {
		settings.DangerStillMinDurationSec = defaults.DangerStillMinDurationSec
	}
	r.settings = settings
}

// Evaluate runs all 6 danger rules on a frame's detection results.
// Returns list of event candidates triggered.
func (r *RuleEngine) Evaluate(frameW, frameH float64, persons []PersonResult, faces []FaceResult, poses []PoseResult, categories map[int]string) []EventCandidate {
	frame := FrameObservation{OffsetSec: 0}
	for _, p := range persons {
		frame.Persons = append(frame.Persons, PersonObservation{
			PersonID: p.PersonID,
			Category: categories[p.PersonID],
			BBox:     p.BBox,
		})
	}
	for _, f := range faces {
		frame.Faces = append(frame.Faces, FaceObservation{BBox: f.BBox})
	}
	frame.Poses = poses
	return r.EvaluateVideo(VideoEvaluation{FrameWidth: frameW, FrameHeight: frameH, Frames: []FrameObservation{frame}})
}

func (r *RuleEngine) EvaluateVideo(eval VideoEvaluation) []EventCandidate {
	frames := append([]FrameObservation(nil), eval.Frames...)
	sort.SliceStable(frames, func(i, j int) bool {
		return frames[i].OffsetSec < frames[j].OffsetSec
	})
	tracks := buildPersonTracks(frames)
	events := make([]EventCandidate, 0)
	for _, track := range tracks {
		events = append(events, r.evaluateTrack(eval, track)...)
	}
	events = append(events, r.evaluateSemanticRules(eval, tracks)...)
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].StartOffset == events[j].StartOffset {
			return events[i].EventType < events[j].EventType
		}
		return events[i].StartOffset < events[j].StartOffset
	})
	return events
}

func buildPersonTracks(frames []FrameObservation) []personTrack {
	tracks := make([]personTrack, 0)
	nextTrackID := 1
	for frameIdx, frame := range frames {
		for _, person := range frame.Persons {
			if person.Confidence > 0 && person.Confidence < minPersonConfidence {
				continue
			}
			bestIdx := -1
			bestScore := 0.0
			for idx := range tracks {
				last := tracks[idx].Observations[len(tracks[idx].Observations)-1]
				if frame.OffsetSec-last.Frame.OffsetSec > defaultMaxTrackGapSec {
					continue
				}
				if person.PersonID > 0 && last.Person.PersonID == person.PersonID {
					bestIdx = idx
					bestScore = 1
					break
				}
				if person.BodyIdentityID > 0 && last.Person.BodyIdentityID == person.BodyIdentityID {
					bestIdx = idx
					bestScore = 1
					break
				}
				score := bboxIoU(last.Person.BBox, person.BBox)
				if score >= trackIoUThreshold && score > bestScore {
					bestIdx = idx
					bestScore = score
				}
			}
			obs := trackObservation{FrameIndex: frameIdx, Frame: frame, Person: person}
			if bestIdx >= 0 {
				tracks[bestIdx].Observations = append(tracks[bestIdx].Observations, obs)
				if tracks[bestIdx].Category == "" || tracks[bestIdx].Category == "unknown" {
					tracks[bestIdx].Category = normalizeCategory(person.Category)
				}
				continue
			}
			category := normalizeCategory(person.Category)
			tracks = append(tracks, personTrack{ID: nextTrackID, Observations: []trackObservation{obs}, Category: category})
			nextTrackID++
		}
	}
	return tracks
}

func (r *RuleEngine) evaluateTrack(eval VideoEvaluation, track personTrack) []EventCandidate {
	if len(track.Observations) < r.settings.DangerMinEventFrames {
		return nil
	}
	events := make([]EventCandidate, 0)
	if event, ok := r.evaluateFall(eval, track); ok {
		events = append(events, event)
	}
	if event, ok := r.evaluateDangerZone(eval, track); ok {
		events = append(events, event)
	}
	if event, ok := r.evaluateStill(eval, track); ok {
		events = append(events, event)
	}
	return events
}

func (r *RuleEngine) evaluateFall(eval VideoEvaluation, track personTrack) (EventCandidate, bool) {
	matches := make([]trackObservation, 0)
	for _, obs := range track.Observations {
		w, h := bboxSize(obs.Person.BBox)
		if h <= 0 {
			continue
		}
		ratio := w / h
		if ratio >= r.settings.FallAspectRatioThreshold {
			matches = append(matches, obs)
		}
	}
	segments := splitObservationSegments(matches, defaultMaxTrackGapSec)
	best := longestSegment(segments)
	if len(best) < r.settings.DangerMinEventFrames || segmentDuration(best) < r.settings.DangerFallMinDurationSec {
		return EventCandidate{}, false
	}
	return r.eventFromSegment(eval, "fall", "medium", r.settings.FallConfidence, best, map[string]any{
		"rule":                   "sustained_horizontal_bbox",
		"min_duration_sec":       r.settings.DangerFallMinDurationSec,
		"aspect_ratio_threshold": r.settings.FallAspectRatioThreshold,
	}), true
}

func (r *RuleEngine) evaluateDangerZone(eval VideoEvaluation, track personTrack) (EventCandidate, bool) {
	if normalizeCategory(track.Category) != "child" {
		return EventCandidate{}, false
	}
	zones := r.dangerZones[eval.CameraID]
	if len(zones) == 0 {
		return EventCandidate{}, false
	}
	matches := make([]trackObservation, 0)
	for _, obs := range track.Observations {
		x, y := bboxFootPoint(obs.Person.BBox)
		for _, zone := range zones {
			if pointInPolygon(x, y, zone.Points) {
				matches = append(matches, obs)
				break
			}
		}
	}
	segments := splitObservationSegments(matches, defaultMaxTrackGapSec)
	best := longestSegment(segments)
	if len(best) < r.settings.DangerMinEventFrames || segmentDuration(best) < r.settings.DangerZoneMinDurationSec {
		return EventCandidate{}, false
	}
	return r.eventFromSegment(eval, "danger_zone", "high", r.settings.DangerZoneConfidence, best, map[string]any{
		"rule":             "child_track_feet_in_camera_zone",
		"camera_id":        eval.CameraID,
		"min_frames":       r.settings.DangerMinEventFrames,
		"min_duration_sec": r.settings.DangerZoneMinDurationSec,
	}), true
}

func (r *RuleEngine) evaluateStill(eval VideoEvaluation, track personTrack) (EventCandidate, bool) {
	if len(track.Observations) < r.settings.DangerMinEventFrames || segmentDuration(track.Observations) < r.settings.DangerStillMinDurationSec {
		return EventCandidate{}, false
	}
	first := track.Observations[0].Person.BBox
	maxMove := 0.0
	for _, obs := range track.Observations[1:] {
		move := centerDistance(first, obs.Person.BBox)
		if move > maxMove {
			maxMove = move
		}
	}
	if maxMove > math.Max(eval.FrameWidth, eval.FrameHeight)*0.03 {
		return EventCandidate{}, false
	}
	return r.eventFromSegment(eval, "still", "medium", 0.65, track.Observations, map[string]any{
		"rule":             "low_motion_track",
		"min_duration_sec": r.settings.DangerStillMinDurationSec,
		"max_move_px":      maxMove,
	}), true
}

func (r *RuleEngine) evaluateSemanticRules(eval VideoEvaluation, tracks []personTrack) []EventCandidate {
	events := make([]EventCandidate, 0)
	childTracks := tracksByCategory(tracks, "child")
	familyTracks := append(tracksByCategory(tracks, "family"), tracksByCategory(tracks, "stranger")...)
	for _, child := range childTracks {
		if len(child.Observations) < r.settings.DangerMinEventFrames {
			continue
		}
		if !overlapsAny(child, familyTracks) {
			events = append(events, r.eventFromSegment(eval, "child_alone", "low", r.settings.ChildAloneConfidence, child.Observations, map[string]any{
				"rule":       "child_track_without_family_or_stranger",
				"min_frames": r.settings.DangerMinEventFrames,
			}))
		}
	}
	for _, child := range childTracks {
		for _, stranger := range tracksByCategory(tracks, "stranger") {
			matches := nearTrackObservations(eval.FrameWidth, r.settings.StrangerNearChildDistanceRatio, child, stranger)
			best := longestSegment(splitObservationSegments(matches, defaultMaxTrackGapSec))
			if len(best) < r.settings.DangerMinEventFrames {
				continue
			}
			events = append(events, r.eventFromSegment(eval, "stranger_near_child", "medium", r.settings.StrangerNearChildConfidence, best, map[string]any{
				"rule":           "stranger_track_near_child_track",
				"distance_ratio": r.settings.StrangerNearChildDistanceRatio,
				"min_frames":     r.settings.DangerMinEventFrames,
			}))
		}
	}
	return events
}

func (r *RuleEngine) eventFromSegment(eval VideoEvaluation, eventType, severity string, confidence float64, segment []trackObservation, evidence map[string]any) EventCandidate {
	first := segment[0]
	last := segment[len(segment)-1]
	best := first
	for _, obs := range segment[1:] {
		if obs.Person.Confidence > best.Person.Confidence {
			best = obs
		}
	}
	ids := make([]int, 0, len(segment))
	for _, obs := range segment {
		if obs.Person.DetectionID > 0 {
			ids = append(ids, obs.Person.DetectionID)
		}
	}
	evidence["rule_version"] = ruleVersion
	evidence["track_observations"] = len(segment)
	evidence["start_offset_sec"] = first.Frame.OffsetSec
	evidence["end_offset_sec"] = last.Frame.OffsetSec
	evidenceBytes, _ := json.Marshal(evidence)
	return EventCandidate{
		VideoFileID:  eval.VideoFileID,
		CameraID:     eval.CameraID,
		EventType:    eventType,
		Severity:     severity,
		Confidence:   confidence,
		BBox:         best.Person.BBox,
		HasBBox:      true,
		StartTime:    first.Frame.Timestamp,
		EndTime:      last.Frame.Timestamp,
		StartOffset:  first.Frame.OffsetSec,
		EndOffset:    last.Frame.OffsetSec,
		DetectionIDs: ids,
		EvidenceJSON: string(evidenceBytes),
		ReviewStatus: "unreviewed",
		RuleVersion:  ruleVersion,
	}
}

func pointInPolygon(x, y float64, polygon [][2]float64) bool {
	inside := false
	j := len(polygon) - 1
	for i := 0; i < len(polygon); i++ {
		if (polygon[i][1] > y) != (polygon[j][1] > y) &&
			x < (polygon[j][0]-polygon[i][0])*(y-polygon[i][1])/(polygon[j][1]-polygon[i][1])+polygon[i][0] {
			inside = !inside
		}
		j = i
	}
	return inside
}

func splitObservationSegments(observations []trackObservation, maxGapSec float64) [][]trackObservation {
	if len(observations) == 0 {
		return nil
	}
	segments := make([][]trackObservation, 0)
	current := []trackObservation{observations[0]}
	for _, obs := range observations[1:] {
		last := current[len(current)-1]
		if obs.Frame.OffsetSec-last.Frame.OffsetSec > maxGapSec {
			segments = append(segments, current)
			current = []trackObservation{obs}
			continue
		}
		current = append(current, obs)
	}
	return append(segments, current)
}

func longestSegment(segments [][]trackObservation) []trackObservation {
	var best []trackObservation
	for _, segment := range segments {
		if len(segment) > len(best) || (len(segment) == len(best) && segmentDuration(segment) > segmentDuration(best)) {
			best = segment
		}
	}
	return best
}

func segmentDuration(segment []trackObservation) float64 {
	if len(segment) == 0 {
		return 0
	}
	return segment[len(segment)-1].Frame.OffsetSec - segment[0].Frame.OffsetSec
}

func bboxSize(bbox [4]float64) (float64, float64) {
	return math.Max(0, bbox[2]-bbox[0]), math.Max(0, bbox[3]-bbox[1])
}

func bboxFootPoint(bbox [4]float64) (float64, float64) {
	return (bbox[0] + bbox[2]) / 2, bbox[3]
}

func bboxCenter(bbox [4]float64) (float64, float64) {
	return (bbox[0] + bbox[2]) / 2, (bbox[1] + bbox[3]) / 2
}

func centerDistance(a, b [4]float64) float64 {
	ax, ay := bboxCenter(a)
	bx, by := bboxCenter(b)
	return math.Hypot(ax-bx, ay-by)
}

func bboxIoU(a, b [4]float64) float64 {
	x1 := math.Max(a[0], b[0])
	y1 := math.Max(a[1], b[1])
	x2 := math.Min(a[2], b[2])
	y2 := math.Min(a[3], b[3])
	interW := math.Max(0, x2-x1)
	interH := math.Max(0, y2-y1)
	intersection := interW * interH
	if intersection <= 0 {
		return 0
	}
	aw, ah := bboxSize(a)
	bw, bh := bboxSize(b)
	union := aw*ah + bw*bh - intersection
	if union <= 0 {
		return 0
	}
	return intersection / union
}

func normalizeCategory(category string) string {
	switch category {
	case "child", "family", "stranger":
		return category
	default:
		return "unknown"
	}
}

func tracksByCategory(tracks []personTrack, category string) []personTrack {
	matches := make([]personTrack, 0)
	for _, track := range tracks {
		if normalizeCategory(track.Category) == category {
			matches = append(matches, track)
		}
	}
	return matches
}

func overlapsAny(track personTrack, others []personTrack) bool {
	for _, other := range others {
		for _, obs := range track.Observations {
			for _, otherObs := range other.Observations {
				if math.Abs(obs.Frame.OffsetSec-otherObs.Frame.OffsetSec) <= defaultMaxTrackGapSec {
					return true
				}
			}
		}
	}
	return false
}

func nearTrackObservations(frameW, distanceRatio float64, child, stranger personTrack) []trackObservation {
	if frameW <= 0 {
		return nil
	}
	maxDistance := frameW * distanceRatio
	matches := make([]trackObservation, 0)
	for _, childObs := range child.Observations {
		for _, strangerObs := range stranger.Observations {
			if math.Abs(childObs.Frame.OffsetSec-strangerObs.Frame.OffsetSec) > defaultMaxTrackGapSec {
				continue
			}
			cx, _ := bboxCenter(childObs.Person.BBox)
			sx, _ := bboxCenter(strangerObs.Person.BBox)
			if math.Abs(cx-sx) <= maxDistance {
				matches = append(matches, childObs)
				break
			}
		}
	}
	return matches
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// Re-export types for rules engine
type PersonResult struct {
	PersonID int
	BBox     [4]float64
}

type FaceResult struct {
	BBox [4]float64
}
