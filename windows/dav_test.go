package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
)

func TestMultiDevice(t *testing.T) {
	const day = "2026-09-17"
	mac := "/Dayflow/" + day + "/timeline.json"
	files := map[string][]byte{mac: fixture(t)}
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		u, p, ok := r.BasicAuth()
		if !ok || u != "person" || p != "secret" {
			w.WriteHeader(401)
			return
		}
		name := r.URL.Path
		b, exists := files[name]
		tag := "\"" + digest(b) + "\""
		switch r.Method {
		case "MKCOL":
			files[name] = nil
			w.WriteHeader(201)
		case "PROPFIND":
			w.WriteHeader(207)
			fmt.Fprint(w, `<d:multistatus xmlns:d="DAV:">`)
			for n := range files {
				if path.Dir(strings.TrimSuffix(n, "/")) == path.Clean(name) {
					fmt.Fprintf(w, "<d:response><d:href>%s</d:href></d:response>", n)
				}
			}
			if name == "/Dayflow/" {
				fmt.Fprint(w, "<d:response><d:href>/Dayflow/"+day+"/</d:href></d:response>")
			}
			fmt.Fprint(w, "</d:multistatus>")
		case "GET":
			if !exists {
				w.WriteHeader(404)
				return
			}
			if r.Header.Get("If-None-Match") == tag {
				w.WriteHeader(304)
				return
			}
			w.Header().Set("ETag", tag)
			w.Write(b)
		case "PUT":
			if exists && r.Header.Get("If-Match") != tag || !exists && r.Header.Get("If-None-Match") != "*" {
				w.WriteHeader(412)
				return
			}
			files[name], _ = io.ReadAll(r.Body)
			w.WriteHeader(201)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()
	c := defaults()
	c.Server = server.URL
	c.User = "person"
	c.Media = true
	a := dav{t.Context(), c, "secret", testStore(t)}
	b := dav{t.Context(), c, "secret", testStore(t)}
	jpg, e := scaledJPEG(image.NewRGBA(image.Rect(0, 0, 8, 8)), 640)
	check(t, e)
	for _, d := range []dav{a, b} {
		check(t, d.s.add(sample{Day: day, At: 1790050000, App: "app", Span: 10}, jpg))
		check(t, d.s.analyze(t.Context(), model{c, ""}, true))
		check(t, d.run())
	}
	// Simulate a crash between the remote commit and local receipt.
	_, e = a.s.Exec("INSERT INTO publishing SELECT * FROM published")
	check(t, e)
	_, e = a.s.Exec("DELETE FROM published")
	check(t, e)
	a.c.Media = false
	check(t, a.s.edit(1, "new", "Work", "test"))
	check(t, a.run())
	check(t, b.run())
	peers, e := a.s.list("SELECT owner FROM peers")
	check(t, e)
	if len(peers) != 2 {
		t.Fatal(peers)
	}
	got, e := b.asset(a.s.device, day, digest(jpg))
	check(t, e)
	if !bytes.Equal(got, jpg) {
		t.Fatal("missing media")
	}
	file := "/" + a.root(a.s.device) + "/" + day + "/timeline.json"
	mu.Lock()
	if !bytes.Equal(files[mac], fixture(t)) || bytes.Contains(files[file], []byte("secret")) {
		t.Error("overwritten Mac or leaked credentials")
	}
	changed := bytes.Replace(files[file], []byte("new"), []byte("external"), 1)
	files[file] = changed
	mu.Unlock()
	if e = a.run(); !errors.Is(e, conflict) {
		t.Fatalf("expected conflict, got %v", e)
	}
	mu.Lock()
	if !bytes.Equal(files[file], changed) {
		t.Error("remote lost")
	}
	mu.Unlock()
}
func TestDAVRetry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(503)
		} else {
			w.WriteHeader(403)
		}
	}))
	defer srv.Close()
	d := dav{ctx: t.Context(), c: Config{Server: srv.URL}}
	if _, e := d.request("GET", "test", nil, ""); !errors.Is(e, unauthorized) || calls != 2 {
		t.Fatal(calls, e)
	}
}

func TestDAVCancelAndRedirect(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/unexpected", http.StatusFound)
			return
		}
		if r.URL.Path == "/unexpected" {
			t.Error("followed redirect")
		}
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	d := dav{ctx: ctx, c: Config{Server: srv.URL}}
	if _, e := d.request("GET", "redirect", nil, ""); e == nil {
		t.Fatal("accepted redirect")
	}
	if _, e := d.request("GET", "cancel", nil, ""); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
