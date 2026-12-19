package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSplitOverMidnight(t *testing.T) {
	c := defaults()
	s := testStore(t)
	start := time.Date(2026, 9, 17, 23, 55, 0, 0, time.Local)
	d := dayOf(start)
	var g []sample
	for n := 0; n < 90; n++ {
		p := sample{ID: int64(n + 1), Day: d, At: start.Unix() + 10*int64(n), Span: 10, App: "Code"}
		g = append(g, p)
		check(t, s.add(p, nil))
	}
	card := []Activity{
		{Title: "first", Summary: "one", From: "11:55 PM", To: "12:00 AM"},
		{Title: "second", Summary: "two", From: "12:00 AM", To: "12:10 AM"},
	}
	b, _ := json.Marshal(object{"cards": card})
	parts, e := splitReply(c, g, string(b), true)
	check(t, e)
	if len(parts) != 2 || len(parts[0].samples) != 30 || parts[0].card.End != parts[1].card.Start {
		t.Fatal("invalid split")
	}
	check(t, s.saveParts(parts, ""))
	snap, e := s.local(c, d)
	check(t, e)
	if len(snap.Activities) != 2 || snap.Activities[1].Day != d {
		t.Fatal(snap)
	}
	card[1].From = "12:01 AM"
	b, _ = json.Marshal(object{"cards": card})
	if _, e = splitReply(c, g, string(b), true); e == nil {
		t.Fatal("uncovered time accepted")
	}
}

func TestRollbackSplit(t *testing.T) {
	s := testStore(t)
	check(t, s.add(sample{Day: "2026-09-17"}, nil))
	e := s.saveParts([]activityPart{{[]sample{{ID: 1}}, Activity{}}, {[]sample{{ID: 2}}, Activity{}}}, "")
	if e == nil {
		t.Fatal("partial write")
	}
	var count int
	check(t, s.QueryRow("SELECT COUNT(*) FROM cards").Scan(&count))
	if count != 0 {
		t.Fatal("card leaked")
	}
}
