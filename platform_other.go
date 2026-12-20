//go:build !windows

package main

import (
	"log"
	"os"
	"path/filepath"
)

func appDataDir() string {
	if d := os.Getenv("AEGIS_DIR"); d != "" {
		return d
	}
	base, _ := os.UserConfigDir()
	return filepath.Join(base, "aegis")
}
func systemPowerAction(action string) error { log.Printf("[sim] güç eylemi: %s", action); return nil }
func notifyToast(title, msg string)         { log.Printf("[bildirim] %s — %s", title, msg) }
func openWindow(url string)                 { log.Printf("panel: %s", url) }
func setAutostart(on bool) error            { return nil }
