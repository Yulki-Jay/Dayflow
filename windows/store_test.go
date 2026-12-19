package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func testStore(t *testing.T) *store {
	t.Helper()
	s, e := openStore(filepath.Join(t.TempDir(), "test.db"))
	check(t, e)
	t.Cleanup(func() { s.Close() })
	return s
}
func fixture(t *testing.T) []byte {
	b, e := os.ReadFile("../shared/webdav/day-v1.json")
	check(t, e)
	return b
}

func TestSwiftContract(t *testing.T) {
	b := fixture(t)
	a, e := parseSnapshot(b, "2026-09-17")
	check(t, e)
	if len(a.Activities) != 1 || a.Activities[0].Sites.Primary != "Xcode" || len(a.Standups) != 1 {
		t.Fatal(a)
	}
	if _, e = parseSnapshot(b, "2026-09-16"); e == nil {
		t.Fatal("wrong day accepted")
	}
}
func TestCalendarBoundary(t *testing.T) {
	z, e := time.LoadLocation("Europe/Berlin")
	check(t, e)
	for _, m := range []time.Month{3, 10} {
		day := time.Date(2026, m, 29, 4, 0, 0, 0, z)
		if dayOf(day) != day.Format(time.DateOnly) || dayOf(day.Add(-time.Second)) != day.AddDate(0, 0, -1).Format(time.DateOnly) {
			t.Fatal(day)
		}
	}
}
func TestStore(t *testing.T) {
	s := testStore(t)
	c := defaults()
	check(t, c.validate())
	d := "2026-09-17"
	p := sample{ID: 1, Day: d, At: 1}
	check(t, s.add(p, []byte("test")))
	check(t, s.commitBatch([]sample{p}, Activity{Day: d}))
	if e := s.commitBatch([]sample{p}, Activity{Day: d}); e == nil {
		t.Fatal("duplicate batch committed")
	}
	check(t, s.edit(1, "test", "Work", "summary"))
	check(t, s.note(d, "{}"))
	check(t, s.prune(c, time.Now()))
	if _, e := s.image(1); e == nil {
		t.Fatal("picture retained")
	}
	a, e := s.local(c, d)
	check(t, e)
	if len(a.Activities) != 1 || a.Activities[0].Title != "test" || len(a.Standups) != 1 {
		t.Fatal(a)
	}
	check(t, s.remove(1))
}
func TestPrivacy(t *testing.T) {
	c := defaults()
	if c.Enabled || c.Media || c.AI || !c.excluded("Chrome", "INPRIVATE") || !c.excluded("KeePassXC", "") {
		t.Fatal(c)
	}
	for _, raw := range []string{"http://remote.com", "https://user:pass@host", "file:///path"} {
		if _, e := endpoint(raw); e == nil {
			t.Fatal(raw)
		}
	}
}

func TestWindowsContract(t *testing.T) {
	s := testStore(t)
	c := defaults()
	const day = "2026-09-17"
	mac, e := parseSnapshot(fixture(t), day)
	check(t, e)
	c.Categories = mac.Categories
	const id = "f51267a6-2efa-4269-8148-7499c73f62d1"
	s.device = id
	check(t, s.add(sample{Day: day}, nil))
	check(t, s.commitBatch([]sample{{ID: 1}}, mac.Activities[0]))
	check(t, s.note(day, mac.Standups[0].Payload))
	w, e := s.local(c, day)
	check(t, e)
	w.Generated = mac.Generated
	w.Standups[0].Created = mac.Generated
	w.Standups[0].Updated = mac.Generated
	b, e := json.MarshalIndent(w, "", "  ")
	check(t, e)
	expected, e := os.ReadFile("../shared/webdav/windows-v1.json")
	check(t, e)
	var actual, want any
	check(t, json.Unmarshal(b, &actual))
	check(t, json.Unmarshal(expected, &want))
	actualBytes, _ := json.Marshal(actual)
	wantBytes, _ := json.Marshal(want)
	if string(actualBytes) != string(wantBytes) {
		t.Fatalf("fixture mismatch\n%s\n--- expected ---\n%s", string(b), string(expected))
	}
}

func TestOfficialSchemaMirror(t *testing.T) {
	s := testStore(t)
	d := "2026-09-17"
	p := sample{ID: 1, Day: d, At: 1000, Span: 10, App: "Code"}
	check(t, s.add(p, []byte("jpeg")))
	check(t, s.commitBatch([]sample{p}, Activity{Day: d, Start: iso(time.Unix(1000, 0)), End: iso(time.Unix(1010, 0)), From: "12:16 AM", To: "12:16 AM", Category: "Work", Title: "Build", Summary: "Summary"}))
	var cards, screens, batches int
	check(t, s.QueryRow("SELECT COUNT(*) FROM timeline_cards").Scan(&cards))
	check(t, s.QueryRow("SELECT COUNT(*) FROM screenshots").Scan(&screens))
	check(t, s.QueryRow("SELECT COUNT(*) FROM analysis_batches").Scan(&batches))
	if cards != 1 || screens != 1 || batches != 1 {
		t.Fatal(cards, screens, batches)
	}
}
