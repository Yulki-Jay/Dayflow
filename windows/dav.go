package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (c Config) scope() string {
	return digest([]byte(strings.Join([]string{c.Server, c.User, c.Folder, c.Filename}, "\x00")))
}

type dav struct {
	ctx      context.Context
	c        Config
	password string
	s        *store
}
type reply struct {
	status int
	tag    string
	data   []byte
}

var conflict = errors.New("远端快照在其他位置发生变更，已阻止覆盖")
var unauthorized = errors.New("WebDAV 拒绝访问，请检查凭据和权限")

func (d dav) request(method, name string, body []byte, cond string) (reply, error) {
	u, e := endpoint(d.c.Server)
	if e != nil {
		return reply{}, e
	}
	u.Path = path.Join(u.Path, name)
	u.RawPath = ""
	if method == "PROPFIND" || method == "MKCOL" {
		u.Path = strings.TrimRight(u.Path, "/") + "/"
	}
	for attempt := 0; ; attempt++ {
		req, e := http.NewRequestWithContext(d.ctx, method, u.String(), bytes.NewReader(body))
		if e != nil {
			return reply{}, e
		}
		req.SetBasicAuth(d.c.User, d.password)
		switch method {
		case "PROPFIND":
			req.Header.Set("Depth", "1")
			req.Header.Set("Content-Type", "application/xml")
		case "GET":
			if cond != "" {
				req.Header.Set("If-None-Match", cond)
			}
		case "PUT":
			if cond == "*" {
				req.Header.Set("If-None-Match", "*")
			} else if cond != "" {
				req.Header.Set("If-Match", cond)
			} else {
				return reply{}, conflict
			}
			if strings.HasSuffix(name, ".jpg") {
				req.Header.Set("Content-Type", "image/jpeg")
			} else if strings.HasSuffix(name, ".mp4") {
				req.Header.Set("Content-Type", "video/mp4")
			} else {
				req.Header.Set("Content-Type", "application/json; charset=utf-8")
			}
		}
		resp, e := client.Do(req)
		if e == nil {
			r := reply{status: resp.StatusCode, tag: resp.Header.Get("ETag")}
			r.data, e = io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
			resp.Body.Close()
			if e != nil {
				return r, e
			}
			if len(r.data) > 32<<20 {
				return r, errors.New("远端文件超过 32 MB")
			}
			switch {
			case r.status >= 200 && r.status < 300, method == "GET" && (r.status == 404 || r.status == 304), method == "MKCOL" && r.status == 405:
				return r, nil
			case r.status == 401 || r.status == 403:
				return r, unauthorized
			case r.status == 412:
				return r, conflict
			}
			e = fmt.Errorf("WebDAV %s HTTP %d", method, r.status)
			if r.status < 500 && r.status != 429 && r.status != 408 {
				return r, e
			}
		}
		if attempt >= 2 {
			return reply{}, e
		}
		select {
		case <-d.ctx.Done():
			return reply{}, d.ctx.Err()
		case <-time.After(time.Duration(1<<attempt) * 250 * time.Millisecond):
		}
	}
}
func (d dav) mkdir(name string) error { _, e := d.request("MKCOL", name, nil, ""); return e }
func (d dav) list(name string) ([]string, error) {
	r, e := d.request("PROPFIND", name, []byte(`<?xml version="1.0"?><propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`), "")
	if e != nil {
		return nil, e
	}
	var doc struct {
		Entries []struct {
			Href string `xml:"href"`
		} `xml:"response"`
	}
	if e = xml.Unmarshal(r.data, &doc); e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	var result []string
	for _, item := range doc.Entries {
		u, e := url.Parse(item.Href)
		if e != nil {
			continue
		}
		leaf := path.Base(u.Path)
		if leaf != path.Base(name) && !seen[leaf] && (validDay(leaf) || isDevice(leaf)) {
			seen[leaf] = true
			result = append(result, leaf)
		}
	}
	return result, nil
}
func isDevice(id string) bool { return len(id) == 36 && uuid.Validate(id) == nil }
func (d dav) root(owner string) string {
	if owner == "mac" {
		return d.c.Folder
	}
	return path.Join(d.c.Folder, "devices", owner)
}
func (d dav) pull(owner string) error {
	root := d.root(owner)
	days, e := d.list(root)
	if e != nil {
		return e
	}
	for _, day := range days {
		if !validDay(day) {
			continue
		}
		var tag string
		e = d.s.QueryRow("SELECT etag FROM peers WHERE scope=? AND owner=? AND day=?", d.c.scope(), owner, day).Scan(&tag)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		r, e := d.request("GET", path.Join(root, day, d.c.Filename), nil, tag)
		if e != nil {
			return e
		}
		if r.status == 304 || r.status == 404 {
			continue
		}
		snap, e := parseSnapshot(r.data, day)
		if e != nil {
			return fmt.Errorf("%s %s: %w", owner, day, e)
		}
		if owner != "mac" && snap.Source.Device != owner {
			return conflict
		}
		_, e = d.s.Exec("INSERT OR REPLACE INTO peers VALUES(?,?,?,?,?)", d.c.scope(), owner, day, r.tag, r.data)
		if e != nil {
			return e
		}
	}
	return nil
}

func (d dav) publish(day string, media bool) error {
	dir := path.Join(d.root(d.s.device), day)
	if e := d.mkdir(dir); e != nil {
		return e
	}
	filename := path.Join(dir, d.c.Filename)
	r, e := d.request("GET", filename, nil, "")
	if e != nil {
		return e
	}
	snap, e := d.s.local(d.c, day)
	if e != nil {
		return e
	}
	cond := "*"
	var saved string
	e = d.s.QueryRow("SELECT digest FROM published WHERE scope=? AND day=?", d.c.scope(), day).Scan(&saved)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	if r.status != 404 {
		// If the previous process exited after PUT but before committing locally,
		// recognise only the exact bytes recorded for that in-flight publication.
		actual := digest(r.data)
		if saved != actual {
			var pending string
			e = d.s.QueryRow("SELECT digest FROM publishing WHERE scope=? AND day=?", d.c.scope(), day).Scan(&pending)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return e
			}
			if actual != pending {
				return conflict
			}
			if _, e = d.s.Exec("INSERT OR REPLACE INTO published VALUES(?,?,?)", d.c.scope(), day, actual); e != nil {
				return e
			}
		}
		old, e := parseSnapshot(r.data, day)
		if e != nil {
			return e
		}
		if old.Source.Device != d.s.device {
			return conflict
		}
		snap.Media = old.Media
		snap.Generated = old.Generated
		cond = r.tag
	}
	if media {
		if e = d.upload(dir, day, &snap); e != nil {
			return e
		}
	}
	b, e := json.Marshal(snap)
	if e != nil {
		return e
	}
	if !bytes.Equal(b, r.data) {
		// Never adopt an unrelated revision, even if the server gave us a fresh tag.
		if r.status != 404 && (!strings.HasPrefix(cond, "\"") || !strings.HasSuffix(cond, "\"")) {
			return conflict
		}
		snap.Generated = iso(time.Now())
		b, e = json.Marshal(snap)
		if e != nil {
			return e
		}
		if len(b) > 32<<20 {
			return errors.New("每日快照超过读取上限")
		}
		if _, e = d.s.Exec("INSERT OR REPLACE INTO publishing VALUES(?,?,?)", d.c.scope(), day, digest(b)); e != nil {
			return e
		}
		if _, e = d.request("PUT", filename, b, cond); e != nil {
			return e
		}
	}
	tx, e := d.s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO published VALUES(?,?,?)", d.c.scope(), day, digest(b)); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM publishing WHERE scope=? AND day=?", d.c.scope(), day); e != nil {
		return e
	}
	return tx.Commit()
}

func (d dav) run() error {
	if d.c.User == "" || d.password == "" {
		return errors.New("请填写 WebDAV 用户名和密码")
	}
	if e := d.c.validate(); e != nil {
		return e
	}
	var dir string
	for _, part := range strings.Split(d.root(d.s.device), "/") {
		if part == "" {
			continue
		}
		dir = path.Join(dir, part)
		if e := d.mkdir(dir); e != nil {
			return e
		}
	}
	devices, e := d.list(path.Join(d.c.Folder, "devices"))
	if e != nil {
		return e
	}
	var problems []error
	for _, owner := range append([]string{"mac"}, devices...) {
		if owner == d.s.device || owner != "mac" && !isDevice(owner) {
			continue
		}
		if e = d.pull(owner); e != nil {
			if errors.Is(e, unauthorized) || d.ctx.Err() != nil {
				return e
			}
			problems = append(problems, e)
		}
	}
	days, e := d.s.list("SELECT day FROM days ORDER BY day DESC")
	if e != nil {
		return e
	}
	ready := map[string]bool{}
	for _, media := range []bool{false, true} {
		if media && !d.c.Media {
			break
		}
		for _, day := range days {
			if !validDay(day) {
				return errors.New("无效日期")
			}
			if media && !ready[day] {
				continue
			}
			if e = d.publish(day, media); e != nil {
				if errors.Is(e, unauthorized) || d.ctx.Err() != nil {
					return e
				}
				problems = append(problems, fmt.Errorf("%s: %w", day, e))
			} else {
				ready[day] = true
			}
		}
	}
	return errors.Join(problems...)
}
