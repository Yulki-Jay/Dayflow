package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func seedYesterday(t *testing.T, a *App) {
	t.Helper()
	p := sample{ID: 1, Day: "2026-09-16", At: 1000, App: "Code"}
	check(t, a.s.add(p, nil))
	check(t, a.s.commitBatch([]sample{p}, Activity{Title: "test", Day: p.Day, Category: "Work", Start: iso(time.Unix(1000, 0)), End: iso(time.Unix(11800, 0))}))
}
func TestDailySchedule(t *testing.T) {
	a := testApp(t)
	c := a.Settings()
	c.AutoDaily = true
	check(t, a.Save(c, "", "", false, false))
	seedYesterday(t, a)
	d := "2026-09-17"
	b, e := a.generateBrief(d, true)
	check(t, e)
	if b.Source != "2026-09-16" {
		t.Fatal(b)
	}
	snap, e := a.s.local(c, d)
	check(t, e)
	var document draft
	check(t, json.Unmarshal([]byte(snap.Standups[0].Payload), &document))
	if len(document.Highlights) != 1 {
		t.Fatal(document)
	}
	check(t, a.Note(d, "{}"))
	_, e = a.generateBrief(d, true)
	check(t, e)
	snap, e = a.s.local(c, d)
	check(t, e)
	if snap.Standups[0].Payload != "{}" {
		t.Fatal("overwrote note")
	}
}
func TestBriefChecklists(t *testing.T) {
	a := testApp(t)
	c := a.Settings()
	c.AI = true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"highlights\":[\"done\"],\"tasks\":[\"next\"]}"}}]}`)
	}))
	defer srv.Close()
	c.Endpoint = srv.URL
	check(t, a.Save(c, "", "", false, false))
	seedYesterday(t, a)
	d := "2026-09-17"
	_, e := a.GenerateBrief(d)
	check(t, e)
	check(t, a.CheckTask(d, 0, true))
	b, e := a.Brief(d)
	check(t, e)
	if !b.Checked[0] || b.Tasks[0] != "next" {
		t.Fatal(b)
	}
}
