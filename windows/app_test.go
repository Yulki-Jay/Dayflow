package main

import (
	"encoding/json"
	"strings"
	"testing"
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
