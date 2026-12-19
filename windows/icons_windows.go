package main

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var extractIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("ExtractIconExW")

// Only use a foreground process's local executable. Never fetch site icons
// or let a model-supplied label choose a path.
func windowIcon(hwnd windows.HWND) []byte {
	var pid uint32
	if _, e := windows.GetWindowThreadProcessId(hwnd, &pid); e != nil {
		return nil
	}
	handle, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return nil
	}
	defer windows.CloseHandle(handle)
	var path [4096]uint16
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(handle, 0, &path[0], &n) != nil {
		return nil
	}
	file := windows.UTF16ToString(path[:n])
	if !filepath.IsAbs(file) || strings.HasPrefix(file, `\\`) {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var icon win.HICON
	extractIcon.Call(uintptr(unsafe.Pointer(&path[0])), 0, uintptr(unsafe.Pointer(&icon)), 0, 1)
	if icon == 0 {
		return nil
	}
	defer win.DestroyIcon(icon)
	dc := win.CreateCompatibleDC(0)
	if dc == 0 {
		return nil
	}
	defer win.DeleteDC(dc)
	var data unsafe.Pointer
	var header win.BITMAPINFOHEADER
	header.BiSize = uint32(unsafe.Sizeof(header))
	header.BiWidth = 32
	header.BiHeight = -32
	header.BiPlanes = 1
	header.BiBitCount = 32
	bitmap := win.CreateDIBSection(dc, &header, win.DIB_RGB_COLORS, &data, 0, 0)
	if bitmap == 0 {
		return nil
	}
	defer win.DeleteObject(win.HGDIOBJ(bitmap))
	prev := win.SelectObject(dc, win.HGDIOBJ(bitmap))
	defer win.SelectObject(dc, prev)
	if !win.DrawIconEx(dc, 0, 0, icon, 32, 32, 0, 0, win.DI_NORMAL) {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	copy(img.Pix, unsafe.Slice((*byte)(data), 32*32*4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
	}
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return nil
	}
	return b.Bytes()
}
