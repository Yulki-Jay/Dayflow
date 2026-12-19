package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Thread struct{ ID, Title string }

func (a *App) Threads() ([]Thread, error) {
	rows, e := a.s.Query("SELECT id,title FROM conversations ORDER BY changed DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []Thread{}
	for rows.Next() {
		var t Thread
		if e = rows.Scan(&t.ID, &t.Title); e != nil {
			return nil, e
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
func (a *App) History() ([]string, error) { return a.Messages("default") }
func (a *App) Messages(id string) ([]string, error) {
	return a.s.list("SELECT message FROM (SELECT id,message FROM messages WHERE thread=? ORDER BY id DESC LIMIT 160) ORDER BY id", id)
}
func (a *App) RenameThread(id, title string) error {
	if strings.TrimSpace(title) == "" {
		return errors.New("请输入对话标题")
	}
	_, e := a.s.Exec("UPDATE conversations SET title=? WHERE id=?", title, id)
	return e
}
func (a *App) CancelQuestion() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelQuestion != nil {
		a.cancelQuestion()
	}
}
func (a *App) ClearChat() error { return a.DeleteThread("") }
func (a *App) DeleteThread(id string) error {
	a.chat.Lock()
	defer a.chat.Unlock()
	tx, e := a.s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM messages WHERE thread=? OR ?=''", id, id); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM conversations WHERE id=? OR ?=''", id, id); e != nil {
		return e
	}
	return tx.Commit()
}
func (a *App) Ask(from, to, question string, save bool) (string, error) {
	id := ""
	if save {
		id = "default"
	}
	return a.Question(id, from, to, question)
}
func (a *App) Question(thread, from, to, question string) (string, error) {
	if !a.chat.TryLock() {
		return "", errors.New("请等待上一条回答")
	}
	defer a.chat.Unlock()
	ctx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.cancelQuestion = cancel
	a.mu.Unlock()
	defer func() { cancel(); a.mu.Lock(); a.cancelQuestion = nil; a.mu.Unlock() }()
	if strings.TrimSpace(question) == "" {
		return "", errors.New("请输入问题")
	}
	save := thread != ""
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
	if text.Len() > 120000 && a.Settings().AI {
		return "", errors.New("记录较多，请缩短日期范围")
	}
	c := a.current()
	answer := text.String()
	if c.AI {
		history := ""
		if save {
			items, e := a.Messages(thread)
			if e != nil {
				return "", e
			}
			history = strings.Join(items[max(0, len(items)-6):], "\n")
		}
		answer, e = (model{c.Config, c.Key}).complete(ctx, "Answer from the journal only. Cite dates and times when relevant. Distinguish plans from recorded facts.", "Journal:\n"+text.String()+"\nRecent conversation:\n"+history+"\nRequest: "+question, nil)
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
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		tx, e := a.s.Begin()
		if e != nil {
			return "", e
		}
		defer tx.Rollback()
		_, e = tx.Exec("INSERT INTO conversations VALUES(?,substr(?,1,64),?) ON CONFLICT(id) DO UPDATE SET changed=excluded.changed", thread, question, time.Now().UnixMilli())
		if e != nil {
			return "", e
		}
		if _, e = tx.Exec("INSERT INTO messages(thread,role,message) VALUES(?,'user',?),(?,'assistant',?)", thread, question, thread, answer); e != nil {
			return "", e
		}
		return answer, tx.Commit()
	}
	return answer, e
}
