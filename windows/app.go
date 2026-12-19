package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type secrets struct{ Key, Password string }
type settings struct {
	Config
	secrets
}
type platform struct {
	protect func([]byte, bool) ([]byte, error)
	startup func(bool) error
	capture func(Config) (sample, []byte, error)
	alert   func(string)
}
type App struct {
	daily                      sync.Mutex
	encoding                   sync.Mutex
	configRev                  uint64
	flow                       flowControl
	ctx                        context.Context
	s                          *store
	os                         platform
	mu                         sync.RWMutex
	cfg                        settings
	status                     Status
	analyzing, syncing, chat   sync.Mutex
	cancelSync, cancelAnalysis context.CancelFunc
}
type Status struct {
	DailyError                                                string
	Video                                                     string
	ToolRev                                                   int64
	LastTool, PipeError                                       string
	FlowRev, Rest                                             int64
	Recording, Syncing, Analyzing, HasKey, HasPassword        bool
	Pending, Bytes                                            int64
	Today, Device, LastCapture, Analysis, DAV, Capture, Focus string
	Until, ResumeAt                                           int64
}

func newApp(ctx context.Context, s *store, p platform) (*App, error) {
	a := &App{ctx: ctx, s: s, os: p, cfg: settings{Config: defaults()}}
	var b []byte
	e := s.QueryRow("SELECT value FROM prefs WHERE key='settings'").Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return a, nil
	}
	if e != nil {
		return nil, e
	}
	plain, e := p.protect(b, false)
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(plain, &a.cfg); e != nil {
		return nil, e
	}
	if e = a.cfg.validate(); e != nil {
		return nil, e
	}
	return a, a.recoverFlow(time.Now())
}
func (a *App) current() settings { a.mu.RLock(); defer a.mu.RUnlock(); return a.cfg }
func (a *App) Settings() Config  { return a.current().Config }
func (a *App) Status() (Status, error) {
	a.mu.RLock()
	st := a.status
	st.Recording = a.cfg.Enabled
	st.HasKey = a.cfg.Key != ""
	st.HasPassword = a.cfg.Password != ""
	a.mu.RUnlock()
	st.Today = dayOf(time.Now())
	st.Device = a.s.device
	e := a.s.QueryRow("SELECT (SELECT COUNT(*) FROM samples WHERE card=0),COALESCE(SUM(size),0) FROM pictures").Scan(&st.Pending, &st.Bytes)
	return st, e
}
func (a *App) persist(v settings) error {
	if e := v.validate(); e != nil {
		return e
	}
	plain, e := json.Marshal(v)
	if e != nil {
		return e
	}
	b, e := a.os.protect(plain, true)
	if e != nil {
		return e
	}
	if v.Startup != a.cfg.Startup {
		if e = a.os.startup(v.Startup); e != nil {
			return e
		}
	}
	if _, e = a.s.Exec("INSERT OR REPLACE INTO prefs VALUES('settings',?)", b); e != nil {
		if v.Startup != a.cfg.Startup {
			a.os.startup(a.cfg.Startup)
		}
		return e
	}
	a.stopWatcher()
	a.configRev++
	a.cfg = v
	return nil
}
func (a *App) Save(c Config, key, password string, clearKey, clearPassword bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Never forward a saved credential to a different endpoint.
	if key == "" && !clearKey && c.Endpoint == a.cfg.Endpoint && c.Provider == a.cfg.Provider {
		key = a.cfg.Key
	}
	if password == "" && !clearPassword && c.Server == a.cfg.Server && c.User == a.cfg.User {
		password = a.cfg.Password
	}
	if c.AutoSync && (password == "" || c.User == "") {
		return errors.New("自动同步需要用户名和密码")
	}
	if a.cfg.Onboarded {
		c.Enabled = a.cfg.Enabled
	}
	c.Onboarded = true
	if e := a.persist(settings{c, secrets{key, password}}); e != nil {
		return e
	}
	if a.cancelAnalysis != nil {
		a.cancelAnalysis()
	}
	if a.cancelSync != nil {
		a.cancelSync()
	}
	return nil
}
func (a *App) Record(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.cfg.Onboarded {
		return errors.New("请先完成首次设置")
	}
	c := a.cfg
	c.Enabled = on
	if e := a.persist(c); e != nil {
		return e
	}
	a.status.ResumeAt = 0
	return nil
}

// A timed pause persists as "off". Only the running process can resume it.
func (a *App) pauseUntil(deadline time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.cfg.Enabled {
		return errors.New("当前未在记录")
	}
	v := a.cfg
	v.Enabled = false
	if e := a.persist(v); e != nil {
		return e
	}
	a.status.ResumeAt = deadline.Unix()
	return nil
}

func (a *App) resumeIfDue(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.ResumeAt == 0 || a.status.ResumeAt > now.Unix() {
		return
	}
	a.status.ResumeAt = 0
	v := a.cfg
	v.Enabled = true
	if e := a.persist(v); e != nil {
		a.status.Capture = e.Error()
	}
}
func (a *App) Analyze(id int64) (err error) {
	if !a.analyzing.TryLock() {
		return errors.New("正在分析，请稍后再试")
	}
	defer a.analyzing.Unlock()
	a.mu.Lock()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.cancelAnalysis = cancel
	a.status.Analyzing = true
	c := a.cfg
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancelAnalysis = nil
		a.status.Analyzing = false
		if err != nil {
			a.status.Analysis = err.Error()
		} else if id >= 0 {
			a.status.Analysis = ""
		}
	}()
	m := model{c.Config, c.Key}
	if id > 0 {
		return a.s.retry(ctx, m, id)
	}
	if e := a.s.analyze(ctx, m, id == 0); e != nil {
		return e
	}
	if id < 0 {
		tried, e := a.s.catchUp(ctx, m, time.Now())
		if tried && e == nil {
			a.mu.Lock()
			a.status.Analysis = ""
			a.mu.Unlock()
		}
		return e
	}
	return nil
}
func (a *App) Sync() (err error) {
	if !a.syncing.TryLock() {
		return errors.New("正在同步")
	}
	defer a.syncing.Unlock()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.cancelSync = cancel
	a.status.Syncing = true
	c := a.cfg
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.status.Syncing = false
		a.cancelSync = nil
		if err == nil {
			a.status.DAV = "同步完成 · " + time.Now().Format("15:04")
		} else {
			a.status.DAV = err.Error()
		}
	}()
	return (dav{ctx, c.Config, c.Password, a.s}).run()
}
func (a *App) CancelSync() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelSync != nil {
		a.cancelSync()
	}
}
func (a *App) TestModel() (string, error) {
	c := a.current()
	return (model{c.Config, c.Key}).complete(a.ctx, "Reply briefly.", "Hello", nil)
}
func (a *App) Edit(id int64, title, category, summary string) error {
	return a.s.edit(id, title, category, summary)
}
func (a *App) Delete(id int64) error          { return a.s.remove(id) }
func (a *App) Note(day, payload string) error { return a.s.note(day, payload) }
func (a *App) Frames(id int64) ([]string, error) {
	return a.s.list("SELECT samples.id FROM samples JOIN pictures USING(id) WHERE card=? ORDER BY samples.id", id)
}
func (a *App) Image(owner, day, id string) (string, error) {
	var b []byte
	var e error
	if owner == "local" {
		var n int64
		if _, e = fmt.Sscan(id, &n); e == nil {
			b, e = a.s.image(n)
		}
	} else {
		c := a.current()
		b, e = (dav{a.ctx, c.Config, c.Password, a.s}).asset(owner, day, id)
	}
	if e != nil {
		return "", e
	}
	return base64.StdEncoding.EncodeToString(b), nil
}
func (a *App) ClearPeers() error {
	a.CancelSync()
	a.syncing.Lock()
	defer a.syncing.Unlock()
	_, e := a.s.Exec("DELETE FROM peers")
	return e
}
func (a *App) ClearImages() error {
	a.CancelSync()
	if _, e := a.s.Exec("DELETE FROM pictures"); e != nil {
		return e
	}
	return a.s.prune(a.Settings(), time.Now())
}

type Journal struct {
	Owner, Day string
	Data       Snapshot
}

func (a *App) Range(from, to string) ([]Journal, error) {
	start, e := time.Parse(time.DateOnly, from)
	end, e2 := time.Parse(time.DateOnly, to)
	if e != nil || e2 != nil || end.Before(start) || end.Sub(start) > 366*24*time.Hour {
		return nil, errors.New("请选择一年以内的日期范围")
	}
	c := a.Settings()
	days, e := a.s.list("SELECT day FROM days WHERE day BETWEEN ? AND ? ORDER BY day", from, to)
	if e != nil {
		return nil, e
	}
	result := []Journal{}
	for _, day := range days {
		snap, e := a.s.local(c, day)
		if e != nil {
			return nil, e
		}
		result = append(result, Journal{"local", day, snap})
	}
	rows, e := a.s.Query("SELECT owner,day,body FROM peers WHERE scope=? AND day BETWEEN ? AND ? ORDER BY day,owner", c.scope(), from, to)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var j Journal
		var b []byte
		if e = rows.Scan(&j.Owner, &j.Day, &b); e != nil {
			return nil, e
		}
		if j.Data, e = parseSnapshot(b, j.Day); e != nil {
			return nil, e
		}
		result = append(result, j)
	}
	return result, rows.Err()
}

func (a *App) History() ([]string, error) {
	return a.s.list("SELECT message FROM (SELECT id,message FROM chat ORDER BY id DESC LIMIT 80) ORDER BY id")
}
func (a *App) ClearChat() error {
	a.chat.Lock()
	defer a.chat.Unlock()
	_, e := a.s.Exec("DELETE FROM chat")
	return e
}
func (a *App) Ask(from, to, question string, save bool) (string, error) {
	if !a.chat.TryLock() {
		return "", errors.New("请等待上一条回答")
	}
	defer a.chat.Unlock()
	days, e := a.Range(from, to)
	if e != nil {
		return "", e
	}
	var text strings.Builder
	for _, d := range days {
		for _, v := range d.Data.Activities {
			fmt.Fprintf(&text, "%s %s %s-%s [%s] %s %s %s\n", d.Day, d.Owner, v.From, v.To, v.Category, v.Sites.Primary, v.Title, v.Summary)
		}
	}
	if text.Len() == 0 {
		return "", errors.New("所选日期暂无活动")
	}
	if text.Len() > 120000 {
		return "", errors.New("记录较多，请缩短日期范围")
	}
	c := a.current()
	answer := text.String()
	if c.AI {
		history := ""
		if save {
			items, e := a.History()
			if e != nil {
				return "", e
			}
			history = strings.Join(items[max(0, len(items)-6):], "\n")
		}
		answer, e = (model{c.Config, c.Key}).complete(a.ctx, "Answer from the journal only. Cite dates and times when relevant. Distinguish plans from recorded facts.", "Journal:\n"+text.String()+"\nRecent conversation:\n"+history+"\nRequest: "+question, nil)
		if e != nil {
			return "", e
		}
	} else {
		var matches []string
		for _, line := range strings.Split(answer, "\n") {
			if strings.Contains(strings.ToLower(line), strings.ToLower(question)) {
				matches = append(matches, line)
			}
		}
		answer = strings.Join(matches, "\n")
		if answer == "" {
			answer = "未找到匹配记录。离线模式支持关键词检索，问答需要在设置中启用模型。"
		}
	}
	if save {
		_, e = a.s.Exec("INSERT INTO chat(role,message) VALUES('user',?),('assistant',?)", question, answer)
	}
	return answer, e
}
func (a *App) run() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var next, analysis, syncAt, prune, recap time.Time
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-tick.C:
			a.resumeIfDue(now)
			a.mu.RLock()
			c, rev := a.cfg.Config, a.configRev
			a.mu.RUnlock()
			if a.finishFlow(now.Unix()) {
				go a.os.alert("本轮专注已结束，休息一下吧。")
			}
			if c.AutoDaily && now.After(recap) {
				recap = now.Add(5 * time.Minute)
				go a.scheduleDaily(now)
			}
			if now.After(analysis) {
				analysis = now.Add(time.Minute)
				go a.Analyze(-1)
				if c.HEVC {
					go a.compressNext()
				}
			}
			if c.AutoSync && now.After(syncAt) {
				syncAt = now.Add(15 * time.Minute)
				go a.Sync()
			}
			if now.After(prune) {
				prune = now.Add(2 * time.Minute)
				if e := a.s.prune(c, now); e != nil {
					a.mu.Lock()
					a.status.Capture = e.Error()
					a.mu.Unlock()
				}
			}
			if !c.Enabled || !c.Onboarded || now.Before(next) {
				continue
			}
			next = now.Add(time.Duration(c.Interval) * time.Second)
			p, b, e := a.os.capture(c)
			a.mu.Lock()
			if e == nil && rev == a.configRev && a.cfg.Enabled && p.App != "" && !a.cfg.excluded(p.App, p.Title) {
				e = a.s.add(p, b)
				if e == nil {
					a.observe(p, b)
					a.status.LastCapture = now.Format("15:04:05")
				}
			}
			if e != nil {
				a.status.Capture = e.Error()
			} else {
				a.status.Capture = ""
			}
			a.mu.Unlock()
		}
	}
}
