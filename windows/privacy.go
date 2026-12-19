package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Domain list adapted from JerryZLiu/Dayflow 343fe6b, SiteCategoryCatalog.swift (MIT).
//
//go:embed sites.json
var siteData []byte
var sites = func() map[string][]string {
	var m map[string][]string
	if e := json.Unmarshal(siteData, &m); e != nil {
		panic(e)
	}
	return m
}()

func (c Config) filterBrowser(app string) bool {
	return (len(c.BlockedSites) > 0 || c.Domains != "") && slices.Contains([]string{"chrome", "msedge", "firefox", "brave", "opera", "arc", "vivaldi", "zen", "chromium"}, strings.ToLower(app))
}
func domain(v string) string {
	s := strings.TrimSpace(strings.ToLower(v))
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, e := url.Parse(s)
	if e != nil {
		return ""
	}
	return strings.TrimSuffix(u.Hostname(), ".")
}
func (c Config) blocked(host string) bool {
	host = domain(host)
	if host == "" {
		return true
	}
	match := func(v string) bool { return host == v || strings.HasSuffix(host, "."+v) }
	for _, cat := range c.BlockedSites {
		for _, v := range sites[cat] {
			if match(v) {
				return true
			}
		}
	}
	for _, d := range strings.Split(c.Domains, ",") {
		if v := domain(d); v != "" && match(v) {
			return true
		}
	}
	return false
}

var sensitive = regexp.MustCompile(`(?i)(password|passphrase|secret|access[ _-]?token|api[ _-]?key|private key|bearer |密码|口令|验证码|身份证|银行卡|密钥|sk-[\w-]{10,}|gh[pousr]_[\w-]{12,}|[\w.+-]+@[\w.-]+\.[a-z]{2,}|(?:\d[ -]?){13,19}|[a-z]{2}\d{2}(?:[ ]?[a-z0-9]){11,30})`)

type textLine struct {
	Text                     string
	Left, Top, Right, Bottom int
}
type inspection struct {
	OK       bool
	HostName string
	Lines    []textLine
}

func (c Config) mask(frame []byte, title string, r inspection) ([]byte, string, error) {
	if !r.OK {
		return nil, "", errors.New("Windows 本地识别不可用，已丢弃该帧")
	}
	if !c.Shield {
		return frame, title, nil
	}
	redact := func(v string) bool { return sensitive.MatchString(v) || matches(c.MaskTerms, v, "") }
	if redact(title) {
		title = "已隐藏敏感标题"
	}
	var im *image.RGBA
	for _, line := range r.Lines {
		if !redact(line.Text) {
			continue
		}
		if im == nil {
			src, e := jpeg.Decode(bytes.NewReader(frame))
			if e != nil {
				return nil, "", e
			}
			im = image.NewRGBA(src.Bounds())
			draw.Draw(im, im.Bounds(), src, image.Point{}, draw.Src)
		}
		box := image.Rect(line.Left, line.Top, line.Right, line.Bottom).Intersect(im.Bounds())
		if box.Empty() {
			return nil, "", errors.New("遮挡区域异常，已丢弃画面")
		}
		draw.Draw(im, box.Inset(-12), image.NewUniform(color.RGBA{36, 35, 33, 255}), image.Point{}, draw.Src)
	}
	if im == nil {
		return frame, title, nil
	}
	b, e := scaledJPEG(im, im.Bounds().Dx())
	return b, title, e
}
