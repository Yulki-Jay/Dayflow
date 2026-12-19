package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *App {
	s := testStore(t)
	p := platform{protect: func(b []byte, _ bool) ([]byte, error) { return b, nil }}
	a, e := newApp(t.Context(), s, p)
	check(t, e)
	return a
}
func TestSettingsAndRestart(t *testing.T) {
	a := testApp(t)
	if a.Record(true) == nil {
		t.Fatal("recording before consent")
	}
	c := a.Settings()
	c.Endpoint = "https://example.org/v1"
	check(t, a.Save(c, "probe-key-value", "hidden", false, false))
	check(t, a.Record(true))
	b, e := newApp(t.Context(), a.s, a.os)
	check(t, e)
	v, e := b.Status()
	check(t, e)
	if !v.Recording || !v.HasKey || !v.HasPassword {
		t.Fatal(v)
	}
	data, _ := json.Marshal(b.Settings())
	if strings.Contains(string(data), "probe-key-value") || strings.Contains(string(data), "hidden") {
		t.Fatal("secret exposed")
	}
	c.Endpoint = "https://another.example/v1"
	c.User = "another"
	check(t, b.Save(c, "", "", false, false))
	if b.current().Key != "" || b.current().Password != "" {
		t.Fatal("credential forwarded")
	}
}
func TestPeerLookup(t *testing.T) {
	a := testApp(t)
	d := "2026-09-17"
	_, e := a.s.Exec("INSERT INTO peers VALUES(?,?,?,?,?)", a.Settings().scope(), "mac", d, "", fixture(t))
	check(t, e)
	answer, e := a.Ask(d, d, "Xcode", true)
	check(t, e)
	if !strings.Contains(answer, "WebDAV") {
		t.Fatal(answer)
	}
	hist, e := a.History()
	check(t, e)
	if len(hist) != 2 {
		t.Fatal(hist)
	}
	check(t, a.ClearChat())
}

func TestPause(t *testing.T) {
	a := testApp(t)
	c := a.Settings()
	c.Enabled = true
	check(t, a.Save(c, "", "", false, false))
	now := time.Now()
	check(t, a.pauseUntil(now.Add(time.Minute)))
	a.resumeIfDue(now)
	if a.Settings().Enabled {
		t.Fatal("premature resume")
	}
	restarted, e := newApp(t.Context(), a.s, a.os)
	check(t, e)
	restarted.resumeIfDue(now.Add(2 * time.Minute))
	if restarted.Settings().Enabled {
		t.Fatal("unexpected resume after restart")
	}
	a.resumeIfDue(now.Add(2 * time.Minute))
	if !a.Settings().Enabled {
		t.Fatal("failed to resume")
	}
	check(t, a.pauseUntil(now.Add(time.Minute)))
	check(t, a.Record(false))
	a.resumeIfDue(now.Add(2 * time.Minute))
	if a.Settings().Enabled {
		t.Fatal("manual pause was ignored")
	}
}
func TestThreads(t *testing.T) {
	a := testApp(t)
	seedYesterday(t, a)
	for _, id := range []string{"first", "second"} {
		_, e := a.Question(id, "2026-09-16", "2026-09-16", id)
		check(t, e)
	}
	check(t, a.RenameThread("first", "new name"))
	check(t, a.DeleteThread("second"))
	items, e := a.Threads()
	check(t, e)
	if len(items) != 1 || items[0].Title != "new name" {
		t.Fatal(items)
	}
	hist, e := a.Messages("first")
	check(t, e)
	if len(hist) != 2 || hist[0] != "first" {
		t.Fatal(hist)
	}
}
