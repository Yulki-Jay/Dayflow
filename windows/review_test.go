package main

import (
	"testing"
	"time"
)

func TestPartialRating(t *testing.T) {
	a := testApp(t)
	d := "2026-10-01"
	start := time.Unix(1000, 0)
	check(t, a.s.add(sample{Day: d}, nil))
	check(t, a.s.commitBatch([]sample{{ID: 1}}, Activity{Day: d, Category: "Work", Start: iso(start), End: iso(start.Add(10 * time.Minute))}))
	check(t, a.SetPlan(d, Plan{FocusMinutes: 120, Focus: []string{"Work"}, Limit: 20}))
	check(t, a.Rate(1, 1000, 1600, "focused"))
	check(t, a.Rate(1, 1150, 1200, "distracted"))
	p, e := a.Progress(d)
	check(t, e)
	if !p.Confirmed || len(p.Ratings) != 3 || p.Focus != 550 || p.Distraction != 50 || p.Reviewed != 600 {
		t.Fatal(p)
	}
	check(t, a.Rate(1, 1100, 1250, ""))
	p, e = a.Progress(d)
	check(t, e)
	if p.Focus != 600 || p.Reviewed != 450 {
		t.Fatal(p)
	}
	if a.Rate(1, 999, 1200, "neutral") == nil {
		t.Fatal("invalid range accepted")
	}
}
