package engine

import (
	"testing"
)

func TestRuleEngine_ZoneEntry(t *testing.T) {
	zones := map[int][]Polygon{
		1: {{Name: "kitchen", Points: [][2]float64{{0, 0}, {100, 0}, {100, 100}, {0, 100}}}},
		2: {{Name: "other-camera-zone", Points: [][2]float64{{190, 190}, {230, 190}, {230, 230}, {190, 230}}}},
	}
	re := NewRuleEngine(zones)

	// Person inside zone
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, PersonID: 1, Category: "child", BBox: [4]float64{40, 40, 60, 60}, Confidence: 0.9}}},
			{OffsetSec: 2, Timestamp: "2026-06-17T00:00:02Z", Persons: []PersonObservation{{DetectionID: 2, PersonID: 1, Category: "child", BBox: [4]float64{42, 40, 62, 60}, Confidence: 0.9}}},
		},
	})
	hasZoneEvent := false
	for _, e := range events {
		if e.EventType == "danger_zone" {
			hasZoneEvent = true
			if e.CameraID != 1 {
				t.Fatalf("expected current camera id, got %d", e.CameraID)
			}
		}
	}
	if !hasZoneEvent {
		t.Error("expected danger_zone event for child inside zone")
	}

	// Person outside zone
	events2 := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, PersonID: 1, Category: "child", BBox: [4]float64{200, 200, 220, 220}, Confidence: 0.9}}},
			{OffsetSec: 2, Timestamp: "2026-06-17T00:00:02Z", Persons: []PersonObservation{{DetectionID: 2, PersonID: 1, Category: "child", BBox: [4]float64{202, 200, 222, 220}, Confidence: 0.9}}},
		},
	})
	for _, e := range events2 {
		if e.EventType == "danger_zone" {
			t.Error("unexpected danger_zone for person outside zone")
		}
	}
}

func TestRuleEngine_FallDetection(t *testing.T) {
	re := NewRuleEngine(nil)

	// Wide bbox sustained across frames -> fall
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, BBox: [4]float64{0, 0, 100, 50}, Confidence: 0.9}}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{{DetectionID: 2, BBox: [4]float64{2, 0, 102, 50}, Confidence: 0.9}}},
		},
	})
	hasFall := false
	for _, e := range events {
		if e.EventType == "fall" {
			hasFall = true
			if !e.HasBBox || e.BBox != [4]float64{0, 0, 100, 50} {
				t.Fatalf("expected fall event to carry triggering bbox, got %#v", e)
			}
		}
	}
	if !hasFall {
		t.Error("expected fall event for bbox w/h > 1.5")
	}

	// Normal bbox -> no fall
	events2 := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, BBox: [4]float64{0, 0, 50, 100}, Confidence: 0.9}}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{{DetectionID: 2, BBox: [4]float64{2, 0, 52, 100}, Confidence: 0.9}}},
		},
	})
	for _, e := range events2 {
		if e.EventType == "fall" {
			t.Error("unexpected fall for normal bbox")
		}
	}
}

func TestRuleEngine_FallRequiresTemporalEvidence(t *testing.T) {
	re := NewRuleEngine(nil)
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, BBox: [4]float64{0, 0, 100, 50}, Confidence: 0.9}}},
		},
	})
	for _, e := range events {
		if e.EventType == "fall" {
			t.Fatal("did not expect fall from a single noisy frame")
		}
	}
}

func TestRuleEngine_ConfigurableFallThreshold(t *testing.T) {
	re := NewRuleEngine(nil)
	re.SetSettings(RuleSettings{
		FallAspectRatioThreshold:       2.2,
		DangerZoneConfidence:           0.85,
		FallConfidence:                 0.65,
		ChildAloneConfidence:           0.8,
		StrangerNearChildDistanceRatio: 0.15,
		StrangerNearChildConfidence:    0.7,
	})
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, BBox: [4]float64{0, 0, 100, 50}, Confidence: 0.9}}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{{DetectionID: 2, BBox: [4]float64{2, 0, 102, 50}, Confidence: 0.9}}},
		},
	})
	for _, e := range events {
		if e.EventType == "fall" {
			t.Fatal("did not expect fall when threshold was raised above bbox ratio")
		}
	}
}

func TestRuleEngine_ChildAlone(t *testing.T) {
	re := NewRuleEngine(nil)

	// Only child -> child_alone
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, PersonID: 1, Category: "child", BBox: [4]float64{0, 0, 10, 10}, Confidence: 0.9}}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{{DetectionID: 2, PersonID: 1, Category: "child", BBox: [4]float64{1, 0, 11, 10}, Confidence: 0.9}}},
		},
	})
	hasEvent := false
	for _, e := range events {
		if e.EventType == "child_alone" {
			hasEvent = true
		}
	}
	if !hasEvent {
		t.Error("expected child_alone when only child present")
	}

	// Child + family -> no child_alone
	events2 := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{
				{DetectionID: 1, PersonID: 1, Category: "child", BBox: [4]float64{0, 0, 10, 10}, Confidence: 0.9},
				{DetectionID: 2, PersonID: 2, Category: "family", BBox: [4]float64{100, 100, 110, 110}, Confidence: 0.9},
			}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{
				{DetectionID: 3, PersonID: 1, Category: "child", BBox: [4]float64{1, 0, 11, 10}, Confidence: 0.9},
				{DetectionID: 4, PersonID: 2, Category: "family", BBox: [4]float64{101, 100, 111, 110}, Confidence: 0.9},
			}},
		},
	})
	for _, e := range events2 {
		if e.EventType == "child_alone" {
			t.Error("unexpected child_alone when family present")
		}
	}
}

func TestRuleEngine_UnknownIdentityDoesNotTriggerChildRules(t *testing.T) {
	re := NewRuleEngine(nil)
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{{DetectionID: 1, PersonID: 1, Category: "unknown", BBox: [4]float64{0, 0, 10, 10}, Confidence: 0.9}}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{{DetectionID: 2, PersonID: 1, Category: "unknown", BBox: [4]float64{1, 0, 11, 10}, Confidence: 0.9}}},
		},
	})
	for _, e := range events {
		if e.EventType == "child_alone" || e.EventType == "stranger_near_child" {
			t.Fatalf("unknown identity must not trigger child semantic rule, got %s", e.EventType)
		}
	}
}

func TestRuleEngine_ConfigurableStrangerNearChildDistance(t *testing.T) {
	re := NewRuleEngine(nil)
	re.SetSettings(RuleSettings{
		DangerZoneConfidence:           0.85,
		FallAspectRatioThreshold:       1.5,
		FallConfidence:                 0.65,
		ChildAloneConfidence:           0.8,
		StrangerNearChildDistanceRatio: 0.05,
		StrangerNearChildConfidence:    0.7,
	})
	events := re.EvaluateVideo(VideoEvaluation{
		VideoFileID: 10,
		CameraID:    1,
		FrameWidth:  640,
		FrameHeight: 480,
		Frames: []FrameObservation{
			{OffsetSec: 0, Timestamp: "2026-06-17T00:00:00Z", Persons: []PersonObservation{
				{DetectionID: 1, PersonID: 1, Category: "child", BBox: [4]float64{90, 90, 130, 180}, Confidence: 0.9},
				{DetectionID: 2, PersonID: 2, Category: "stranger", BBox: [4]float64{170, 90, 210, 180}, Confidence: 0.9},
			}},
			{OffsetSec: 3, Timestamp: "2026-06-17T00:00:03Z", Persons: []PersonObservation{
				{DetectionID: 3, PersonID: 1, Category: "child", BBox: [4]float64{92, 90, 132, 180}, Confidence: 0.9},
				{DetectionID: 4, PersonID: 2, Category: "stranger", BBox: [4]float64{172, 90, 212, 180}, Confidence: 0.9},
			}},
		},
	})
	for _, e := range events {
		if e.EventType == "stranger_near_child" {
			t.Fatal("did not expect stranger_near_child when distance ratio was reduced")
		}
	}
}

func TestPointInPolygon(t *testing.T) {
	poly := [][2]float64{{0, 0}, {100, 0}, {100, 100}, {0, 100}}
	if !pointInPolygon(50, 50, poly) {
		t.Error("expected (50,50) inside square")
	}
	if pointInPolygon(200, 200, poly) {
		t.Error("expected (200,200) outside square")
	}
	if pointInPolygon(-1, 50, poly) {
		t.Error("expected (-1,50) outside square")
	}
}
