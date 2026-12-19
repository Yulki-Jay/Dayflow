package main

import (
	"bytes"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	_ "time/tzdata"
)

func TestDPAPI(t *testing.T) {
	secret := []byte("Dayflow DPAPI round trip")
	encrypted, e := protect(secret, true)
	check(t, e)
	if bytes.Contains(encrypted, secret) {
		t.Fatal("plaintext")
	}
	value, e := protect(encrypted, false)
	check(t, e)
	if !bytes.Equal(value, secret) {
		t.Fatal("round trip failed")
	}
}

// Explicit opt-in for an isolated desktop with Notepad in the foreground.
// Never capture a developer's interactive desktop as part of normal tests.
func TestIsolatedCapture(t *testing.T) {
	if os.Getenv("DAYFLOW_ISOLATED_NOTEPAD") != "1" {
		t.Skip("requires isolated Notepad desktop")
	}
	_, app, _ := foreground()
	if !strings.EqualFold(app, "notepad") {
		t.Fatalf("expected Notepad on private desktop, got %q", app)
	}
	c := defaults()
	p, b, e := capture(c)
	check(t, e)
	if len(p.Icon) == 0 {
		t.Error("missing foreground icon")
	}
	if !strings.EqualFold(p.App, "notepad") {
		t.Fatal("capture did not identify Notepad")
	}
	info, e := jpeg.DecodeConfig(bytes.NewReader(b))
	check(t, e)
	if info.Height > c.Height || info.Width < 100 {
		t.Fatal(info)
	}
	c.Exclude = "notepad"
	_, b, e = capture(c)
	check(t, e)
	if b != nil {
		t.Fatal("excluded foreground captured")
	}
}
