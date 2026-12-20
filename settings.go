package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Settings struct {
	Port             string  `json:"port"`             // "auto" ya da COM2 gibi
	Baud             int     `json:"baud"`             // 2400
	PollSeconds      float64 `json:"pollSeconds"`      // 2
	RatedW           float64 `json:"ratedW"`           // UPS nominal aktif güç (W)
	BatteryAh        float64 `json:"batteryAh"`        // akü kapasitesi (Ah)
	BatteryStrings   int     `json:"batteryStrings"`   // paralel akü dizisi sayısı (1 = dahili)
	Cells            int     `json:"cells"`            // seri hücre sayısı (24 V = 12)
	ChargeHours      float64 `json:"chargeHours"`      // %0 → %100 yaklaşık şarj süresi
	TariffTL         float64 `json:"tariffTL"`         // TL/kWh (0 = girilmedi)
	VLow             float64 `json:"vLow"`             // düşük gerilim eşiği
	VHigh            float64 `json:"vHigh"`            // yüksek gerilim eşiği
	FreqDev          float64 `json:"freqDev"`          // frekans sapma eşiği (Hz)
	ProtectEnabled   bool    `json:"protectEnabled"`   // koruma açık mı
	ProtectAction    string  `json:"protectAction"`    // hibernate | shutdown | warn
	ProtectMinutes   float64 `json:"protectMinutes"`   // kesinti bu kadar dakikayı aşarsa
	ProtectCapacity  float64 `json:"protectCapacity"`  // tahmini kapasite bu yüzdenin altına inerse
	ProtectCountdown int     `json:"protectCountdown"` // eylem öncesi geri sayım (sn)
	Notify           bool    `json:"notify"`           // Windows bildirimleri
	Autostart        bool    `json:"autostart"`        // Windows ile başlat
}

func defaultSettings() Settings {
	return Settings{
		Port: "auto", Baud: 2400, PollSeconds: 2,
		RatedW: 900, BatteryAh: 9, BatteryStrings: 1, Cells: 12, ChargeHours: 6,
		TariffTL: 0, VLow: 207, VHigh: 253, FreqDev: 1.0,
		ProtectEnabled: true, ProtectAction: "hibernate", ProtectMinutes: 3, ProtectCapacity: 40, ProtectCountdown: 60,
		Notify: true, Autostart: false,
	}
}

type settingsStore struct {
	mu   sync.RWMutex
	s    Settings
	path string
}

func loadSettings(dir string) *settingsStore {
	st := &settingsStore{s: defaultSettings(), path: filepath.Join(dir, "settings.json")}
	if b, err := os.ReadFile(st.path); err == nil {
		_ = json.Unmarshal(b, &st.s)
	}
	st.sanitize()
	return st
}

func (st *settingsStore) sanitize() {
	d := defaultSettings()
	s := &st.s
	if s.Port == "" {
		s.Port = "auto"
	}
	if s.Baud <= 0 {
		s.Baud = d.Baud
	}
	if s.PollSeconds < 1 || s.PollSeconds > 60 {
		s.PollSeconds = d.PollSeconds
	}
	if s.RatedW <= 0 {
		s.RatedW = d.RatedW
	}
	if s.BatteryAh <= 0 {
		s.BatteryAh = d.BatteryAh
	}
	if s.BatteryStrings <= 0 {
		s.BatteryStrings = 1
	}
	if s.Cells <= 0 {
		s.Cells = d.Cells
	}
	if s.ChargeHours <= 0 {
		s.ChargeHours = d.ChargeHours
	}
	if s.VLow <= 0 || s.VHigh <= s.VLow {
		s.VLow, s.VHigh = d.VLow, d.VHigh
	}
	if s.FreqDev <= 0 {
		s.FreqDev = d.FreqDev
	}
	switch s.ProtectAction {
	case "hibernate", "shutdown", "warn":
	default:
		s.ProtectAction = d.ProtectAction
	}
	if s.ProtectMinutes < 0 {
		s.ProtectMinutes = d.ProtectMinutes
	}
	if s.ProtectCapacity < 0 || s.ProtectCapacity > 95 {
		s.ProtectCapacity = d.ProtectCapacity
	}
	if s.ProtectCountdown < 10 || s.ProtectCountdown > 600 {
		s.ProtectCountdown = d.ProtectCountdown
	}
}

func (st *settingsStore) get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s
}

func (st *settingsStore) set(s Settings) error {
	st.mu.Lock()
	st.s = s
	st.sanitize()
	b, _ := json.MarshalIndent(st.s, "", "  ")
	st.mu.Unlock()
	return os.WriteFile(st.path, b, 0644)
}
