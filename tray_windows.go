//go:build windows

package main

import (
	"fmt"
	"image/color"
	"time"

	"fyne.io/systray"
)

func runTray(e *Engine, url string, quit func()) {
	icons := map[color.RGBA][]byte{}
	icon := func(c color.RGBA) []byte {
		if b, ok := icons[c]; ok {
			return b
		}
		b := makeICO(c)
		icons[c] = b
		return b
	}
	systray.Run(func() {
		systray.SetIcon(icon(colGray))
		systray.SetTitle("AEGIS")
		systray.SetTooltip("AEGIS · UPS bağlanıyor…")
		mOpen := systray.AddMenuItem("Paneli aç", "Kontrol panelini aç")
		systray.AddSeparator()
		mStatus := systray.AddMenuItem("Durum: bağlanıyor…", "")
		mStatus.Disable()
		mCancel := systray.AddMenuItem("Koruma eylemini iptal et", "Geri sayımı durdur")
		mCancel.Hide()
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Çıkış", "AEGIS'i kapat")
		systray.SetOnTapped(func() { openWindow(url) })

		go func() {
			var last color.RGBA
			for {
				l := e.Snapshot()
				c, txt := colGray, "UPS bağlı değil"
				if l.Connected {
					switch l.Mode {
					case "battery":
						c = colRed
						txt = fmt.Sprintf("AKÜDE · %.0f W · ~%.0f dk", l.W, l.RuntimeMin)
					case "fault":
						c = colRed
						txt = "UPS ARIZA"
					case "test":
						c = colCyan
						txt = "Akü testi sürüyor"
					case "bypass":
						c = colAmber
						txt = "Bypass modu"
					default:
						c = colGreen
						txt = fmt.Sprintf("Şebeke %.0f V · %.0f W · %%%.0f yük", l.InV, l.W, l.Load)
					}
				} else if l.Busy {
					c = colAmber
					txt = "Port meşgul (ViewPower açık olabilir)"
				}
				if c != last {
					systray.SetIcon(icon(c))
					last = c
				}
				systray.SetTooltip("AEGIS · " + txt)
				mStatus.SetTitle(txt)
				if l.Protect.Active {
					left := (l.Protect.Deadline - time.Now().UnixMilli()) / 1000
					mCancel.SetTitle(fmt.Sprintf("Koruma eylemini iptal et (%d sn)", left))
					mCancel.Show()
				} else {
					mCancel.Hide()
				}
				time.Sleep(time.Second)
			}
		}()
		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					openWindow(url)
				case <-mCancel.ClickedCh:
					_ = e.Command("cancelprotect")
				case <-mQuit.ClickedCh:
					systray.Quit()
				}
			}
		}()
	}, quit)
}
