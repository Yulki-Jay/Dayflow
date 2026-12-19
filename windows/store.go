package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"time"
)

type store struct {
	*sql.DB
	device   string
	mediaDir string
}

//go:embed schema.sql
var officialStorageSchema string

func openStore(path string) (*store, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	s := &store{DB: db, mediaDir: filepath.Join(filepath.Dir(path), "recordings")}
	if e = os.MkdirAll(s.mediaDir, 0700); e != nil {
		db.Close()
		return nil, e
	}
	_, e = db.Exec(`
 PRAGMA auto_vacuum=INCREMENTAL;
 PRAGMA journal_mode=WAL;
 PRAGMA busy_timeout=5000;
 PRAGMA secure_delete=ON;
 CREATE TABLE IF NOT EXISTS icons(name TEXT PRIMARY KEY,data BLOB);
 CREATE TABLE IF NOT EXISTS goals(day TEXT PRIMARY KEY,skip INTEGER,body BLOB);
 CREATE TABLE IF NOT EXISTS ratings(day TEXT,start INTEGER,end INTEGER,rating TEXT,PRIMARY KEY(day,start));
 CREATE TABLE IF NOT EXISTS flow(id TEXT PRIMARY KEY,started INTEGER,ended INTEGER,body BLOB);
 CREATE TABLE IF NOT EXISTS prefs(key TEXT PRIMARY KEY,value BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS samples(id INTEGER PRIMARY KEY AUTOINCREMENT,day TEXT,at INTEGER,span INTEGER,app TEXT,title TEXT,idle INTEGER,card INTEGER DEFAULT 0);
 CREATE INDEX IF NOT EXISTS pending ON samples(card,id);
 CREATE INDEX IF NOT EXISTS daily ON samples(day,id);
 CREATE TABLE IF NOT EXISTS segments(id INTEGER PRIMARY KEY,data BLOB);
 CREATE TABLE IF NOT EXISTS offsets(id INTEGER PRIMARY KEY,segment INTEGER,idx INTEGER);
 CREATE INDEX IF NOT EXISTS segmentFrames ON offsets(segment);
 CREATE TABLE IF NOT EXISTS pictures(id INTEGER PRIMARY KEY,size INTEGER,data BLOB);
 CREATE TRIGGER IF NOT EXISTS deleteOffset AFTER DELETE ON pictures
 BEGIN
 DELETE FROM segments WHERE id=OLD.id;
 DELETE FROM offsets WHERE id=OLD.id;
 END;
 CREATE INDEX IF NOT EXISTS pictureSizes ON pictures(size);
 CREATE TABLE IF NOT EXISTS cards(id INTEGER PRIMARY KEY AUTOINCREMENT,day TEXT,body BLOB);
 CREATE INDEX IF NOT EXISTS byDay ON cards(day,id);
 CREATE TABLE IF NOT EXISTS retries(card INTEGER PRIMARY KEY,provider TEXT,due INTEGER,attempts INTEGER);
 CREATE TRIGGER IF NOT EXISTS cancelUpdated AFTER UPDATE ON cards
 BEGIN DELETE FROM retries WHERE card=NEW.id; END;
 CREATE TRIGGER IF NOT EXISTS cancelRemoved AFTER DELETE ON cards
 BEGIN DELETE FROM retries WHERE card=OLD.id; END;
 CREATE TABLE IF NOT EXISTS briefs(day TEXT PRIMARY KEY,body BLOB);
 CREATE TABLE IF NOT EXISTS attempts(day TEXT PRIMARY KEY,n INTEGER);
 CREATE TABLE IF NOT EXISTS notes(day TEXT PRIMARY KEY,body BLOB);
 CREATE TABLE IF NOT EXISTS peers(scope TEXT,owner TEXT,day TEXT,etag TEXT,body BLOB,PRIMARY KEY(scope,owner,day));
 CREATE TABLE IF NOT EXISTS publishing(scope TEXT,day TEXT,digest TEXT,PRIMARY KEY(scope,day));
 CREATE TABLE IF NOT EXISTS published(scope TEXT,day TEXT,digest TEXT,PRIMARY KEY(scope,day));
 CREATE TABLE IF NOT EXISTS conversations(id TEXT PRIMARY KEY,title TEXT,changed INTEGER);
 CREATE TABLE IF NOT EXISTS messages(id INTEGER PRIMARY KEY,thread TEXT,role TEXT,message TEXT);
 CREATE INDEX IF NOT EXISTS threadOrder ON messages(thread,id);
 CREATE TABLE IF NOT EXISTS chat(id INTEGER PRIMARY KEY,role TEXT,message TEXT);
 CREATE TABLE IF NOT EXISTS days(day TEXT PRIMARY KEY);
 BEGIN IMMEDIATE;
 INSERT OR IGNORE INTO conversations SELECT 'default','之前的问答',0 WHERE EXISTS(SELECT 1 FROM chat);
 INSERT INTO messages(thread,role,message) SELECT 'default',role,message FROM chat ORDER BY id;
 DELETE FROM chat;
 COMMIT;
 `)
	if e == nil {
		_, e = db.Exec(officialStorageSchema)
	}
	if e == nil {
		_, e = db.Exec("INSERT OR IGNORE INTO prefs VALUES('device',?)", uuid.NewString())
	}
	if e == nil {
		e = db.QueryRow("SELECT value FROM prefs WHERE key='device'").Scan(&s.device)
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	if e = s.importOfficialIfNeeded(); e != nil {
		db.Close()
		return nil, e
	}
	return s, nil
}

// Import records written by the official macOS schema when a user opens a
// copied database or restores a backup. Existing Windows rows always win.
func (s *store) importOfficialIfNeeded() error {
	var n int
	if e := s.QueryRow("SELECT COUNT(*) FROM cards").Scan(&n); e != nil {
		return e
	}
	if n > 0 {
		return nil
	}
	rows, e := s.Query("SELECT id,start,end,start_ts,end_ts,day,title,summary,category,subcategory,detailed_summary,metadata,is_deleted FROM timeline_cards WHERE coalesce(is_deleted,0)=0 ORDER BY id")
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var start, end, day, title, summary, category, sub, detail, meta string
		var st, et sql.NullInt64
		var deleted int
		if e = rows.Scan(&id, &start, &end, &st, &et, &day, &title, &summary, &category, &sub, &detail, &meta, &deleted); e != nil {
			return e
		}
		if deleted != 0 {
			continue
		}
		a := Activity{ID: id, Start: iso(time.Unix(st.Int64, 0)), End: iso(time.Unix(et.Int64, 0)), Day: day, From: start, To: end, Category: category, Sub: sub, Title: title, Summary: summary, Detail: detail}
		var md TimelineMetadata
		if json.Unmarshal([]byte(meta), &md) == nil {
			a.Sites = md.AppSites
			a.Distractions = md.Distractions
		}
		b, _ := json.Marshal(a)
		if _, e = s.Exec("INSERT OR REPLACE INTO cards(id,day,body) VALUES(?,?,?)", id, day, b); e != nil {
			return e
		}
		if _, e = s.Exec("INSERT OR IGNORE INTO days VALUES(?)", day); e != nil {
			return e
		}
	}
	rows, e = s.Query("SELECT standup_day,payload_json,created_at,updated_at FROM daily_standup_entries")
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var day, payload, created, updated string
		if e = rows.Scan(&day, &payload, &created, &updated); e != nil {
			return e
		}
		if _, e = s.Exec("INSERT OR IGNORE INTO notes VALUES(?,?,?)", day, payload, created); e != nil {
			return e
		}
		if _, e = s.Exec("INSERT OR IGNORE INTO days VALUES(?)", day); e != nil {
			return e
		}
	}
	return rows.Err()
}

type sample struct {
	Icon            []byte
	ID, At          int64
	Day, App, Title string
	Span, Idle      int
}

func (s *store) add(p sample, jpeg []byte) error {
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR IGNORE INTO days VALUES(?)", p.Day); e != nil {
		return e
	}
	r, e := tx.Exec("INSERT INTO samples(day,at,span,app,title,idle) VALUES(?,?,?,?,?,?)", p.Day, p.At, p.Span, p.App, p.Title, p.Idle)
	if e != nil {
		return e
	}
	id, e := r.LastInsertId()
	if e != nil {
		return e
	}
	var mediaPath string
	if len(jpeg) > 0 {
		mediaPath = filepath.Join(s.mediaDir, fmt.Sprintf("%d.jpg", id))
		if e = os.WriteFile(mediaPath, jpeg, 0600); e != nil {
			return e
		}
		defer func() {
			if e != nil {
				_ = os.Remove(mediaPath)
			}
		}()
		if _, e = tx.Exec("INSERT OR REPLACE INTO screenshots(id,captured_at,file_path,file_size,idle_seconds_at_capture,is_deleted) VALUES(?,?,?,?,?,0)", id, p.At, mediaPath, len(jpeg), p.Idle); e != nil {
			return e
		}
	}
	if len(p.Icon) > 0 {
		if _, e = tx.Exec("INSERT OR REPLACE INTO icons VALUES(?,?)", p.App, p.Icon); e != nil {
			return e
		}
	}
	if len(jpeg) > 0 {
		if _, e = tx.Exec("INSERT INTO pictures VALUES(?,?,?)", id, len(jpeg), jpeg); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *store) prune(c Config, now time.Time) error {
	// Keep metadata for pending analysis, even when its image expires.
	cutoff := now.AddDate(0, 0, -c.Retention).Unix()
	_, e := s.Exec(`DELETE FROM pictures WHERE id IN (SELECT id FROM samples WHERE at<?)
 OR id IN (SELECT id FROM offsets WHERE segment IN (SELECT segment FROM offsets JOIN samples USING(id) WHERE at<?))
 OR id IN (SELECT id FROM (SELECT id,sum(size) OVER(ORDER BY id DESC) total FROM pictures) WHERE total>?)`, cutoff, cutoff, int64(c.LimitMB)<<20)
	if e != nil {
		return e
	}
	if _, e = s.Exec("DELETE FROM samples WHERE card>0 AND id NOT IN (SELECT id FROM pictures)"); e != nil {
		return e
	}
	_, e = s.Exec("PRAGMA incremental_vacuum(1024)")
	return e
}
func (s *store) local(c Config, day string) (Snapshot, error) {
	snap := Snapshot{Schema: 1, Generated: iso(time.Now()), Source: Source{"Dayflow", version, c.Zone, s.device}, Categories: c.Categories, Activities: []Activity{}, Standups: []Standup{}}
	rows, e := s.Query("SELECT body FROM cards WHERE day=? ORDER BY id", day)
	if e != nil {
		return snap, e
	}
	defer rows.Close()
	var b []byte
	for rows.Next() {
		var a Activity
		if e = rows.Scan(&b); e != nil {
			return snap, e
		}
		if e = json.Unmarshal(b, &a); e != nil {
			return snap, e
		}
		snap.Activities = append(snap.Activities, a)
	}
	if e = rows.Err(); e != nil {
		return snap, e
	}
	e = s.QueryRow("SELECT body FROM notes WHERE day=?", day).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return snap, nil
	}
	if e != nil {
		return snap, e
	}
	var n Standup
	if e = json.Unmarshal(b, &n); e != nil {
		return snap, e
	}
	snap.Standups = append(snap.Standups, n)
	return snap, nil
}
func (s *store) note(day, payload string) error {
	if !validDay(day) || !json.Valid([]byte(payload)) {
		return errors.New("站会格式错误")
	}
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR IGNORE INTO days VALUES(?)", day); e != nil {
		return e
	}
	now := iso(time.Now())
	n := Standup{day, payload, now, now}
	var b []byte
	if e = tx.QueryRow("SELECT body FROM notes WHERE day=?", day).Scan(&b); e == nil {
		var old Standup
		if e = json.Unmarshal(b, &old); e != nil {
			return e
		}
		n.Created = old.Created
	} else if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	b, e = json.Marshal(n)
	if e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT OR REPLACE INTO notes VALUES(?,?)", day, b); e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT OR REPLACE INTO daily_standup_entries(standup_day,payload_json,created_at,updated_at) VALUES(?,?,?,?)", day, n.Payload, n.Created, n.Updated); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *store) commitBatch(group []sample, a Activity) error {
	return s.saveBatch(group, a, "")
}

func (s *store) saveBatch(group []sample, a Activity, retryProvider string) error {
	return s.saveParts([]activityPart{{group, a}}, retryProvider)
}
func (s *store) saveParts(parts []activityPart, retryProvider string) error {
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if len(parts) == 0 {
		return errors.New("没有可保存的卡片")
	}
	batchStart, batchEnd := parts[0].samples[0].At, parts[len(parts)-1].samples[len(parts[len(parts)-1].samples)-1].At+int64(parts[len(parts)-1].samples[len(parts[len(parts)-1].samples)-1].Span)
	br, e := tx.Exec("INSERT INTO analysis_batches(batch_start_ts,batch_end_ts,status) VALUES(?,?,'completed')", batchStart, batchEnd)
	if e != nil {
		return e
	}
	batchID, e := br.LastInsertId()
	if e != nil {
		return e
	}
	for _, part := range parts {
		group, a := part.samples, part.card
		r, e := tx.Exec("INSERT INTO cards(day) VALUES(?)", a.Day)
		if e != nil {
			return e
		}
		if a.ID, e = r.LastInsertId(); e != nil {
			return e
		}
		b, e := json.Marshal(a)
		if e != nil {
			return e
		}
		if _, e = tx.Exec("UPDATE cards SET body=? WHERE id=?", b, a.ID); e != nil {
			return e
		}
		meta, _ := json.Marshal(TimelineMetadata{Distractions: a.Distractions, AppSites: a.Sites})
		if _, e = tx.Exec("INSERT OR REPLACE INTO timeline_cards(id,batch_id,start,end,start_ts,end_ts,day,title,summary,category,subcategory,detailed_summary,metadata,is_deleted) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,0)", a.ID, batchID, a.From, a.To, timeToUnix(a.Start), timeToUnix(a.End), a.Day, a.Title, a.Summary, a.Category, a.Sub, a.Detail, string(meta)); e != nil {
			return e
		}
		for _, sample := range group {
			if _, e = tx.Exec("INSERT OR IGNORE INTO batch_screenshots(batch_id,screenshot_id) VALUES(?,?)", batchID, sample.ID); e != nil {
				return e
			}
		}
		r, e = tx.Exec("UPDATE samples SET card=? WHERE card=0 AND id BETWEEN ? AND ?", a.ID, group[0].ID, group[len(group)-1].ID)
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n != int64(len(group)) {
			return errors.New("采样已变更，请重试")
		}
		if retryProvider != "" {
			if _, e = tx.Exec("INSERT INTO retries VALUES(?,?,?,0)", a.ID, retryProvider, time.Now().Add(2*time.Minute).Unix()); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
func (s *store) remove(id int64) error {
	if id <= 0 {
		return errors.New("无效活动")
	}
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM pictures WHERE id IN (SELECT id FROM samples WHERE card=?)", "DELETE FROM samples WHERE card=?", "DELETE FROM cards WHERE id=?"} {
		if _, e = tx.Exec(q, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *store) edit(id int64, title, category, summary string) error {
	var b []byte
	if e := s.QueryRow("SELECT body FROM cards WHERE id=?", id).Scan(&b); e != nil {
		return e
	}
	var a Activity
	if e := json.Unmarshal(b, &a); e != nil {
		return e
	}
	a.Title = title
	a.Category = category
	a.Summary = summary
	b, e := json.Marshal(a)
	if e != nil {
		return e
	}
	_, e = s.Exec("UPDATE cards SET body=? WHERE id=?", b, id)
	return e
}
func (s *store) image(id int64) ([]byte, error) {
	var data []byte
	e := s.QueryRow("SELECT data FROM pictures WHERE id=?", id).Scan(&data)
	if e == nil && data == nil {
		b, idx, e := s.segment(id)
		if e != nil {
			return nil, e
		}
		return decodeFrame(context.Background(), b, idx)
	}
	return data, e
}
func (s *store) list(q string, args ...any) ([]string, error) {
	rows, e := s.Query(q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var v string
		if e = rows.Scan(&v); e != nil {
			return nil, e
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

func timeToUnix(v string) int64 {
	t, e := time.Parse(time.RFC3339, v)
	if e != nil {
		return 0
	}
	return t.Unix()
}
