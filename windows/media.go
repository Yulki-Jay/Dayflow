package main

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"errors"
	"golang.org/x/image/draw"
	"image"
	"image/jpeg"
	"path"
	"time"
)

func scaledJPEG(im image.Image, width int) ([]byte, error) {
	if rect := im.Bounds(); rect.Dx() > width {
		dst := image.NewRGBA(image.Rect(0, 0, width, max(1, rect.Dy()*width/rect.Dx())))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), im, rect, draw.Src, nil)
		im = dst
	}
	var buf bytes.Buffer
	e := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 72})
	return buf.Bytes(), e
}

func (d dav) upload(dir, day string, snap *Snapshot) error {
	rows, e := d.s.Query("SELECT samples.id,at,card FROM samples JOIN pictures USING(id) WHERE day=? ORDER BY samples.id", day)
	if e != nil {
		return e
	}
	defer rows.Close()
	type ref struct{ id, at, card int64 }
	var refs []ref
	for rows.Next() {
		var r ref
		if e = rows.Scan(&r.id, &r.at, &r.card); e != nil {
			return e
		}
		refs = append(refs, r)
	}
	if e = rows.Err(); e != nil || len(refs) == 0 {
		return e
	}
	if e = d.mkdir(path.Join(dir, "media")); e != nil {
		return e
	}
	m := snap.Media
	if m == nil {
		m = &Manifest{1, []Asset{}, []Frame{}, []Thumbnail{}}
		snap.Media = m
	}
	assets := map[string]bool{}
	frames := map[int64]bool{}
	thumbs := map[int64]bool{}
	for _, v := range m.Assets {
		assets[v.ID] = true
	}
	for _, v := range m.Frames {
		frames[v.ID] = true
	}
	for _, v := range m.Thumbnails {
		thumbs[v.Activity] = true
	}
	send := func(b []byte, video bool) (string, error) {
		hash := digest(b)
		if !assets[hash] {
			a := Asset{hash, "media/" + hash + ".jpg", "image/jpeg", len(b)}
			if video {
				a.Path = "media/" + hash + ".mp4"
				a.Mime = "video/mp4"
			}
			file := path.Join(dir, a.Path)
			if _, e := d.request("PUT", file, b, "*"); e != nil {
				if !errors.Is(e, conflict) {
					return "", e
				}
				r, e := d.request("GET", file, nil, "")
				if e != nil || digest(r.data) != hash {
					return "", conflict
				}
			}
			m.Assets = append(m.Assets, a)
			assets[hash] = true
		}
		return hash, nil
	}
	var lastSegment int64
	var lastHash string
	for _, r := range refs {
		if e := d.ctx.Err(); e != nil {
			return e
		}
		wantThumb := r.card > 0 && !thumbs[r.card]
		if !frames[r.id] {
			var segment int64
			var idx int
			e = d.s.QueryRow("SELECT segment,idx FROM offsets WHERE id=?", r.id).Scan(&segment, &idx)
			if e != nil && e != sql.ErrNoRows {
				return e
			}
			var offset *int
			var hash string
			if segment > 0 {
				offset = &idx
				if segment != lastSegment {
					b, _, e := d.s.segment(r.id)
					if e != nil {
						return e
					}
					lastHash, e = send(b, true)
					if e != nil {
						return e
					}
					lastSegment = segment
				}
				hash = lastHash
			} else {
				b, e := d.s.image(r.id)
				if e != nil {
					return e
				}
				hash, e = send(b, false)
				if e != nil {
					return e
				}
			}
			m.Frames = append(m.Frames, Frame{r.id, iso(time.Unix(r.at, 0)), hash, offset})
		}
		if wantThumb {
			b, e := d.s.image(r.id)
			if e != nil {
				return e
			}
			im, e := jpeg.Decode(bytes.NewReader(b))
			if e != nil {
				return e
			}
			small, e := scaledJPEG(im, 640)
			if e != nil {
				return e
			}
			hash, e := send(small, false)
			if e != nil {
				return e
			}
			m.Thumbnails = append(m.Thumbnails, Thumbnail{r.card, hash})
			thumbs[r.card] = true
		}
	}
	return nil
}

func (d dav) asset(owner, day, hash string) ([]byte, error) {
	if _, err := hex.DecodeString(hash); err != nil || !validDay(day) || owner != "mac" && !isDevice(owner) || len(hash) != 64 {
		return nil, errors.New("无效媒体标识")
	}
	var b []byte
	if e := d.s.QueryRow("SELECT body FROM peers WHERE scope=? AND owner=? AND day=?", d.c.scope(), owner, day).Scan(&b); e != nil {
		return nil, e
	}
	s, e := parseSnapshot(b, day)
	if e != nil {
		return nil, e
	}
	if s.Media != nil {
		for _, a := range s.Media.Assets {
			if a.ID != hash || (a.Path != "media/"+hash+".jpg" && a.Path != "media/"+hash+".mp4") {
				continue
			}
			r, e := d.request("GET", path.Join(d.root(owner), day, a.Path), nil, "")
			if e != nil {
				return nil, e
			}
			if r.status != 200 || len(r.data) != a.Size || digest(r.data) != hash {
				return nil, errors.New("媒体校验失败")
			}
			return r.data, nil
		}
	}
	return nil, errors.New("未找到媒体")
}
