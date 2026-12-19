package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGemini(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1beta/models/gemini-test:generateContent" || r.Header.Get("x-goog-api-key") != "test" || !strings.Contains(string(b), "inline_data") {
			t.Error("invalid Gemini request")
		}
		io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"OK"}]}}]}`)
	}))
	defer srv.Close()
	a := testApp(t)
	c := a.Settings()
	c.AI = true
	c.Model = "gemini-test"
	c.Endpoint = srv.URL + "/v1beta"
	check(t, a.Save(c, "old", "", false, false))
	c.Provider = "gemini"
	check(t, a.Save(c, "", "", false, false))
	if a.current().Key != "" {
		t.Fatal("key retained on provider change")
	}
	v, e := (model{c, "test"}).complete(t.Context(), "system", "test", [][]byte{{1}})
	check(t, e)
	if v != "OK" {
		t.Fatal(v)
	}
}
func TestCLITransport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, provider := range []string{"codex", "claude"} {
		script := `#!/bin/sh
IFS= read -r line || true
case "$line" in
 *inline*|*base64*) printf '%s\n' '{"type":"result","result":"OK"}';;
 *) [ -s frame-00.jpg ] || exit 1; printf OK >answer.txt;;
esac`
		check(t, os.WriteFile(filepath.Join(dir, provider), []byte(script), 0700))
		c := defaults()
		c.AI = true
		c.Provider = provider
		v, e := (model{c, ""}).complete(t.Context(), "system", "test", [][]byte{{1}})
		check(t, e)
		if v != "OK" {
			t.Fatal(v)
		}
	}
}
