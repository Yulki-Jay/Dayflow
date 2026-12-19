package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func pipePath() (string, string, error) {
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return "", "", e
	}
	sid := user.User.Sid.String()
	return `\\.\pipe\Dayflow-` + sid, "D:P(A;;GA;;;" + sid + ")", nil
}
func (a *App) agentPipe() error {
	name, acl, e := pipePath()
	if e != nil {
		return e
	}
	ln, e := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: acl})
	if e != nil {
		return e
	}
	defer ln.Close()
	go func() { <-a.ctx.Done(); ln.Close() }()
	for {
		c, e := ln.Accept()
		if e != nil {
			return e
		}
		go func() { defer c.Close(); a.serveRPC(c, c) }()
	}
}
func relay() error {
	name, _, e := pipePath()
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	c, e := winio.DialPipeContext(ctx, name)
	if e != nil {
		return e
	}
	defer c.Close()
	go func() { io.Copy(c, os.Stdin); c.Close() }()
	_, e = io.Copy(os.Stdout, c)
	return e
}
func (d *Desktop) AgentConfig() (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	b, e := json.MarshalIndent(object{"mcpServers": object{"dayflow": object{"command": exe, "args": []string{"mcp"}}}}, "", "  ")
	return string(b), e
}
