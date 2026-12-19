package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAgentTranscript(t *testing.T) {
	now := time.Now()
	day := now.Format(time.DateOnly)
	stamp := now.Format(time.RFC3339)
	data := fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"First question"},"timestamp":"%s","cwd":"repo/project"}
{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":"private"},"timestamp":"%s"}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","text":"private"}]},"timestamp":"%s"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"done"}]},"timestamp":"%s"}`, stamp, stamp, stamp, stamp)
	thread, e := readTranscript(strings.NewReader(data), "claude", day, now)
	check(t, e)
	b, _ := json.Marshal(thread)
	if strings.Contains(string(b), "private") || thread.Outcome != "done" || len(thread.Turns) != 2 || thread.Project != "project" {
		t.Fatal(thread)
	}
	v, e := readTranscript(strings.NewReader(fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"next"}]},"timestamp":"%s"}`, stamp)), "codex", day, now)
	check(t, e)
	if v.Title != "next" {
		t.Fatal(v)
	}
}
