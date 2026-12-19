package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"
)

// The browser gets a private pipe to the real Go API and a temporary database.
// No HTTP control endpoint or test data is compiled into the desktop application.
func TestBrowser(t *testing.T) {
	if os.Getenv("DAYFLOW_BROWSER") == "" {
		t.Skip("set DAYFLOW_BROWSER to run Playwright")
	}
	a := testApp(t)
	day := dayOf(time.Now())
	im := image.NewRGBA(image.Rect(0, 0, 640, 360))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{230, 226, 216, 255}), image.Point{}, draw.Src)
	jpeg, e := scaledJPEG(im, 640)
	check(t, e)
	for i, title := range []string{"校对每日同步字段", "为日历添加跨周测试", "午餐计划", "整理会议记录", "浏览视频", "撰写发布说明"} {
		start, _ := time.ParseInLocation("2006-01-02 15:04", day+" 09:00", time.Local)
		start = start.Add(time.Duration(i) * time.Minute)
		for n := 0; n < 3; n++ {
			check(t, a.s.add(sample{Day: day, At: start.Unix() + int64(n*10), Span: 10, App: []string{"Code", "Terminal", "Maps", "Teams", "Edge", "Code"}[i], Title: title}, jpeg))
		}
		check(t, a.Analyze(0))
		cat := a.Settings().Categories[[]int{0, 0, 1, 0, 2, 0}[i]].Name
		check(t, a.Edit(int64(i+1), title, cat, "测试摘要 <script>"))
	}
	cmd := exec.CommandContext(t.Context(), "node", "browser.cjs")
	cmd.Stderr = os.Stderr
	out, e := cmd.StdoutPipe()
	check(t, e)
	in, e := cmd.StdinPipe()
	check(t, e)
	check(t, cmd.Start())
	dec := json.NewDecoder(out)
	for dec.More() {
		var r struct {
			Method string
			Args   []json.RawMessage
		}
		check(t, dec.Decode(&r))
		method := reflect.ValueOf(a).MethodByName(r.Method)
		args := make([]reflect.Value, len(r.Args))
		for i, data := range r.Args {
			v := reflect.New(method.Type().In(i))
			check(t, json.Unmarshal(data, v.Interface()))
			args[i] = v.Elem()
		}
		var value any
		for _, v := range method.Call(args) {
			if v.Interface() != nil {
				if err, ok := v.Interface().(error); ok {
					t.Fatal(err)
				}
				value = v.Interface()
			}
		}
		check(t, json.NewEncoder(in).Encode(value))
	}
	check(t, cmd.Wait())
}
