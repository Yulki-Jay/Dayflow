package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type frameSource struct{ ID, At int64 }

func (s *store) sources(card int64, raw bool) ([]frameSource, error) {
	q := "SELECT id,at FROM samples JOIN pictures USING(id) WHERE card=?"
	if raw {
		q += " AND data IS NOT NULL"
	}
	rows, e := s.Query(q+" ORDER BY id", card)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []frameSource
	for rows.Next() {
		var f frameSource
		if e = rows.Scan(&f.ID, &f.At); e != nil {
			return nil, e
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Video is exchanged with the user's local FFmpeg through pipes. JPEGs never
// leave the database for a staging directory. Keep the presentation time for
// encoded frame i equal to i seconds for the macOS WebDAV reader.
func (s *store) movie(ctx context.Context, frames []frameSource, hevc bool, dest io.Writer) error {
	if len(frames) == 0 {
		return errors.New("未找到可用画面")
	}
	exe, e := program("ffmpeg")
	if e != nil {
		return e
	}
	first, e := s.image(frames[0].ID)
	if e != nil {
		return e
	}
	info, e := jpeg.DecodeConfig(bytes.NewReader(first))
	if e != nil {
		return e
	}
	w, h := max(64, info.Width/2*2), max(64, info.Height/2*2)
	fps, codec, tag := "10", "libx264", "avc1"
	if hevc {
		fps, codec, tag = "1", "libx265", "hvc1"
	}
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1", w, h, w, h)
	args := []string{"-v", "error", "-f", "image2pipe", "-framerate", fps, "-c:v", "mjpeg", "-i", "pipe:0", "-an", "-vf", filter, "-c:v", codec, "-tag:v", tag, "-preset", "veryfast", "-threads", "2", "-pix_fmt", "yuv420p", "-crf", "23"}
	if hevc {
		args = append(args, "-x265-params", "pools=2:frame-threads=1:keyint=10:log-level=error")
	}
	args = append(args, "-movflags", "frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
	cmd := exec.CommandContext(ctx, exe, args...)
	configureChild(cmd)
	cmd.Stdout = dest
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	for _, f := range frames {
		var data []byte
		data, e = s.image(f.ID)
		if e != nil {
			break
		}
		if _, e = input.Write(data); e != nil {
			break
		}
	}
	input.Close()
	wait := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		return e
	}
	if wait != nil {
		return fmt.Errorf("FFmpeg 编码失败，检查 %s 支持: %w", codec, wait)
	}
	return nil
}
func decodeFrame(ctx context.Context, mp4 []byte, idx int) ([]byte, error) {
	exe, e := program("ffmpeg")
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-v", "error", "-threads", "2", "-i", "pipe:0", "-ss", strconv.Itoa(idx), "-frames:v", "1", "-c:v", "mjpeg", "-f", "image2pipe", "pipe:1")
	configureChild(cmd)
	cmd.Stdin = bytes.NewReader(mp4)
	b, e := cmd.Output()
	if e != nil || len(b) == 0 {
		return nil, errors.New("无法解码 HEVC 帧")
	}
	if _, e = jpeg.DecodeConfig(bytes.NewReader(b)); e != nil {
		return nil, e
	}
	return b, nil
}
func (s *store) compress(ctx context.Context, card int64) error {
	frames, e := s.sources(card, true)
	if e != nil {
		return e
	}
	for len(frames) > 0 {
		n := 1
		for n < len(frames) && frames[n].At-frames[0].At < 600 && n < 120 {
			n++
		}
		group := frames[:n]
		frames = frames[n:]
		var buf bytes.Buffer
		if e = s.movie(ctx, group, true, &buf); e != nil {
			return e
		}
		if buf.Len() > 32<<20 {
			return errors.New("压缩片段过大，保留原始画面")
		}
		// Verify the last presentation timestamp before replacing any source.
		if _, e = decodeFrame(ctx, buf.Bytes(), len(group)-1); e != nil {
			return e
		}
		if e = s.replaceFrames(group, buf.Bytes()); e != nil {
			return e
		}
	}
	return nil
}
func (s *store) replaceFrames(group []frameSource, video []byte) error {
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	segment := group[len(group)-1].ID
	if _, e = tx.Exec("INSERT INTO segments VALUES(?,?)", segment, video); e != nil {
		return e
	}
	for i, f := range group {
		size := 0
		if f.ID == segment {
			size = len(video)
		}
		r, e := tx.Exec("UPDATE pictures SET data=NULL,size=? WHERE id=? AND data IS NOT NULL", size, f.ID)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return errors.New("采样已清理，取消压缩")
		}
		if _, e = tx.Exec("INSERT INTO offsets VALUES(?,?,?)", f.ID, segment, i); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *store) segment(id int64) ([]byte, int, error) {
	var b []byte
	var idx int
	e := s.QueryRow("SELECT data,idx FROM segments JOIN offsets ON segments.id=offsets.segment WHERE offsets.id=?", id).Scan(&b, &idx)
	return b, idx, e
}
func (a *App) compressNext() {
	if !a.encoding.TryLock() {
		return
	}
	defer a.encoding.Unlock()
	var id int64
	e := a.s.QueryRow("SELECT card FROM samples JOIN pictures USING(id) WHERE card>0 AND data IS NOT NULL ORDER BY id DESC LIMIT 1").Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return
	}
	if e == nil {
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
		defer cancel()
		e = a.s.compress(ctx, id)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.status.Video = ""
	if e != nil {
		a.status.Video = e.Error()
	}
}
func (a *App) timelapse(card int64, dest string) error {
	frames, e := a.s.sources(card, false)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(dest), ".dayflow-video-*.mp4")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	defer cancel()
	e = a.s.movie(ctx, frames, false, f)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), dest)
}
