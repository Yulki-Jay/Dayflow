package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type Plan struct {
	FocusMinutes int      `json:"focus_minutes"`
	Limit        int      `json:"distraction_limit_minutes"`
	Focus        []string `json:"focus_categories"`
	Distract     []string `json:"distraction_categories"`
	Skip         bool     `json:"skipped"`
}
type Rating struct {
	Start, End int64
	Value      string
}
type Progress struct {
	Plan                                Plan
	Ratings                             []Rating
	Focus, Distraction, Total, Reviewed int64
	Confirmed, Prompt                   bool
}

func (a *App) SetPlan(day string, p Plan) error {
	if !validDay(day) || p.FocusMinutes < 1 || p.FocusMinutes > 1440 || p.Limit < 0 || p.Limit > 1440 || len(p.Focus) == 0 {
		return errors.New("请选择专注分类，有效目标为 1 至 1440 分钟")
	}
	for _, name := range p.Focus {
		if slices.Contains(p.Distract, name) {
			return errors.New("专注与分心分类不能重叠")
		}
	}
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	tx, e := a.s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO goals VALUES(?,?,?)", day, p.Skip, b); e != nil {
		return e
	}
	now := time.Now().Unix()
	if _, e = tx.Exec("INSERT OR REPLACE INTO day_goals(day,focus_target_minutes,distraction_limit_minutes,is_skipped,created_at,updated_at) VALUES(?,?,?,?,?,?)", day, p.FocusMinutes, p.Limit, p.Skip, now, now); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM day_goal_categories WHERE day=?", day); e != nil {
		return e
	}
	c := a.Settings()
	for order, name := range p.Focus {
		for _, cat := range c.Categories {
			if cat.Name == name {
				if _, e = tx.Exec("INSERT INTO day_goal_categories VALUES(?,?,?,?,?,?)", day, "focus", cat.ID, cat.Name, cat.Color, order); e != nil {
					return e
				}
			}
		}
	}
	for order, name := range p.Distract {
		for _, cat := range c.Categories {
			if cat.Name == name {
				if _, e = tx.Exec("INSERT INTO day_goal_categories VALUES(?,?,?,?,?,?)", day, "distraction", cat.ID, cat.Name, cat.Color, order); e != nil {
					return e
				}
			}
		}
	}
	return tx.Commit()
}
func (s *store) plan(c Config, day string) (Progress, error) {
	p := Progress{Plan: Plan{FocusMinutes: 240, Limit: 30, Focus: []string{c.Categories[0].Name}, Distract: []string{}}}
	for _, v := range c.Categories[1:] {
		if v.Name == "Distraction" || v.Name == "分心" {
			p.Plan.Distract = []string{v.Name}
		}
	}
	var b []byte
	var prior string
	e := s.QueryRow("SELECT day,body FROM goals WHERE day<=? ORDER BY day DESC LIMIT 1", day).Scan(&prior, &b)
	if e == nil {
		if e = json.Unmarshal(b, &p.Plan); e != nil {
			return p, e
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return p, e
	}
	p.Confirmed = prior == day && !p.Plan.Skip
	if prior != day && day == dayOf(time.Now()) {
		var n, skips int
		e = s.QueryRow("SELECT count(DISTINCT day),(SELECT coalesce(sum(skip),0) FROM (SELECT skip FROM goals WHERE day<? ORDER BY day DESC LIMIT 5)) FROM cards WHERE day<?", day, day).Scan(&n, &skips)
		if e != nil {
			return p, e
		}
		p.Prompt = n >= 3 && skips < 5
	}
	return p, nil
}
func span(v Activity) (int64, int64) {
	start, _ := time.Parse(time.RFC3339, v.Start)
	end, _ := time.Parse(time.RFC3339, v.End)
	return start.Unix(), end.Unix()
}
func (a *App) Progress(day string) (Progress, error) {
	if !validDay(day) {
		return Progress{}, errors.New("日期无效")
	}
	p, e := a.s.plan(a.Settings(), day)
	if e != nil {
		return p, e
	}
	rows, e := a.s.Query("SELECT start,end,rating FROM ratings WHERE day=? ORDER BY start", day)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var r Rating
		if e = rows.Scan(&r.Start, &r.End, &r.Value); e != nil {
			return p, e
		}
		p.Ratings = append(p.Ratings, r)
	}
	if e = rows.Err(); e != nil {
		return p, e
	}
	snap, e := a.s.local(a.Settings(), day)
	if e != nil {
		return p, e
	}
	for _, v := range snap.Activities {
		start, end := span(v)
		if end <= start {
			continue
		}
		left := end - start
		p.Total += left
		for _, r := range p.Ratings {
			n := max(int64(0), min(r.End, end)-max(r.Start, start))
			left -= n
			p.Reviewed += n
			if r.Value == "focused" {
				p.Focus += n
			} else if r.Value == "distracted" {
				p.Distraction += n
			}
		}
		if slices.Contains(p.Plan.Focus, v.Category) {
			p.Focus += left
		}
		if slices.Contains(p.Plan.Distract, v.Category) {
			p.Distraction += left
		}
	}
	return p, nil
}

// Half-open time intervals follow StorageManager+TimelineReview.swift.
// A partial correction preserves both sides of an existing rating.
func (a *App) Rate(id, start, end int64, value string) error {
	if !slices.Contains([]string{"focused", "neutral", "distracted", ""}, value) {
		return errors.New("无效评分")
	}
	tx, e := a.s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var b []byte
	var v Activity
	if e = tx.QueryRow("SELECT body FROM cards WHERE id=?", id).Scan(&b); e != nil {
		return e
	}
	if e = json.Unmarshal(b, &v); e != nil {
		return e
	}
	low, high := span(v)
	if start < low || end > high || start >= end {
		return errors.New("区间超出当前卡片")
	}
	rows, e := tx.Query("SELECT start,end,rating FROM ratings WHERE day=? AND start<? AND end>?", v.Day, end, start)
	if e != nil {
		return e
	}
	defer rows.Close()
	var parts []Rating
	for rows.Next() {
		var r Rating
		if e = rows.Scan(&r.Start, &r.End, &r.Value); e != nil {
			return e
		}
		if r.Start < start {
			parts = append(parts, Rating{r.Start, start, r.Value})
		}
		if r.End > end {
			parts = append(parts, Rating{end, r.End, r.Value})
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM ratings WHERE day=? AND start<? AND end>?", v.Day, end, start); e != nil {
		return e
	}
	if value != "" {
		parts = append(parts, Rating{start, end, value})
	}
	for _, r := range parts {
		if _, e = tx.Exec("INSERT INTO ratings VALUES(?,?,?,?)", v.Day, r.Start, r.End, r.Value); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT OR REPLACE INTO timeline_review_ratings(start_ts,end_ts,rating) VALUES(?,?,?)", r.Start, r.End, r.Value); e != nil {
			return e
		}
	}
	return tx.Commit()
}
