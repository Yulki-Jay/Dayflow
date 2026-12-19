package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
)

func (a *App) Icons() (map[string]string, error) {
	rows, e := a.s.Query("SELECT name,data FROM icons ORDER BY rowid DESC LIMIT 512")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name string
		var b []byte
		if e = rows.Scan(&name, &b); e != nil {
			return nil, e
		}
		out[name] = base64.StdEncoding.EncodeToString(b)
	}
	return out, rows.Err()
}
func (a *App) CancelAnalysis() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelAnalysis != nil {
		a.cancelAnalysis()
	}
}
func (a *App) Reprocess(day string) (string, error) {
	if !validDay(day) {
		return "", errors.New("日期无效")
	}
	if !a.analyzing.TryLock() {
		return "", errors.New("分析正在运行")
	}
	defer a.analyzing.Unlock()
	ids, e := a.s.list("SELECT id FROM cards WHERE day=? ORDER BY id", day)
	if e != nil {
		return "", e
	}
	if len(ids) == 0 {
		return "", errors.New("当天无本机活动")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	c := a.cfg
	a.status.Analyzing = true
	a.cancelAnalysis = cancel
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.cancelAnalysis = nil
		a.status.Analyzing = false
		a.status.Reprocess = ""
		a.mu.Unlock()
	}()
	if !c.AI {
		return "", errors.New("请先启用模型")
	}
	ok := 0
	var last error
	for i, key := range ids {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		a.mu.Lock()
		a.status.Reprocess = fmt.Sprintf("重新分析 %d/%d", i+1, len(ids))
		a.mu.Unlock()
		id, e := strconv.ParseInt(key, 10, 64)
		if e != nil {
			return "", e
		}
		if e = a.s.retry(ctx, model{c.Config, c.Key}, id); e != nil {
			last = e
		} else {
			ok++
		}
	}
	result := fmt.Sprintf("成功 %d/%d", ok, len(ids))
	if last != nil {
		return "", fmt.Errorf("%s，未更新的卡片保持原样。%w", result, last)
	}
	return result, nil
}
