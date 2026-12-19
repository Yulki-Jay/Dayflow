package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestModel(t *testing.T) {
	s := testStore(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test" || !strings.Contains(string(b), "image/jpeg;base64") {
			t.Error("bad model request")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"title\":\"写测试\",\"category\":\"Work\",\"summary\":\"校验视觉接口\"}"}}]}`)
	}))
	defer server.Close()
	c := defaults()
	c.AI = true
	c.Vision = true
	c.Endpoint = server.URL + "/v1"
	now := time.Now()
	d := dayOf(now)
	check(t, s.add(sample{At: now.Unix(), Span: 10, Day: d, App: "Code"}, []byte("jpeg")))
	g, e := s.batch(now, false)
	check(t, e)
	if len(g) != 0 {
		t.Fatal("early flush")
	}
	check(t, s.analyze(t.Context(), model{c, "test"}, true))
	a, e := s.local(c, d)
	check(t, e)
	if a.Activities[0].Title != "写测试" {
		t.Fatal(a)
	}
	server.Close()
	check(t, s.add(sample{At: now.Unix(), Span: 10, Day: d, App: "Code"}, nil))
	if s.analyze(t.Context(), model{c, ""}, true) == nil {
		t.Fatal("offline not reported")
	}
	a, e = s.local(c, d)
	check(t, e)
	if len(a.Activities) != 2 || a.Activities[1].Title != "Code" {
		t.Fatal(a)
	}
}
func TestBatchAndIdle(t *testing.T) {
	s := testStore(t)
	for i := 0; i < 92; i++ {
		check(t, s.add(sample{At: int64(10 * i), Day: "2026-09-17", Span: 10, Idle: 10 * i}, nil))
	}
	g, e := s.batch(time.Now(), false)
	check(t, e)
	if len(g) != 90 || !idle(g) {
		t.Fatal(len(g))
	}
	for i := 0; i < 30; i++ {
		g[i].Idle = 0
	}
	if idle(g) {
		t.Fatal("false idle")
	}
}

func TestRetryScopeAndEdits(t *testing.T) {
	s := testStore(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"title\":\"Recovered\",\"summary\":\"Back online\"}"}}]}`)
	}))
	defer srv.Close()
	c := defaults()
	c.AI = true
	c.Endpoint = srv.URL
	m := model{cfg: c}
	now := time.Now()
	d := dayOf(now)
	for i := int64(1); i <= 2; i++ {
		p := sample{ID: i, Day: d, At: now.Unix(), Span: 10, App: "editor"}
		check(t, s.add(p, []byte("test")))
		check(t, s.saveBatch([]sample{p}, describe(c, []sample{p}), m.scope()))
	}
	check(t, s.edit(1, "manual", "Work", "pinned"))
	later := now.Add(4 * time.Minute)
	changed := m
	changed.cfg.Vision = true
	for _, tc := range []struct {
		provider model
		at       time.Time
		expected bool
	}{
		{m, now, false}, {changed, later, false}, {m, later, true}, {m, later, false},
	} {
		tried, e := s.catchUp(t.Context(), tc.provider, tc.at)
		check(t, e)
		if tried != tc.expected {
			t.Fatal(tc)
		}
	}
	snap, e := s.local(c, d)
	check(t, e)
	if snap.Activities[0].Title != "manual" || snap.Activities[1].Title != "Recovered" {
		t.Fatal(snap)
	}
}

func TestRecordingWhileAnalyzing(t *testing.T) {
	s := testStore(t)
	now := time.Now()
	p := sample{Day: dayOf(now), At: now.Unix(), Span: 10, App: "Editor"}
	check(t, s.add(p, nil))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := s.add(p, nil); e != nil {
			t.Error(e)
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"title\":\"First\",\"summary\":\"OK\"}"}}]}`)
	}))
	defer srv.Close()
	c := defaults()
	c.AI = true
	c.Endpoint = srv.URL
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	check(t, s.analyze(ctx, model{cfg: c}, true))
	group, e := s.batch(now, true)
	check(t, e)
	if len(group) != 1 || group[0].ID != 2 {
		t.Fatal(group)
	}
}

func TestOfflineRulesAndSegmentation(t *testing.T) {
	c := defaults()
	var g []sample
	for i := 0; i < 16; i++ {
		app := "Code"
		if i == 4 || i >= 9 {
			app = "spotify"
		}
		g = append(g, sample{App: app, At: int64(i * 10), Span: 10})
	}
	if n := len(localSegment(g)); n != 9 {
		t.Fatalf("boundary %d", n)
	}
	if a := describe(c, g[9:]); a.Category != "Personal" {
		t.Fatal(a)
	}
	if a := describe(c, g[:9]); a.Category != "Work" {
		t.Fatal(a)
	}
	b, e := json.Marshal(c.Categories)
	check(t, e)
	if strings.Contains(string(b), "Spotify") {
		t.Fatal("local rules leaked")
	}
}
