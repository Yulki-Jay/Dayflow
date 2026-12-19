package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Flow consumes only the normal recording pipeline's privacy-filtered samples.
// No separate polling or screenshot permission is implied by starting a clock.
type Goal struct {
	Text string
	Done bool
}
type FlowEvent struct {
	At            int64
	State, Detail string
}
type Session struct {
	ID, Style                                                       string
	Start, Until, End, Paused, Rest, LastAlert, OffSince, BackSince int64
	Attempts, Failures                                              int
	Watch                                                           bool
	Goals                                                           []Goal
	Events                                                          []FlowEvent
}
type flowControl struct {
	active *Session
	cancel context.CancelFunc
	serial uint64
	next   int64
}

func (a *App) stopWatcher() {
	a.flow.serial++
	if a.flow.cancel != nil {
		a.flow.cancel()
		a.flow.cancel = nil
	}
}
func (a *App) storeSession(f Session) error {
	b, e := json.Marshal(f)
	if e != nil {
		return e
	}
	_, e = a.s.Exec("INSERT OR REPLACE INTO flow(id,started,ended,body) VALUES(?,?,?,?)", f.ID, f.Start, f.End, b)
	if e != nil {
		return e
	}
	a.status.FlowRev++
	if f.End != 0 {
		a.flow.active = nil
		a.status.Focus = ""
		a.status.Until = 0
		a.status.Rest = 0
	} else {
		a.flow.active = &f
		a.status.Focus = f.Goals[0].Text
		a.status.Until = f.Until
		a.status.Rest = f.Rest
	}
	return nil
}
func (a *App) recoverFlow(now time.Time) error {
	var b []byte
	e := a.s.QueryRow("SELECT body FROM flow WHERE ended=0 ORDER BY started DESC LIMIT 1").Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var f Session
	if e = json.Unmarshal(b, &f); e != nil {
		return e
	}
	if len(f.Goals) == 0 {
		return errors.New("专注记录无效")
	}
	f.Watch = false
	if f.Paused == 0 && now.Unix() >= f.Until {
		f.End = f.Until
	} else if f.Paused == 0 {
		f.Paused = now.Unix()
		f.Rest = f.Until - f.Paused
		f.Events = append(f.Events, FlowEvent{f.Paused, "pause", "重启后已暂停，智能检查已关闭"})
	}
	return a.storeSession(f)
}
func (a *App) Sessions() ([]Session, error) {
	rows, e := a.s.list("SELECT body FROM flow ORDER BY started DESC,rowid DESC LIMIT 50")
	if e != nil {
		return nil, e
	}
	out := []Session{}
	for _, raw := range rows {
		var f Session
		if e = json.Unmarshal([]byte(raw), &f); e != nil {
			return nil, e
		}
		out = append(out, f)
	}
	return out, nil
}
func (a *App) StartFlow(text string, minutes int, style string, watch bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.flow.active != nil {
		return errors.New("请先结束本轮专注")
	}
	if minutes < 1 || minutes > 240 || len(text) > 4096 {
		return errors.New("请检查目标和时长")
	}
	if watch && (!a.cfg.AI || !a.cfg.Enabled) {
		return errors.New("智能检查需要开启记录和模型")
	}
	now := time.Now().Unix()
	f := Session{ID: uuid.NewString(), Start: now, Until: now + int64(minutes)*60, Style: style, Watch: watch, Events: []FlowEvent{}}
	for _, s := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(s); t != "" {
			f.Goals = append(f.Goals, Goal{Text: t})
		}
	}
	if len(f.Goals) == 0 {
		f.Goals = []Goal{{Text: "专注"}}
	}
	a.flow.next = now + 60
	return a.storeSession(f)
}
func (a *App) FlowAction(id, action string, index int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.flow.active == nil || a.flow.active.ID != id {
		return errors.New("专注会话已结束")
	}
	f := *a.flow.active
	now := time.Now().Unix()
	switch action {
	case "goal":
		if index < 0 || index >= len(f.Goals) {
			return errors.New("目标不存在")
		}
		f.Goals = append([]Goal{}, f.Goals...)
		f.Goals[index].Done = !f.Goals[index].Done
	case "pause":
		if f.Paused != 0 || f.Until <= now {
			return nil
		}
		f.Paused = now
		f.Rest = f.Until - now
		f.OffSince = 0
		f.Events = append(f.Events, FlowEvent{now, "pause", "暂停专注"})
	case "resume":
		if f.Paused == 0 {
			return nil
		}
		f.Until = now + f.Rest
		f.Paused = 0
		f.Rest = 0
		a.flow.next = now + 60
		f.Events = append(f.Events, FlowEvent{now, "resume", "继续专注"})
	case "watch":
		if !f.Watch && (!a.cfg.AI || !a.cfg.Enabled) {
			return errors.New("请先开启记录和模型")
		}
		f.Watch = !f.Watch
		f.Failures = 0
	case "end":
		f.End = now
	default:
		return errors.New("未知操作")
	}
	a.stopWatcher()
	return a.storeSession(f)
}
func (a *App) finishFlow(now int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if f := a.flow.active; f != nil && f.Paused == 0 && now >= f.Until {
		done := *f
		done.End = f.Until
		a.stopWatcher()
		if e := a.storeSession(done); e != nil {
			a.status.Analysis = e.Error()
			return false
		}
		return true
	}
	return false
}

type verdict struct {
	Status, Action, Message, Reason string
	Completed                       []int `json:"completed_goals"`
}

func (f *Session) apply(now int64, v verdict) string {
	off := v.Status == "off_task" || v.Status == "distracted"
	if !off && v.Status != "on_task" {
		return ""
	}
	f.Failures = 0
	for _, n := range v.Completed {
		if n > 0 && n <= len(f.Goals) {
			f.Goals[n-1].Done = true
		}
	}
	if !off {
		if f.BackSince == 0 {
			f.BackSince = now
		}
		if now-f.BackSince >= 60 {
			f.Attempts = 0
		}
		if f.OffSince > 0 {
			f.Events = append(f.Events, FlowEvent{now, "on_task", "回到目标"})
		}
		f.OffSince = 0
		return ""
	}
	f.BackSince = 0
	if f.OffSince == 0 {
		f.OffSince = now
		f.Events = append(f.Events, FlowEvent{now, "off_task", v.Reason})
	}
	cooldown := []int64{240, 300, 600}[min(2, f.Attempts)]
	if f.Style == "gentle" && now-f.OffSince < 60 {
		return ""
	}
	if v.Action != "nudge" || v.Message == "" || now-f.LastAlert < cooldown {
		return ""
	}
	f.Attempts++
	f.LastAlert = now
	f.Events = append(f.Events, FlowEvent{now, "nudge", v.Message})
	return v.Message
}

// Called with a.mu held. A revision disallows a delayed verdict after pause,
// provider changes, a user edit, or a new session.
func (a *App) observe(p sample, b []byte) {
	f := a.flow.active
	if f == nil || f.Paused != 0 || !f.Watch || !a.cfg.AI || !a.cfg.Enabled || a.flow.cancel != nil || p.At < a.flow.next || p.At >= f.Until {
		return
	}
	a.flow.next = p.At + 60
	if p.Idle >= 60 {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	a.flow.cancel = cancel
	serial := a.flow.serial
	m := model{a.cfg.Config, a.cfg.Key}
	evidence, _ := json.Marshal(map[string]any{"goals": f.Goals, "style": f.Style, "recent": f.Events[max(0, len(f.Events)-12):], "app": p.App, "title": p.Title, "seconds_left": f.Until - p.At})
	var frames [][]byte
	if a.cfg.Vision {
		frames = [][]byte{b}
	}
	go func() {
		defer cancel()
		out, e := m.complete(ctx, "Check progress against the user's focus goals. JSON only: {\"status\":\"on_task\" or \"off_task\",\"reason\":\"short observation\",\"action\":\"none\" or \"nudge\",\"message\":\"short reminder\",\"completed_goals\":[1]}. Use one-based indices only when completion is visible. If uncertain use on_task and no nudge.", string(evidence), frames)
		var v verdict
		if e == nil {
			e = json.Unmarshal([]byte(out), &v)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if serial != a.flow.serial {
			return
		}
		a.flow.cancel = nil
		updated := *a.flow.active
		msg := ""
		if e != nil || v.Status != "on_task" && v.Status != "off_task" && v.Status != "distracted" {
			updated.Failures++
			updated.Events = append(updated.Events, FlowEvent{p.At, "error", fmt.Sprintf("智能检查失败 %d/3", updated.Failures)})
			if updated.Failures >= 3 {
				updated.Watch = false
			}
		} else {
			msg = updated.apply(p.At, v)
		}
		if e = a.storeSession(updated); e != nil {
			a.status.Analysis = e.Error()
			return
		}
		if msg != "" {
			go a.os.alert(msg)
		}
	}()
}
