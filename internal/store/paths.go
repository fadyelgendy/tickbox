package store

import (
	"os"
	"path/filepath"
	"runtime"
)

func DefaultPath() string {
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "tickbox", "tickbox.db")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "AppData", "Roaming", "tickbox", "tickbox.db")
		}
		return filepath.Join("tickbox", "tickbox.db")
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "tickbox", "tickbox.db")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "tickbox", "tickbox.db")
	}
	return filepath.Join("tickbox", "tickbox.db")
}
