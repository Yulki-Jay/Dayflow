package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMCP(t *testing.T) {
	a := testApp(t)
	c := a.Settings()
	if len(definitions(c)) != 0 {
		t.Fatal("tools active by default")
	}
	c.Agents = true
	check(t, a.Save(c, "", "", false, false))
	if len(definitions(c)) != 8 {
		t.Fatal("read tools")
	}
	args := arguments{Name: "New"}
	if _, e := a.agentCall("create_category", args); e == nil {
		t.Fatal("write without consent")
	}
	c.AgentEdits = true
	check(t, a.Save(c, "", "", false, false))
	if len(definitions(c)) != 14 {
		t.Fatal("missing edits")
	}
	_, e := a.agentCall("create_category", args)
	check(t, e)
	d := "2026-09-17"
	m, e := parseSnapshot(fixture(t), d)
	check(t, e)
	check(t, a.s.add(sample{Day: d}, nil))
	check(t, a.s.commitBatch([]sample{{ID: 1}}, m.Activities[0]))
	_, e = a.agentCall("update_activity", arguments{ID: 1, Category: "New"})
	check(t, e)
	out, e := a.agentCall("get_weekly", arguments{Date: d})
	check(t, e)
	if out["tracked_minutes"] != int64(30) {
		t.Fatal(out)
	}
	req := `{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":"search_activities","arguments":{"query":"webdav"}}}`
	var b bytes.Buffer
	a.serveRPC(strings.NewReader(req), &b)
	if !json.Valid(b.Bytes()) || !strings.Contains(b.String(), `"record_id":1`) {
		t.Fatal(b.String())
	}
	c = a.Settings()
	c.Agents = false
	check(t, a.Save(c, "", "", false, false))
	if _, e := a.agentCall("get_timeline", args); e == nil {
		t.Fatal("revocation ignored")
	}
}
