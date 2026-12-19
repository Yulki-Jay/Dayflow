package main

import (
	"context"
	"embed"
	"fmt"
	"github.com/energye/systray"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	web "github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed ui
var files embed.FS

//go:embed dayflow.ico
var icon []byte

type Desktop struct {
	app      *App
	ctx      context.Context
	quitting atomic.Bool
}

func (d *Desktop) OpenData() error {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Dayflow")
	return exec.Command("explorer.exe", dir).Start()
}
func (d *Desktop) Quit()                  { d.quitting.Store(true); wr.Quit(d.ctx) }
func (d *Desktop) show()                  { wr.WindowUnminimise(d.ctx); wr.WindowShow(d.ctx) }
func (d *Desktop) Copy(text string) error { return wr.ClipboardSetText(d.ctx, text) }
func (d *Desktop) Timelapse(id int64) error {
	target, e := wr.SaveFileDialog(d.ctx, wr.SaveDialogOptions{Title: "导出延时视频", DefaultFilename: fmt.Sprintf("Dayflow-%d.mp4", id), Filters: []wr.FileFilter{{DisplayName: "MP4", Pattern: "*.mp4"}}})
	if e != nil || target == "" {
		return e
	}
	if !strings.EqualFold(filepath.Ext(target), ".mp4") {
		target += ".mp4"
	}
	return d.app.timelapse(id, target)
}
func (d *Desktop) Export(from, to string) error {
	list, e := d.app.Range(from, to)
	if e != nil {
		return e
	}
	slices.SortStableFunc(list, func(a, b Journal) int { return strings.Compare(a.Day, b.Day) })
	var md strings.Builder
	fmt.Fprintf(&md, "# Dayflow · %s — %s\n", from, to)
	for _, j := range list {
		fmt.Fprintf(&md, "\n## %s · %s\n", j.Day, j.Owner)
		for _, v := range j.Data.Activities {
			fmt.Fprintf(&md, "\n### %s – %s · %s\n\n%s · %s\n\n%s\n\n%s\n", v.From, v.To, v.Title, v.Category, v.Sites.Primary, v.Summary, v.Detail)
		}
	}
	target, e := wr.SaveFileDialog(d.ctx, wr.SaveDialogOptions{Title: "导出 Markdown", DefaultFilename: "Dayflow-" + from + ".md", Filters: []wr.FileFilter{{DisplayName: "Markdown", Pattern: "*.md"}}})
	if e != nil || target == "" {
		return e
	}
	if !strings.EqualFold(filepath.Ext(target), ".md") {
		target += ".md"
	}
	return os.WriteFile(target, []byte(md.String()), 0600)
}
func (d *Desktop) tray() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip("Dayflow")
		systray.SetOnClick(func(systray.IMenu) { d.show() })
		systray.SetOnRClick(func(m systray.IMenu) { m.ShowMenu() })
		systray.CreateMenu()
		systray.AddMenuItem("打开 Dayflow", "").Click(d.show)
		toggle := systray.AddMenuItem("开始记录", "")
		toggle.Click(func() {
			if e := d.app.Record(!d.app.Settings().Enabled); e != nil {
				alert(e.Error())
				d.show()
			}
		})
		for _, n := range []int{5, 15, 30, 60} {
			systray.AddMenuItem(fmt.Sprintf("暂停 %d 分钟", n), "").Click(func() {
				if e := d.app.pauseUntil(time.Now().Add(time.Duration(n) * time.Minute)); e != nil {
					alert(e.Error())
				}
			})
		}
		systray.AddMenuItem("立即分析", "").Click(func() {
			go func() {
				if e := d.app.Analyze(0); e != nil {
					alert(e.Error())
				}
			}()
		})
		systray.AddSeparator()
		systray.AddMenuItem("退出", "").Click(d.Quit)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var previous string
		for {
			d.app.mu.RLock()
			on, resume := d.app.cfg.Enabled, d.app.status.ResumeAt
			d.app.mu.RUnlock()
			label, action := "已暂停", "开始记录"
			if on {
				label, action = "正在记录", "暂停记录"
			} else if resume > 0 {
				label = "暂停至 " + time.Unix(resume, 0).Format("15:04")
				action = "立即恢复记录"
			}
			if label != previous {
				systray.SetTooltip("Dayflow · " + label)
				toggle.SetTitle(action)
				previous = label
			}
			select {
			case <-d.app.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}, func() {})
}
func launch() error {
	configureNotifications()
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Dayflow")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	s, e := openStore(filepath.Join(dir, "dayflow.db"))
	if e != nil {
		return e
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, e := newApp(ctx, s, platform{protect, startup, capture, alert})
	if e != nil {
		return e
	}
	assets, e := fs.Sub(files, "ui")
	if e != nil {
		return e
	}
	d := &Desktop{app: a}
	ready := make(chan struct{})
	return wails.Run(&options.App{
		Title: "Dayflow", Width: 1240, Height: 820, MinWidth: 850, MinHeight: 580,
		StartHidden:        slices.Contains(os.Args, "--tray") && a.Settings().Onboarded,
		Windows:            &web.Options{WebviewUserDataPath: filepath.Join(dir, "WebView2"), Theme: web.Light, DLLSearchPaths: web.DLLSearchSystem32},
		AssetServer:        &assetserver.Options{Assets: assets},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "da51c265-23ac-4ef0-9190-4bc20a355211", OnSecondInstanceLaunch: func(options.SecondInstanceData) { <-ready; d.show() }},
		Bind:               []interface{}{a, d},
		OnStartup: func(ui context.Context) {
			d.ctx = ui
			close(ready)
			go d.tray()
			go a.run()
			go func() {
				if e := a.agentPipe(); e != nil {
					a.mu.Lock()
					a.status.PipeError = e.Error()
					a.mu.Unlock()
				}
			}()
		},
		OnBeforeClose: func(ui context.Context) bool {
			if d.quitting.Load() {
				return false
			}
			wr.WindowHide(ui)
			return true
		},
		OnShutdown: func(context.Context) { cancel(); systray.Quit() },
	})
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "mcp" {
		if e := relay(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	if e := launch(); e != nil {
		alert(e.Error())
	}
}
