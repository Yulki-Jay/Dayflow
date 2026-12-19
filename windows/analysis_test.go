package main

import (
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
