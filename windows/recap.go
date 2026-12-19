package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Turn struct{ Role, Text string }
type AgentThread struct {
	Title, Source, Project, State, Outcome string
	Turns                                  []Turn
}
type logMessage struct {
	Role, Type, Cwd string
	Content         json.RawMessage
}
type logLine struct {
	Type, Cwd, Timestamp string
	IsSidechain          bool
	Message, Payload     logMessage
}

func excerpt(text string, maxChars int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= maxChars {
		return string(runes)
	}
	return string(runes[:maxChars]) + "…"
}
func messageText(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(data, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if slices.Contains([]string{"text", "input_text", "output_text"}, b.Type) {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, " ")
}

// Read only bounded, textual user/assistant turns. Skip images, tool results,
// system prompts and nested transcripts. No session text is written to SQLite.
func readTranscript(src io.Reader, source, day string, modified time.Time) (AgentThread, error) {
	out := AgentThread{Source: source, State: "completed"}
	r := bufio.NewReaderSize(src, 512<<10)
	for {
		b, e := r.ReadSlice('\n')
		if errors.Is(e, bufio.ErrBufferFull) {
			for errors.Is(e, bufio.ErrBufferFull) {
				_, e = r.ReadSlice('\n')
			}
			if e != nil && e != io.EOF {
				return AgentThread{}, e
			}
			continue
		}
		if e != nil && e != io.EOF {
			return AgentThread{}, e
		}
		if len(b) == 0 {
			break
		}
		if bytes.Contains(b, []byte("DAYFLOW_AGENTS_RECAP_RUN")) {
			return AgentThread{}, nil
		}
		var line logLine
		if json.Unmarshal(b, &line) != nil || line.IsSidechain {
			continue
		}
		cwd := line.Cwd
		if source == "codex" && line.Type == "session_meta" {
			cwd = line.Payload.Cwd
		}
		if cwd != "" {
			out.Project = filepath.Base(cwd)
		}
		if t, err := time.Parse(time.RFC3339, line.Timestamp); err != nil || t.Local().Format(time.DateOnly) != day {
			continue
		}
		m := line.Message
		if source == "codex" {
			if line.Type != "response_item" || line.Payload.Type != "message" {
				continue
			}
			m = line.Payload
		}
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		text := strings.TrimSpace(messageText(m.Content))
		if text == "" || strings.HasPrefix(text, "<environment_context>") || strings.HasPrefix(text, "# AGENTS.md") {
			continue
		}
		if out.Title == "" {
			if m.Role != "user" {
				continue
			}
			out.Title = excerpt(text, 60)
		}
		turn := Turn{m.Role, excerpt(text, 400)}
		if m.Role == "assistant" {
			out.Outcome = excerpt(text, 130)
		}
		n := len(out.Turns)
		if n > 0 && out.Turns[n-1].Role == turn.Role {
			out.Turns[n-1] = turn
		} else {
			out.Turns = append(out.Turns, turn)
		}
		if len(out.Turns) > 12 {
			out.Turns = append(out.Turns[:2], out.Turns[4:]...)
		}
	}
	if out.Title == "" {
		return AgentThread{}, nil
	}
	if time.Since(modified) < 15*time.Minute {
		out.State = "inProgress"
	} else if out.Turns[len(out.Turns)-1].Role == "user" || strings.HasSuffix(out.Outcome, "?") || strings.HasSuffix(out.Outcome, "？") {
		out.State = "blocked"
	}
	return out, nil
}
func scanAgents(home, day string) ([]AgentThread, error) {
	if !validDay(day) {
		return nil, errors.New("日期无效")
	}
	threads := []AgentThread{}
	paths := map[string]string{
		"codex":  filepath.Join(home, ".codex", "sessions", strings.ReplaceAll(day, "-", "/"), "rollout-*.jsonl"),
		"claude": filepath.Join(home, ".claude", "projects", "*", "*.jsonl"),
	}
	for source, pattern := range paths {
		files, e := filepath.Glob(pattern)
		if e != nil {
			return nil, e
		}
		for _, path := range files {
			info, e := os.Lstat(path)
			if e != nil || !info.Mode().IsRegular() {
				continue
			}
			if source == "claude" && info.ModTime().Local().Format(time.DateOnly) != day {
				continue
			}
			f, e := os.Open(path)
			if e != nil {
				return nil, e
			}
			item, e := readTranscript(f, source, day, info.ModTime())
			f.Close()
			if e != nil {
				return nil, e
			}
			if item.Title != "" {
				threads = append(threads, item)
			}
		}
	}
	slices.SortStableFunc(threads, func(a, b AgentThread) int { return strings.Compare(a.Project, b.Project) })
	return threads, nil
}
func (a *App) AgentRecap(day string, ai bool) ([]AgentThread, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, e
	}
	threads, e := scanAgents(home, day)
	if e != nil || !ai || len(threads) == 0 {
		return threads, e
	}
	c := a.current()
	if !c.AI {
		return nil, errors.New("需先启用模型")
	}
	body, e := json.Marshal(threads)
	if e != nil {
		return nil, e
	}
	if len(body) > 120000 {
		return nil, errors.New("会话过多，请使用本地回顾")
	}
	answer, e := (model{c.Config, c.Key}).complete(a.ctx, "DAYFLOW_AGENTS_RECAP_RUN. Condense each thread in order. Output only a JSON array of {title,outcome,state} objects. State must be blocked, reviewReady, inProgress or completed. Preserve thread count. Report actual deliverables, never plans as completed.", string(body), nil)
	if e != nil {
		return nil, e
	}
	var summaries []AgentThread
	if json.Unmarshal([]byte(answer), &summaries) != nil || len(summaries) != len(threads) {
		return nil, errors.New("代理回顾响应格式错误")
	}
	for i, v := range summaries {
		if v.Title != "" && v.Outcome != "" && slices.Contains([]string{"blocked", "reviewReady", "inProgress", "completed"}, v.State) {
			threads[i].Title = v.Title
			threads[i].Outcome = v.Outcome
			threads[i].State = v.State
		}
	}
	return threads, nil
}
