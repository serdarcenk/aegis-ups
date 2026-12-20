# AEGIS · UPS Control Center

**A modern, lightweight, open-source Windows monitoring and protection app for UPS units that speak the Megatec Q1 protocol.**

[Türkçe README](README.md)

![AEGIS panel](docs/panel.png)

Many UPS units still ship with Windows 95-era software or browser-based tools that only show live values. AEGIS takes the same raw serial data and turns it into logging, charts, outage analysis, battery health tracking and automatic protection. It is a single, install-free executable that uses about **9 MB of RAM and 0.1% CPU** in the background.

> The user interface is currently in Turkish. An English UI is on the roadmap.

## Features

- Live power-flow diagram (grid → UPS → PC, with the battery branch)
- Outage log with duration, energy used and battery capacity drop
- Grid quality report: voltage sags and swells, frequency deviations, daily voltage range
- Power, daily and monthly kWh, cost (when a tariff is set) and month-end projection
- Battery health: results of the 10-second battery test are stored and compared over time
- Automatic protection: after a configurable outage time, an estimated capacity threshold or a UPS "battery low" flag, a countdown starts and the PC hibernates or shuts down. One click cancels it, and it cancels itself if power returns
- Charts from 1 hour to 30 days, daily energy bars
- Tray icon with color-coded status, Windows notifications, optional start with Windows

## Supported devices

Any UPS that speaks Megatec Q1 (`Q1`, `F`, `I`) should work. If your UPS shipped with UPSilon2000 or ViewPower, it is very likely compatible.

| Device | Connection | Status |
|---|---|---|
| Tunçmatik Newtech Pro II X9 1 kVA Online | Prolific USB-serial (COM2, 2400 baud) | Tested |

Please open an issue to report other devices.

## Getting started

1. Download `AEGIS.exe` from [Releases](../../releases).
2. Stop the vendor software, because only one program can use the serial port at a time. For ViewPower, disable the **upsMonitor** service in `services.msc`. For UPSilon2000, quit it and turn off its autostart.
3. Run `AEGIS.exe`. It is unsigned, so SmartScreen may warn you: **More info → Run anyway**.
4. Set your UPS's rated power, battery capacity and electricity tariff in Settings.

Old PL2303-based USB-serial adapters may stop working after Windows Update installs a newer Prolific driver. Install an older driver manually and block Windows Update from replacing it.

## Data, privacy and safety

- All data stays local in `%LOCALAPPDATA%\AEGIS` (about 145 KB of per-minute records a day).
- The panel listens only on `127.0.0.1:17777`, and cross-site requests are rejected. Nothing is sent to the internet.
- The only commands sent to the UPS are `Q1`, `F`, `I`, `T`/`CT` (battery test, on request) and `Q` (beeper toggle, on request). There is no command that switches off the UPS or its output, and an allow-list blocks anything else.
- Capacity, runtime and watts are estimates, because Megatec Q1 does not report them.

## Building

Requires Go 1.24+.

```powershell
go mod tidy
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o AEGIS.exe .
```

`sim/fake_ups.py` emulates a real unit on a virtual serial port for hardware-free development.

## About

Started by Dr. Serdar Cenk Güvenç for his own UPS, and developed together with the AI assistant Claude (Anthropic). Tunçmatik, Voltronic, ViewPower and UPSilon are trademarks of their respective owners; this project is not affiliated with them.

## License

[MIT](LICENSE)
