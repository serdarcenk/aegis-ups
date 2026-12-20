//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const createNoWindow = 0x08000000

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

func appDataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return filepath.Join(base, "AEGIS")
}

// systemPowerAction: hazırda bekletme ya da kapatma.
func systemPowerAction(action string) error {
	switch action {
	case "hibernate":
		if err := hiddenCmd("shutdown", "/h").Run(); err == nil {
			return nil
		}
		// hazırda bekletme kapalıysa güvenli kapatmaya düş
		return hiddenCmd("shutdown", "/s", "/t", "5", "/c", "AEGIS: UPS akusu azaldi, bilgisayar kapatiliyor").Run()
	case "shutdown":
		return hiddenCmd("shutdown", "/s", "/t", "5", "/c", "AEGIS: UPS akusu azaldi, bilgisayar kapatiliyor").Run()
	}
	return fmt.Errorf("bilinmeyen eylem %s", action)
}

func xmlEsc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
	return r.Replace(s)
}

// notifyToast: PowerShell üzerinden Windows bildirimi (ek bağımlılık yok).
func notifyToast(title, msg string) {
	xml := fmt.Sprintf(`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual></toast>`, xmlEsc(title), xmlEsc(msg))
	ps := `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null;` +
		`[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null;` +
		`$x = New-Object Windows.Data.Xml.Dom.XmlDocument; $x.LoadXml('` + strings.ReplaceAll(xml, "'", "''") + `');` +
		`$t = [Windows.UI.Notifications.ToastNotification]::new($x);` +
		`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show($t)`
	_ = hiddenCmd("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps).Start()
}

// openWindow: paneli Edge'in uygulama modunda kendi penceresinde açar.
func openWindow(url string) {
	profile := filepath.Join(appDataDir(), "window")
	args := []string{"--app=" + url, "--window-size=1480,940", "--user-data-dir=" + profile, "--no-first-run", "--disable-features=Translate"}
	paths := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			if exec.Command(p, args...).Start() == nil {
				return
			}
		}
	}
	_ = hiddenCmd("cmd", "/c", "start", "", url).Start()
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		err := k.DeleteValue("AEGIS")
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("AEGIS", `"`+exe+`" --tray`)
}
