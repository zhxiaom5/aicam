package engine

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
	CameraID   int
	EventType  string
	Severity   string
	Confidence float64
	BBox       [4]float64
	HasBBox    bool
}

type RuleSettings struct {
	DangerZoneConfidence           float64
	FallAspectRatioThreshold       float64
	FallConfidence                 float64
	ChildAloneConfidence           float64
	StrangerNearChildDistanceRatio float64
	StrangerNearChildConfidence    float64
}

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
	r.settings = settings
}

// Evaluate runs all 6 danger rules on a frame's detection results.
// Returns list of event candidates triggered.
func (r *RuleEngine) Evaluate(frameW, frameH float64, persons []PersonResult, faces []FaceResult, poses []PoseResult, categories map[int]string) []EventCandidate {
	var events []EventCandidate

	personCenters := make([]struct {
		id   int
		x, y float64
	}, 0, len(persons))
	categoriesByCenter := make(map[int]string)

	personIdx := 0
	for _, p := range persons {
		cx := (p.BBox[0] + p.BBox[2]) / 2
		cy := (p.BBox[1] + p.BBox[3]) / 2
		personCenters = append(personCenters, struct {
			id   int
			x, y float64
		}{p.PersonID, cx, cy})
		if cat, ok := categories[p.PersonID]; ok {
			categoriesByCenter[personIdx] = cat
		}
	}

	// Rule 1: Danger zone entry
	for i, pc := range personCenters {
		if cat, ok := categoriesByCenter[i]; ok && cat == "child" {
			for _, zones := range r.dangerZones {
				for _, zone := range zones {
					if pointInPolygon(pc.x, pc.y, zone.Points) {
						events = append(events, EventCandidate{
							EventType: "danger_zone", Severity: "high", Confidence: r.settings.DangerZoneConfidence,
							BBox: persons[i].BBox, HasBBox: true,
						})
					}
				}
			}
		}
	}

	// Rule 3: Fall detection (bbox aspect ratio)
	personIdx++
	for _, p := range persons {
		w := p.BBox[2] - p.BBox[0]
		h := p.BBox[3] - p.BBox[1]
		if h > 0 && (w/h > r.settings.FallAspectRatioThreshold || w/h < 0.4) {
			events = append(events, EventCandidate{
				EventType: "fall", Severity: "medium", Confidence: r.settings.FallConfidence,
				BBox: p.BBox, HasBBox: true,
			})
		}
	}

	// Rule 5: Child alone
	hasChild := false
	hasFamily := false
	for _, cat := range categories {
		if cat == "child" {
			hasChild = true
		}
		if cat == "family" || cat == "stranger" {
			hasFamily = true
		}
	}
	if hasChild && !hasFamily {
		events = append(events, EventCandidate{
			EventType: "child_alone", Severity: "low", Confidence: r.settings.ChildAloneConfidence,
		})
	}

	// Rule 6: Stranger near child
	var childFaces, strangerFaces []FaceResult
	for _, f := range faces {
		// Infer category from face vicinity
		for i, pc := range personCenters {
			if cat, ok := categoriesByCenter[i]; ok {
				fcx := (f.BBox[0] + f.BBox[2]) / 2
				fcy := (f.BBox[1] + f.BBox[3]) / 2
				dist := (pc.x-fcx)*(pc.x-fcx) + (pc.y-fcy)*(pc.y-fcy)
				if dist < 10000 { // roughly within same person
					if cat == "child" {
						childFaces = append(childFaces, f)
					}
					if cat == "stranger" {
						strangerFaces = append(strangerFaces, f)
					}
				}
			}
		}
	}
	for _, cf := range childFaces {
		for _, sf := range strangerFaces {
			cx := (cf.BBox[0] + cf.BBox[2]) / 2
			sx := (sf.BBox[0] + sf.BBox[2]) / 2
			if abs(cx-sx) < frameW*r.settings.StrangerNearChildDistanceRatio {
				events = append(events, EventCandidate{
					EventType: "stranger_near_child", Severity: "medium", Confidence: r.settings.StrangerNearChildConfidence,
				})
			}
		}
	}

	return events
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
