package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"net/url"
	"strings"
	"time"
)

const version = "0.1.0"

func dayOf(t time.Time) string {
	if t.Hour() < 4 {
		t = t.AddDate(0, 0, -1)
	}
	return t.Format(time.DateOnly)
}
func validDay(day string) bool { _, e := time.Parse(time.DateOnly, day); return e == nil }
func iso(t time.Time) string   { return t.UTC().Format(time.RFC3339) }

type Category struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"colorHex"`
	Description string `json:"description"`
	Order       int    `json:"order"`
	System      bool   `json:"isSystem"`
	Idle        bool   `json:"isIdle"`
}
type Sites struct {
	Primary   string `json:"primary"`
	Secondary string `json:"secondary,omitempty"`
}
type Distraction struct {
	ID      string `json:"id"`
	Start   string `json:"startTime"`
	End     string `json:"endTime"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}
type TimelineMetadata struct {
	Distractions      []Distraction `json:"distractions,omitempty"`
	AppSites          Sites         `json:"appSites,omitempty"`
	IsBackupGenerated bool          `json:"isBackupGenerated,omitempty"`
}
type Activity struct {
	ID           int64         `json:"id"`
	Start        string        `json:"startAt"`
	End          string        `json:"endAt"`
	Day          string        `json:"day"`
	From         string        `json:"startTime"`
	To           string        `json:"endTime"`
	Category     string        `json:"category"`
	Sub          string        `json:"subcategory"`
	Title        string        `json:"title"`
	Summary      string        `json:"summary"`
	Detail       string        `json:"detailedSummary"`
	Sites        Sites         `json:"appSites"`
	Distractions []Distraction `json:"distractions,omitempty"`
}
type Standup struct {
	Day     string `json:"day"`
	Payload string `json:"payload"`
	Created string `json:"createdAt,omitempty"`
	Updated string `json:"updatedAt,omitempty"`
}
type Source struct {
	App     string `json:"app"`
	Version string `json:"appVersion"`
	Zone    string `json:"timeZone"`
	Device  string `json:"deviceID,omitempty"`
}
type Snapshot struct {
	Schema     int        `json:"schemaVersion"`
	Generated  string     `json:"generatedAt"`
	Source     Source     `json:"source"`
	Categories []Category `json:"categories"`
	Activities []Activity `json:"activities"`
	Standups   []Standup  `json:"standups"`
	Media      *Manifest  `json:"media,omitempty"`
}
type Manifest struct {
	Version    int         `json:"version"`
	Assets     []Asset     `json:"assets"`
	Frames     []Frame     `json:"frames"`
	Thumbnails []Thumbnail `json:"thumbnails"`
}
type Asset struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Mime string `json:"mimeType"`
	Size int    `json:"byteCount"`
}
type Frame struct {
	ID    int64  `json:"id"`
	At    string `json:"capturedAt"`
	Asset string `json:"assetID"`
	Index *int   `json:"frameIndex,omitempty"`
}
type Thumbnail struct {
	Activity int64  `json:"activityID"`
	Asset    string `json:"assetID"`
}

func parseSnapshot(b []byte, day string) (s Snapshot, err error) {
	if err = json.Unmarshal(b, &s); err != nil {
		return
	}
	if s.Schema != 1 || s.Activities == nil || s.Standups == nil || s.Categories == nil || (s.Media != nil && s.Media.Version != 1) {
		return s, errors.New("快照不完整或版本不受支持")
	}
	ids := map[int64]bool{}
	for _, a := range s.Activities {
		start, e := time.Parse(time.RFC3339, a.Start)
		end, e2 := time.Parse(time.RFC3339, a.End)
		if a.Day != day || e != nil || e2 != nil || end.Before(start) || ids[a.ID] {
			return s, errors.New("无效或重复的活动")
		}
		ids[a.ID] = true
	}
	for _, st := range s.Standups {
		if st.Day != day || !json.Valid([]byte(st.Payload)) {
			return s, errors.New("站会数据无效")
		}
	}
	return
}

type Config struct {
	Theme                                                                    string
	ShowIcons, GoalPrompts                                                   bool
	AutoDaily                                                                bool
	HEVC                                                                     bool
	Shield, PrivateWindows                                                   bool
	Height                                                                   int
	Domains, MaskTerms                                                       string
	BlockedSites                                                             []string
	Provider, CardPrompt                                                     string
	Agents, AgentEdits                                                       bool
	Rules                                                                    map[string]string
	Enabled, Onboarded, Startup, AI, Vision, AutoSync, Media                 bool
	Interval, Retention, LimitMB                                             int
	Endpoint, Model, Language, Exclude, Server, Folder, Filename, User, Zone string
	Categories                                                               []Category
}

func defaults() Config {
	c := Config{Theme: "auto", ShowIcons: true, GoalPrompts: true, Height: 1080, PrivateWindows: true, Provider: "compatible", Interval: 10, Retention: 7, LimitMB: 2048, Endpoint: "http://127.0.0.1:11434/v1", Model: "qwen2.5vl:7b", Language: "简体中文", Exclude: "1password,bitwarden,keepass,authy,dashlane,enpass,lastpass,nordpass,protonpass,trezor,yubico,密码管理", Folder: "Dayflow", Filename: "timeline.json", Zone: "UTC"}
	for i, name := range []string{"Work", "Personal", "Distraction", "Idle"} {
		c.Categories = append(c.Categories, Category{ID: uuid.NewString(), Name: name, Color: []string{"#709CFF", "#52C3BD", "#FF856E", "#A0AEC0"}[i], Order: i, Idle: i == 3, System: i == 3})
	}
	c.Rules = map[string]string{
		c.Categories[1].ID: "Spotify,网易云音乐",
		c.Categories[2].ID: "TikTok,YouTube Shorts,抖音",
	}
	return c
}
func endpoint(raw string) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return nil, errors.New("请使用 HTTPS 或本机 HTTP 地址，凭据请单独填写")
	}
	return u, nil
}
func (c Config) validate() error {
	if c.Height != 1080 && c.Height != 720 {
		return errors.New("录制高度应为 720 或 1080")
	}
	if c.Interval < 1 || c.Interval > 60 || c.Retention < 1 || c.Retention > 365 || c.LimitMB < 64 || c.LimitMB > 102400 {
		return errors.New("请检查采样间隔、保留天数和容量")
	}
	if _, e := endpoint(c.Endpoint); e != nil {
		return e
	}
	if c.AI && strings.TrimSpace(c.Model) == "" {
		return errors.New("请填写模型名称")
	}
	if c.Server != "" || c.AutoSync {
		if _, e := endpoint(c.Server); e != nil {
			return e
		}
	}
	if strings.ContainsAny(c.Folder+c.Filename, "\\%?#:") || strings.Contains(c.Folder, "..") || strings.Contains(c.Filename, "/") || !strings.HasSuffix(c.Filename, ".json") {
		return errors.New("WebDAV 文件夹或文件名无效")
	}
	if len(c.Categories) < 2 || !c.Categories[len(c.Categories)-1].Idle || c.Categories[0].Idle {
		return errors.New("需要活动和空闲分类")
	}
	names := map[string]bool{}
	for i, v := range c.Categories {
		key := strings.ToLower(strings.TrimSpace(v.Name))
		if uuid.Validate(v.ID) != nil || key == "" || names[key] {
			return fmt.Errorf("分类 %d 名称为空、重复或 ID 无效", i+1)
		}
		names[key] = true
	}
	return nil
}
func (c Config) excluded(app, title string) bool {
	if app == "" || strings.EqualFold(app, "Dayflow") {
		return true
	}
	return (c.PrivateWindows && matches("incognito,inprivate,private browsing,private window,无痕,隐私浏览,隐私窗口,隐身模式,in privaten fenster", app, title)) || matches(c.Exclude, app, title)
}

func matches(rule, app, title string) bool {
	haystack := strings.ToLower(app + " " + title)
	for _, word := range strings.Split(strings.ToLower(rule), ",") {
		if w := strings.TrimSpace(word); w != "" && strings.Contains(haystack, w) {
			return true
		}
	}
	return false
}
