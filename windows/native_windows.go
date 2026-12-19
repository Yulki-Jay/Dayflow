package main

import (
	"errors"
	"github.com/kbinani/screenshot"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32       = windows.NewLazySystemDLL("user32.dll")
	getTitle     = user32.NewProc("GetWindowTextW")
	lastInput    = user32.NewProc("GetLastInputInfo")
	inputDesktop = user32.NewProc("OpenInputDesktop")
	closeDesktop = user32.NewProc("CloseDesktop")
)

func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("凭据数据为空")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var e error
	if encrypt {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func startup(on bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if !on {
		e = k.DeleteValue("Dayflow")
		if errors.Is(e, registry.ErrNotExist) {
			return nil
		}
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	return k.SetStringValue("Dayflow", `"`+exe+`" --tray`)
}
func foreground() (windows.HWND, string, string) {
	hwnd := windows.GetForegroundWindow()
	var pid uint32
	if hwnd == 0 {
		return 0, "", ""
	}
	if _, e := windows.GetWindowThreadProcessId(hwnd, &pid); e != nil || pid == uint32(os.Getpid()) {
		return 0, "", ""
	}
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return 0, "", ""
	}
	defer windows.CloseHandle(h)
	var buf [4096]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return 0, "", ""
	}
	exe := filepath.Base(windows.UTF16ToString(buf[:n]))
	app := strings.TrimSuffix(exe, filepath.Ext(exe))
	if strings.EqualFold(app, "LockApp") || strings.EqualFold(app, "LogonUI") {
		return 0, "", ""
	}
	nTitle, _, _ := getTitle.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return hwnd, app, windows.UTF16ToString(buf[:nTitle])
}

var loadedIcons = map[string]bool{}

func capture(c Config) (sample, []byte, error) {
	var skip sample
	// Access is denied on the secure desktop. Never reuse a previous frame.
	desktop, _, _ := inputDesktop.Call(0, 0, 0x0100)
	if desktop == 0 {
		return skip, nil, nil
	}
	closeDesktop.Call(desktop)
	hwnd, app, title := foreground()
	if hwnd == 0 || c.excluded(app, title) {
		return skip, nil, nil
	}
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(win.MonitorFromWindow(win.HWND(hwnd), 2), &info) {
		return skip, nil, errors.New("无法读取活动显示器")
	}
	r := info.RcMonitor
	now := time.Now()
	p := sample{At: now.Unix(), Day: dayOf(now), Span: c.Interval, App: app, Title: title}
	input := struct{ Size, Tick uint32 }{8, 0}
	if ok, _, _ := lastInput.Call(uintptr(unsafe.Pointer(&input))); ok != 0 {
		p.Idle = int((uint32(windows.DurationSinceBoot().Milliseconds()) - input.Tick) / 1000)
	}
	im, e := screenshot.Capture(int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top))
	if e != nil {
		return skip, nil, e
	}
	after, _, newTitle := foreground()
	if after != hwnd || newTitle != title {
		return skip, nil, nil
	}
	width := max(1, min(3840, im.Bounds().Dx()*c.Height/im.Bounds().Dy()))
	b, e := scaledJPEG(im, width)
	if e != nil {
		return skip, nil, e
	}
	if c.Shield || c.filterBrowser(app) {
		var handle uintptr
		var frame []byte
		if c.filterBrowser(app) {
			handle = uintptr(hwnd)
		}
		if c.Shield {
			frame = b
		}
		result, e := localInspector.inspect(handle, frame)
		if e != nil {
			return skip, nil, e
		}
		if handle != 0 {
			if result.HostName == "" {
				return skip, nil, errors.New("浏览器地址不可用，已跳过该次采样")
			}
			if c.blocked(result.HostName) {
				return skip, nil, nil
			}
		}
		b, p.Title, e = c.mask(b, title, result)
		if e != nil {
			return skip, nil, e
		}
		if current, _, currentTitle := foreground(); current != hwnd || currentTitle != title {
			return skip, nil, nil
		}
	}
	if c.ShowIcons && !loadedIcons[app] {
		p.Icon = windowIcon(hwnd)
		loadedIcons[app] = len(p.Icon) > 0
	}
	return p, b, nil
}
func alert(msg string) {
	go notify("Dayflow", msg)
	return
	/*
		text, _ := windows.UTF16PtrFromString(msg)
		title, _ := windows.UTF16PtrFromString("Dayflow")
		win.MessageBox(0, text, title, win.MB_OK|win.MB_ICONINFORMATION|win.MB_SETFOREGROUND)
	*/
}

func init() {
	configureChild = func(cmd *exec.Cmd) {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	}
}
