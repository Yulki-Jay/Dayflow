package main

import (
	"fmt"
	"git.sr.ht/~jackmordaunt/go-toast/v2"
	"os"
	"path/filepath"
)

func configureNotifications() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = toast.SetAppData(toast.AppData{
		AppID:               "Dayflow",
		GUID:                "da51c265-23ac-4ef0-9190-4bc20a355211",
		ActivationExe:       exe,
		IconPath:            filepath.Join(filepath.Dir(exe), "Dayflow.exe"),
		IconBackgroundColor: "#EC692D",
	})
}

func windowsToast(title, message string) error {
	return (&toast.Notification{AppID: "Dayflow", Title: title, Body: message, Audio: toast.Default, Duration: toast.Long}).Push()
}

func notify(title, message string) {
	if err := windowsToast(title, message); err != nil {
		fmt.Fprintf(os.Stderr, "Dayflow notification failed: %v\n", err)
	}
}
