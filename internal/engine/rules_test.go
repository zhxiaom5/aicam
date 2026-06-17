package engine

import (
	"testing"
)

func TestRuleEngine_ZoneEntry(t *testing.T) {
	zones := map[int][]Polygon{
		1: {{Name: "kitchen", Points: [][2]float64{{0, 0}, {100, 0}, {100, 100}, {0, 100}}}},
	}
	re := NewRuleEngine(zones)

	// Person inside zone
	events := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{40, 40, 60, 60}},
	}, nil, nil, map[int]string{1: "child"})
	hasZoneEvent := false
	for _, e := range events {
		if e.EventType == "danger_zone" {
			hasZoneEvent = true
		}
	}
	if !hasZoneEvent {
		t.Error("expected danger_zone event for child inside zone")
	}

	// Person outside zone
	events2 := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{200, 200, 220, 220}},
	}, nil, nil, map[int]string{1: "child"})
	for _, e := range events2 {
		if e.EventType == "danger_zone" {
			t.Error("unexpected danger_zone for person outside zone")
		}
	}
}

func TestRuleEngine_FallDetection(t *testing.T) {
	re := NewRuleEngine(nil)

	// Wide bbox -> fall
	events := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{0, 0, 100, 50}}, // w/h = 2.0 > 1.5
	}, nil, nil, nil)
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
	events2 := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{0, 0, 50, 100}}, // w/h = 0.5
	}, nil, nil, nil)
	for _, e := range events2 {
		if e.EventType == "fall" {
			t.Error("unexpected fall for normal bbox")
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
	events := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{0, 0, 100, 50}},
	}, nil, nil, nil)
	for _, e := range events {
		if e.EventType == "fall" {
			t.Fatal("did not expect fall when threshold was raised above bbox ratio")
		}
	}
}

func TestRuleEngine_ChildAlone(t *testing.T) {
	re := NewRuleEngine(nil)

	// Only child -> child_alone
	events := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{0, 0, 10, 10}},
	}, nil, nil, map[int]string{1: "child"})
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
	events2 := re.Evaluate(640, 480, []PersonResult{
		{PersonID: 1, BBox: [4]float64{0, 0, 10, 10}},
		{PersonID: 2, BBox: [4]float64{100, 100, 110, 110}},
	}, nil, nil, map[int]string{1: "child", 2: "family"})
	for _, e := range events2 {
		if e.EventType == "child_alone" {
			t.Error("unexpected child_alone when family present")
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
	events := re.Evaluate(
		640,
		480,
		[]PersonResult{
			{PersonID: 1, BBox: [4]float64{90, 90, 130, 180}},
			{PersonID: 2, BBox: [4]float64{170, 90, 210, 180}},
		},
		[]FaceResult{
			{BBox: [4]float64{100, 100, 120, 120}},
			{BBox: [4]float64{180, 100, 200, 120}},
		},
		nil,
		map[int]string{1: "child", 2: "stranger"},
	)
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
