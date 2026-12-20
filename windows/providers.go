package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var modelName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._:-]*$")

func (m model) gemini(ctx context.Context, instructions, prompt string, images [][]byte) (string, error) {
	if !modelName.MatchString(m.cfg.Model) || m.key == "" {
		return "", errors.New("请检查 Gemini 模型和密钥")
	}
	u, e := endpoint(m.cfg.Endpoint)
	if e != nil {
		return "", e
	}
	parts := []object{{"text": prompt}}
	for _, img := range images {
		parts = append(parts, object{"inline_data": object{"mime_type": "image/jpeg", "data": base64.StdEncoding.EncodeToString(img)}})
	}
	b, e := json.Marshal(object{"system_instruction": object{"parts": []object{{"text": instructions}}}, "contents": []object{{"role": "user", "parts": parts}}})
	if e != nil {
		return "", e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", u.JoinPath("models", m.cfg.Model+":generateContent").String(), bytes.NewReader(b))
	if e != nil {
		return "", e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", m.key)
	r, e := client.Do(req)
	if e != nil {
		return "", e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("Gemini HTTP %d", r.StatusCode)
	}
	var data struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string
					Thought bool
				}
			}
		}
	}
	if e = json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&data); e != nil {
		return "", e
	}
	var result strings.Builder
	if len(data.Candidates) > 0 {
		for _, p := range data.Candidates[0].Content.Parts {
			if !p.Thought {
				result.WriteString(p.Text)
			}
		}
	}
	if result.Len() == 0 {
		return "", errors.New("Gemini 未返回内容")
	}
	return result.String(), nil
}

var configureChild = func(*exec.Cmd) {}

func program(name string) (string, error) {
	executableName := name
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(executableName), ".exe") {
		executableName += ".exe"
	}
	if name == "ffmpeg" {
		if exe, err := os.Executable(); err == nil {
			bundled := filepath.Join(filepath.Dir(exe), "tools", executableName)
			if info, statErr := os.Stat(bundled); statErr == nil && !info.IsDir() {
				return bundled, nil
			}
		}
	}
	p, e := exec.LookPath(executableName)
	if e != nil || !filepath.IsAbs(p) {
		return "", fmt.Errorf("找不到 %s，请使用完整安装包或将其安装到 PATH 后重启 Dayflow", name)
	}
	return p, nil
}
func (m model) cli(ctx context.Context, system, prompt string, images [][]byte) (string, error) {
	provider := m.cfg.Provider
	if provider != "claude" && provider != "codex" || !modelName.MatchString(m.cfg.Model) {
		return "", errors.New("不支持的命令行模型")
	}
	exe, e := program(provider)
	if e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp("", "dayflow-model-*")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	final := filepath.Join(dir, "answer.txt")
	var args []string
	var input []byte
	if provider == "codex" {
		args = []string{"exec", "--sandbox", "read-only", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "--model", m.cfg.Model, "--output-last-message", final}
		for i, img := range images {
			name := filepath.Join(dir, fmt.Sprintf("frame-%02d.jpg", i))
			if e = os.WriteFile(name, img, 0600); e != nil {
				return "", e
			}
			args = append(args, "--image", name)
		}
		args = append(args, "-")
		input = []byte("Only respond with text. Never use tools or read files.\n" + system + "\n" + prompt)
	} else {
		args = []string{"--print", "--no-session-persistence", "--strict-mcp-config", "--disable-slash-commands", "--tools", "", "--setting-sources", "", "--model", m.cfg.Model, "--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}
		blocks := []object{{"type": "text", "text": system + "\n" + prompt}}
		for _, img := range images {
			blocks = append(blocks, object{"type": "image", "source": object{"type": "base64", "media_type": "image/jpeg", "data": base64.StdEncoding.EncodeToString(img)}})
		}
		input, e = json.Marshal(object{"type": "user", "message": object{"role": "user", "content": blocks}})
		if e != nil {
			return "", e
		}
		input = append(input, '\n')
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	configureChild(cmd)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = 3 * time.Second
	cmd.Stderr = io.Discard
	var stdout bytes.Buffer
	if provider == "claude" {
		cmd.Stdout = &stdout
	}
	if e = cmd.Run(); e != nil {
		return "", fmt.Errorf("%s 调用失败，请检查版本和登录状态: %w", provider, e)
	}
	var result string
	if provider == "codex" {
		b, e := os.ReadFile(final)
		if e != nil {
			return "", e
		}
		result = string(b)
	} else {
		for _, line := range bytes.Split(stdout.Bytes(), []byte{'\n'}) {
			var ev struct {
				Type, Result string
				Failed       bool `json:"is_error"`
			}
			if json.Unmarshal(line, &ev) == nil && ev.Type == "result" && !ev.Failed {
				result = ev.Result
			}
		}
	}
	if strings.TrimSpace(result) == "" {
		return "", errors.New("CLI 未返回有效结果")
	}
	return strings.TrimSpace(result), nil
}
