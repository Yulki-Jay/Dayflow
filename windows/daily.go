package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"
)

type bullet struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type draft struct {
	HighlightsTitle string   `json:"highlightsTitle"`
	Highlights      []bullet `json:"highlights"`
	TasksTitle      string   `json:"tasksTitle"`
	Tasks           []bullet `json:"tasks"`
	BlockersTitle   string   `json:"blockersTitle"`
	Blockers        string   `json:"blockersBody"`
}
type Brief struct {
	Day, Source                            string
	Highlights, Tasks, Tracking, Decisions []string
	Blockers                               string
	Checked                                map[int]bool
}

func items(lines []string) []bullet {
	out := []bullet{}
	for _, line := range lines {
		if text := strings.TrimSpace(line); text != "" {
			out = append(out, bullet{uuid.NewString(), text})
		}
	}
	return out
}
func (b Brief) standup() draft {
	return draft{"昨日进展", items(b.Highlights), "今日计划", items(b.Tasks), "遇到的阻碍", b.Blockers}
}

func (a *App) Brief(day string) (Brief, error) {
	var b Brief
	var data []byte
	e := a.s.QueryRow("SELECT body FROM briefs WHERE day=?", day).Scan(&data)
	if errors.Is(e, sql.ErrNoRows) {
		return b, nil
	}
	if e != nil {
		return b, e
	}
	return b, json.Unmarshal(data, &b)
}
func (a *App) CheckTask(day string, index int, done bool) error {
	a.daily.Lock()
	defer a.daily.Unlock()
	b, e := a.Brief(day)
	if e != nil {
		return e
	}
	if index < 0 || index >= len(b.Tasks) {
		return errors.New("任务不存在")
	}
	if b.Checked == nil {
		b.Checked = map[int]bool{}
	}
	b.Checked[index] = done
	data, e := json.Marshal(b)
	if e != nil {
		return e
	}
	_, e = a.s.Exec("UPDATE briefs SET body=? WHERE day=?", data, day)
	return e
}

func (a *App) GenerateBrief(day string) (Brief, error) { return a.generateBrief(day, false) }
func (a *App) generateBrief(day string, auto bool) (Brief, error) {
	var b Brief
	if !a.daily.TryLock() {
		return b, errors.New("简报生成中")
	}
	defer a.daily.Unlock()
	d, e := time.Parse(time.DateOnly, day)
	if e != nil {
		return b, e
	}
	c := a.current()
	if auto {
		if !c.AutoDaily {
			return b, nil
		}
		var exists int
		e = a.s.QueryRow("SELECT EXISTS(SELECT 1 FROM notes WHERE day=?) OR EXISTS(SELECT 1 FROM briefs WHERE day=?)", day, day).Scan(&exists)
		if e != nil || exists != 0 {
			return b, e
		}
	}
	var evidence strings.Builder
	for i := 1; i <= 3; i++ {
		candidate := d.AddDate(0, 0, -i).Format(time.DateOnly)
		snap, e := a.s.local(c.Config, candidate)
		if e != nil {
			return b, e
		}
		var seconds int64
		var entries []Activity
		for _, v := range snap.Activities {
			if v.Category == "Idle" || v.Category == c.Categories[len(c.Categories)-1].Name {
				continue
			}
			lo, hi := span(v)
			seconds += hi - lo
			entries = append(entries, v)
		}
		if len(entries) == 0 || auto && seconds < 180*60 {
			continue
		}
		b.Source = candidate
		for _, v := range entries {
			b.Highlights = append(b.Highlights, v.Title)
			fmt.Fprintf(&evidence, "%s %s %s\n", v.From, v.Title, v.Summary)
		}
		break
	}
	if b.Source == "" {
		if auto {
			return b, nil
		}
		return b, errors.New("过去三天没有本机活动")
	}
	if auto {
		r, e := a.s.Exec("INSERT INTO attempts VALUES(?,1) ON CONFLICT(day) DO UPDATE SET n=n+1 WHERE n<3", day)
		if e != nil {
			return b, e
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return Brief{}, nil
		}
	}
	if c.AI {
		prior, e := a.s.list("SELECT body FROM notes WHERE day<? ORDER BY day DESC LIMIT 3", day)
		if e != nil {
			return b, e
		}
		fmt.Fprintf(&evidence, "\nPast standups: %s", strings.Join(prior, "\n"))
		if evidence.Len() > 150000 {
			return b, errors.New("简报上下文过长")
		}
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
		defer cancel()
		out, e := (model{c.Config, c.Key}).complete(ctx, "Write a morning brief from the journal and prior standups. Return JSON only with string arrays highlights, tasks, decisions, tracking and a string blockers. Tasks are suggested next steps. Never invent progress, decisions, or blockers. Leave unknowns empty.", "Today: "+day+"\nSource: "+b.Source+"\n"+evidence.String(), nil)
		if e != nil {
			return b, e
		}
		var generated Brief
		lo, hi := strings.Index(out, "{"), strings.LastIndex(out, "}")
		if lo < 0 || hi <= lo || json.Unmarshal([]byte(out[lo:hi+1]), &generated) != nil || len(generated.Highlights) == 0 {
			return b, errors.New("无法解析简报")
		}
		generated.Source = b.Source
		b = generated
	}
	b.Day = day
	b.Checked = map[int]bool{}
	data, e := json.Marshal(b)
	if e != nil {
		return b, e
	}
	payload, e := json.Marshal(b.standup())
	if e != nil {
		return b, e
	}
	now := iso(time.Now())
	note, e := json.Marshal(Standup{day, string(payload), now, now})
	if e != nil {
		return b, e
	}
	tx, e := a.s.Begin()
	if e != nil {
		return b, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO briefs VALUES(?,?)", day, data); e != nil {
		return b, e
	}
	if auto {
		// A user may have edited their standup during a slow generation.
		if _, e = tx.Exec("INSERT OR IGNORE INTO notes VALUES(?,?)", day, note); e != nil {
			return b, e
		}
		if _, e = tx.Exec("INSERT OR IGNORE INTO days VALUES(?)", day); e != nil {
			return b, e
		}
	}
	return b, tx.Commit()
}
func (a *App) scheduleDaily(now time.Time) {
	if now.Hour() < 4 {
		return
	}
	day := dayOf(now)
	b, e := a.generateBrief(day, true)
	a.mu.Lock()
	a.status.DailyError = ""
	if e != nil {
		a.status.DailyError = e.Error()
	}
	a.mu.Unlock()
	if e == nil && b.Day != "" && a.os.alert != nil {
		a.os.alert("今日简报已生成，可在日报页查看。")
	}
}
