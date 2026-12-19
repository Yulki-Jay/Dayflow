package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVideoRoundtrip(t *testing.T) {
	if _, e := program("ffmpeg"); e != nil {
		t.Skip("FFmpeg not on PATH")
	}
	a := testApp(t)
	now := time.Now()
	d := dayOf(now)
	for i := 0; i < 6; i++ {
		im := image.NewRGBA(image.Rect(0, 0, 320, 180))
		draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{uint8(i * 35), 66, 99, 255}), image.Point{}, draw.Src)
		b, e := scaledJPEG(im, 320)
		check(t, e)
		check(t, a.s.add(sample{Day: d, At: now.Unix() + int64(i)*10, Span: 10, App: "app"}, b))
	}
	check(t, a.Analyze(0))
	check(t, a.s.compress(t.Context(), 1))
	for id := int64(1); id <= 6; id++ {
		b, idx, e := a.s.segment(id)
		check(t, e)
		if idx != int(id-1) || !bytes.Contains(b, []byte("hvc1")) {
			t.Fatal("HEVC index")
		}
		data, e := a.s.image(id)
		check(t, e)
		im, e := jpeg.Decode(bytes.NewReader(data))
		check(t, e)
		r, _, _, _ := im.At(100, 90).RGBA()
		diff := int(r/257) - int(id-1)*35
		if diff > 12 || diff < -12 {
			t.Fatal(id, diff)
		}
	}
	file := filepath.Join(t.TempDir(), "lapse.mp4")
	check(t, a.timelapse(1, file))
	b, e := os.ReadFile(file)
	check(t, e)
	if !bytes.Contains(b, []byte("avc1")) {
		t.Fatal("missing H.264")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" && filepath.Ext(r.URL.Path) == ".mp4" && r.Header.Get("Content-Type") != "video/mp4" {
			t.Error("wrong type")
		}
		w.WriteHeader(201)
	}))
	defer srv.Close()
	c := a.Settings()
	c.Server = srv.URL
	snap, e := a.s.local(c, d)
	check(t, e)
	check(t, (dav{t.Context(), c, "", a.s}).upload("day", d, &snap))
	if len(snap.Media.Assets) != 2 || len(snap.Media.Thumbnails) != 1 {
		t.Fatal("expected one video and one thumbnail")
	}
	for i, f := range snap.Media.Frames {
		if f.Index == nil || i != *f.Index || f.Asset != snap.Media.Assets[0].ID {
			t.Fatal(f)
		}
	}
	check(t, a.Delete(1))
	var n int
	check(t, a.s.QueryRow("SELECT count(*) FROM segments").Scan(&n))
	if n != 0 {
		t.Fatal("orphan video")
	}
}
