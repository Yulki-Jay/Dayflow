package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
	"time"
)

type store struct {
	*sql.DB
	device string
}

func openStore(path string) (*store, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	s := &store{DB: db}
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
		_, e = db.Exec("INSERT OR IGNORE INTO prefs VALUES('device',?)", uuid.NewString())
	}
	if e == nil {
		e = db.QueryRow("SELECT value FROM prefs WHERE key='device'").Scan(&s.device)
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return s, nil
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
