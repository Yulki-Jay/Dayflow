package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

//go:embed shield.ps1
var shieldScript string

type inspector struct {
	sync.Mutex
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

var localInspector inspector

func (h *inspector) close() {
	if h.cmd != nil {
		h.in.Close()
		h.cmd.Process.Kill()
		h.cmd.Wait()
		h.cmd = nil
	}
}
func (h *inspector) start() error {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	cmd := exec.Command(filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", shieldScript)
	configureChild(cmd)
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		input.Close()
		return e
	}
	if e = cmd.Start(); e != nil {
		input.Close()
		output.Close()
		return e
	}
	h.in = input
	h.out = bufio.NewReader(output)
	h.cmd = cmd
	return nil
}
func (h *inspector) inspect(handle uintptr, frame []byte) (inspection, error) {
	h.Lock()
	defer h.Unlock()
	var result inspection
	if h.cmd == nil {
		if e := h.start(); e != nil {
			return result, e
		}
	}
	cmd := h.cmd
	timeout := time.AfterFunc(15*time.Second, func() { cmd.Process.Kill() })
	defer timeout.Stop()
	if e := json.NewEncoder(h.in).Encode(struct {
		Handle uintptr
		Frame  []byte
	}{handle, frame}); e != nil {
		h.close()
		return result, e
	}
	data, e := h.out.ReadBytes('\n')
	if e != nil || json.Unmarshal(data, &result) != nil || !result.OK {
		h.close()
		return inspection{}, errors.New("Windows OCR 或浏览器地址读取失败，未保存该帧。请检查系统语言包和自动化权限")
	}
	return result, nil
}
