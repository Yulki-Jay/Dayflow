package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFlowLifecycle(t *testing.T) {
	a := testApp(t)
	check(t, a.Save(a.Settings(), "", "", false, false))
	check(t, a.StartFlow("one\ntwo", 25, "gentle", false))
	f := a.flow.active
	check(t, a.FlowAction(f.ID, "goal", 1))
	check(t, a.FlowAction(f.ID, "pause", 0))
	if a.finishFlow(time.Now().Unix() + 2000) {
		t.Fatal("finished while paused")
	}
	check(t, a.FlowAction(f.ID, "resume", 0))
	b, e := newApp(t.Context(), a.s, a.os)
	check(t, e)
	history, e := b.Sessions()
	check(t, e)
	if !history[0].Goals[1].Done || history[0].Paused == 0 {
		t.Fatal(history)
	}
	check(t, b.FlowAction(f.ID, "resume", 0))
	if !b.finishFlow(time.Now().Unix() + 2000) {
		t.Fatal("no finish")
	}
}
func TestFlowNudges(t *testing.T) {
	f := Session{Style: "gentle", Goals: []Goal{{Text: "task"}}}
	v := verdict{Status: "off_task", Message: "back", Action: "nudge"}
	if f.apply(1000, v) != "" || f.apply(1060, v) != "back" || f.apply(1120, v) != "" {
		t.Fatal(f)
	}
	f.apply(1200, verdict{Status: "on_task", Completed: []int{1}})
	if f.OffSince != 0 || !f.Goals[0].Done {
		t.Fatal(f)
	}
}
func TestFlowChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"status\":\"on_task\",\"completed_goals\":[1]}"}}]}`)
	}))
	defer srv.Close()
	a := testApp(t)
	c := a.Settings()
	c.AI = true
	c.Enabled = true
	c.Endpoint = srv.URL
	check(t, a.Save(c, "", "", false, false))
	check(t, a.StartFlow("work", 25, "gentle", true))
	a.mu.Lock()
	a.observe(sample{At: a.flow.next}, nil)
	a.mu.Unlock()
	for i := 0; i < 200; i++ {
		sessions, e := a.Sessions()
		check(t, e)
		if sessions[0].Goals[0].Done {
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("missing verdict")
}
