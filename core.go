package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- veri tipleri ----------

type Sample struct {
	T     int64   `json:"t"` // unix ms
	InV   float64 `json:"in"`
	OutV  float64 `json:"out"`
	Load  float64 `json:"load"`
	W     float64 `json:"w"`
	Freq  float64 `json:"hz"`
	CellV float64 `json:"cell"`
	PackV float64 `json:"pack"`
	Temp  float64 `json:"temp"`
	Batt  bool    `json:"batt"`
	SoC   float64 `json:"soc"`
}

type Event struct {
	T      int64             `json:"t"`
	End    int64             `json:"end,omitempty"`
	Type   string            `json:"type"`
	Level  string            `json:"level"` // info | warn | crit | ok
	Title  string            `json:"title"`
	Detail string            `json:"detail,omitempty"`
	Data   map[string]any    `json:"data,omitempty"`
}

type TestResult struct {
	T        int64   `json:"t"`
	PreCell  float64 `json:"preCell"`
	MinCell  float64 `json:"minCell"`
	DropMV   float64 `json:"dropMV"`
	Load     float64 `json:"load"`
	W        float64 `json:"w"`
	OK       bool    `json:"ok"`
	Note     string  `json:"note"`
}

type Protect struct {
	Active   bool   `json:"active"`
	Deadline int64  `json:"deadline"`
	Action   string `json:"action"`
	Reason   string `json:"reason"`
	Done     bool   `json:"done"`
}

type DayStats struct {
	Outages   int     `json:"outages"`
	OutageSec float64 `json:"outageSec"`
	Sags      int     `json:"sags"`
	Swells    int     `json:"swells"`
	FreqEv    int     `json:"freqEv"`
	InMin     float64 `json:"inMin"`
	InMax     float64 `json:"inMax"`
	FreqMin   float64 `json:"freqMin"`
	FreqMax   float64 `json:"freqMax"`
}

type Live struct {
	Now          int64     `json:"now"`
	Connected    bool      `json:"connected"`
	Port         string    `json:"port"`
	Baud         int       `json:"baud"`
	CommError    string    `json:"commError"`
	Busy         bool      `json:"busy"`
	LastOK       int64     `json:"lastOk"`
	InV          float64   `json:"inV"`
	OutV         float64   `json:"outV"`
	Load         float64   `json:"load"`
	Freq         float64   `json:"freq"`
	CellV        float64   `json:"cellV"`
	PackV        float64   `json:"packV"`
	Temp         float64   `json:"temp"`
	Bits         string    `json:"bits"`
	OnBattery    bool      `json:"onBattery"`
	BattLow      bool      `json:"battLow"`
	Bypass       bool      `json:"bypass"`
	Fault        bool      `json:"fault"`
	StandbyType  bool      `json:"standbyType"`
	Testing      bool      `json:"testing"`
	ShutdownAct  bool      `json:"shutdownActive"`
	Beeper       bool      `json:"beeper"`
	Mode         string    `json:"mode"` // line | battery | test | bypass | fault | offline
	W            float64   `json:"w"`
	SoC          float64   `json:"soc"`
	RuntimeMin   float64   `json:"runtimeMin"`
	FullRuntime  float64   `json:"fullRuntimeMin"`
	OutageSince  int64     `json:"outageSince"`
	OutageWh     float64   `json:"outageWh"`
	TodayWh      float64   `json:"todayWh"`
	MonthWh      float64   `json:"monthWh"`
	Today        DayStats  `json:"today"`
	Nominal      Nominal   `json:"nominal"`
	Firmware     string    `json:"firmware"`
	Protect      Protect   `json:"protect"`
	Settings     Settings  `json:"settings"`
	StartedAt    int64     `json:"startedAt"`
	Version      string    `json:"version"`
}

// ---------- motor ----------

type Engine struct {
	dir      string
	settings *settingsStore

	mu      sync.RWMutex
	live    Live
	ring    []Sample // son ~1 saat
	events  []Event
	tests   []TestResult
	subs    map[chan []byte]struct{}

	cmds chan engineCmd

	// minute aggregator
	agg aggMinute

	// durum makineleri
	sagOpen, swellOpen, freqOpen *Event
	outage                       *Event
	outMinCell                   float64
	protectSuppressed            bool
	lastFault, lastBattLow       bool
	lastBypass, lastBeeper       bool
	haveLast                     bool
	commLostEvt                  *Event
	failCount                    int

	// akü testi
	testRun *testRun

	notify func(title, msg string)
	state  persistState
}

type testRun struct {
	start   time.Time
	pre     float64
	min     float64
	load, w float64
	seen    bool
}

type engineCmd struct {
	name  string
	reply chan error
}

type persistState struct {
	SoC        float64 `json:"soc"`
	SoCUpdated int64   `json:"socUpdated"`
}

func newEngine(dir string, st *settingsStore) *Engine {
	e := &Engine{dir: dir, settings: st, subs: map[chan []byte]struct{}{}, cmds: make(chan engineCmd, 4)}
	_ = os.MkdirAll(filepath.Join(dir, "data"), 0755)
	e.live.StartedAt = time.Now().UnixMilli()
	e.live.Version = appVersion
	e.live.Mode = "offline"
	e.state.SoC = 100
	if b, err := os.ReadFile(filepath.Join(dir, "state.json")); err == nil {
		_ = json.Unmarshal(b, &e.state)
	}
	e.live.SoC = e.state.SoC
	e.loadEvents()
	e.loadTests()
	e.loadEnergyTotals()
	e.computeTodayFromEvents()
	return e
}

func (e *Engine) dataPath(name string) string { return filepath.Join(e.dir, "data", name) }

// ---------- dış arayüz ----------

func (e *Engine) Snapshot() Live {
	e.mu.RLock()
	defer e.mu.RUnlock()
	l := e.live
	l.Now = time.Now().UnixMilli()
	l.Settings = e.settings.get()
	return l
}

func (e *Engine) Ring() []Sample {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Sample, len(e.ring))
	copy(out, e.ring)
	return out
}

func (e *Engine) Events(limit int) []Event {
	e.mu.RLock()
	defer e.mu.RUnlock()
	n := len(e.events)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]Event, limit)
	for i := 0; i < limit; i++ {
		out[i] = e.events[n-1-i]
	}
	return out
}

func (e *Engine) Tests() []TestResult {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]TestResult, len(e.tests))
	copy(out, e.tests)
	return out
}

func (e *Engine) Subscribe() chan []byte {
	ch := make(chan []byte, 8)
	e.mu.Lock()
	e.subs[ch] = struct{}{}
	e.mu.Unlock()
	return ch
}

func (e *Engine) Unsubscribe(ch chan []byte) {
	e.mu.Lock()
	delete(e.subs, ch)
	e.mu.Unlock()
}

func (e *Engine) broadcast() {
	b, _ := json.Marshal(e.Snapshot())
	e.mu.RLock()
	for ch := range e.subs {
		select {
		case ch <- b:
		default:
		}
	}
	e.mu.RUnlock()
}

func (e *Engine) Command(name string) error {
	switch name {
	case "test", "beeper", "canceltest":
	case "cancelprotect":
		e.mu.Lock()
		if e.live.Protect.Active {
			e.live.Protect = Protect{}
			e.protectSuppressed = true
			e.addEventLocked(Event{T: now(), Type: "protect_cancel", Level: "info", Title: "Koruma eylemi iptal edildi", Detail: "Bu kesinti boyunca tekrar tetiklenmeyecek."})
		}
		e.mu.Unlock()
		e.broadcast()
		return nil
	default:
		return fmt.Errorf("bilinmeyen komut: %s", name)
	}
	reply := make(chan error, 1)
	select {
	case e.cmds <- engineCmd{name, reply}:
	case <-time.After(2 * time.Second):
		return errors.New("motor meşgul")
	}
	select {
	case err := <-reply:
		return err
	case <-time.After(8 * time.Second):
		return errors.New("UPS cevap vermedi")
	}
}

func now() int64 { return time.Now().UnixMilli() }

// ---------- ana döngü ----------

func (e *Engine) Run() {
	var l *link
	backoff := 0
	for {
		s := e.settings.get()
		if l == nil {
			nl, err := findUPS(s.Port, s.Baud)
			if err != nil {
				e.setOffline(err)
				backoff++
				wait := time.Duration(min(5+backoff*2, 20)) * time.Second
				e.sleepOrCmd(wait, nil)
				continue
			}
			l = nl
			backoff = 0
			e.onConnected(l, s)
		}
		start := time.Now()
		r, err := l.ask("Q1", 1500*time.Millisecond)
		var q Q1
		if err == nil {
			q, err = parseQ1(r)
		}
		if err != nil {
			e.failCount++
			if e.failCount >= 3 {
				l.close()
				l = nil
				e.setOffline(fmt.Errorf("iletişim kesildi: %v", err))
				continue
			}
		} else {
			e.failCount = 0
			e.process(q, s)
		}
		e.broadcast()
		interval := time.Duration(s.PollSeconds * float64(time.Second))
		if e.testActive() {
			interval = time.Second
		}
		e.sleepOrCmd(interval-time.Since(start), l)
	}
}

func (e *Engine) testActive() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.testRun != nil
}

// sleepOrCmd: beklerken gelen komutları işler.
func (e *Engine) sleepOrCmd(d time.Duration, l *link) {
	if d < 50*time.Millisecond {
		d = 50 * time.Millisecond
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return
		case c := <-e.cmds:
			if l == nil {
				c.reply <- errors.New("UPS bağlı değil")
				continue
			}
			c.reply <- e.execCmd(l, c.name)
		}
	}
}

func (e *Engine) execCmd(l *link, name string) error {
	switch name {
	case "test":
		e.mu.Lock()
		if e.live.OnBattery {
			e.mu.Unlock()
			return errors.New("aküden çalışırken test yapılmaz")
		}
		pre := e.avgCell(3)
		e.testRun = &testRun{start: time.Now(), pre: pre, min: pre, load: e.live.Load, w: e.live.W}
		e.mu.Unlock()
		r, _ := l.ask("T", 1200*time.Millisecond)
		if t := strings.TrimSpace(r); strings.Contains(t, "NAK") || t == "T" {
			e.mu.Lock()
			e.testRun = nil
			e.mu.Unlock()
			return errors.New("UPS akü testi komutunu desteklemiyor")
		}
		e.mu.Lock()
		e.addEventLocked(Event{T: now(), Type: "test_start", Level: "info", Title: "Akü testi başlatıldı", Detail: "10 saniyelik test"})
		e.mu.Unlock()
		return nil
	case "canceltest":
		_, _ = l.ask("CT", 1000*time.Millisecond)
		return nil
	case "beeper":
		r, _ := l.ask("Q", 1200*time.Millisecond)
		if t := strings.TrimSpace(r); strings.Contains(t, "NAK") || t == "Q" {
			return errors.New("UPS bip komutunu desteklemiyor")
		}
		return nil
	}
	return errors.New("bilinmeyen komut")
}

func (e *Engine) onConnected(l *link, s Settings) {
	var nom Nominal
	var inf Info
	if r, err := l.ask("F", 1500*time.Millisecond); err == nil {
		nom, _ = parseF(r)
	}
	if r, err := l.ask("I", 1500*time.Millisecond); err == nil {
		inf, _ = parseI(r)
	}
	e.mu.Lock()
	e.live.Connected = true
	e.live.Port = l.name
	e.live.Baud = s.Baud
	e.live.CommError = ""
	e.live.Busy = false
	e.live.Nominal = nom
	e.live.Firmware = inf.Firmware
	if e.commLostEvt != nil {
		e.commLostEvt = nil
		e.addEventLocked(Event{T: now(), Type: "comm_ok", Level: "ok", Title: "UPS bağlantısı kuruldu", Detail: l.name})
	} else {
		e.addEventLocked(Event{T: now(), Type: "comm_ok", Level: "info", Title: "UPS'e bağlanıldı", Detail: fmt.Sprintf("%s · %d baud · firmware %s", l.name, s.Baud, inf.Firmware)})
	}
	e.mu.Unlock()
	log.Printf("bağlandı: %s", l.name)
}

func (e *Engine) setOffline(err error) {
	e.mu.Lock()
	wasConnected := e.live.Connected
	e.live.Connected = false
	e.live.Mode = "offline"
	e.live.Busy = errors.Is(err, errBusy)
	e.live.CommError = err.Error()
	if wasConnected && e.commLostEvt == nil {
		ev := Event{T: now(), Type: "comm_lost", Level: "warn", Title: "UPS ile iletişim kesildi", Detail: err.Error()}
		e.commLostEvt = &ev
		e.addEventLocked(ev)
		go e.doNotify("UPS bağlantısı koptu", err.Error())
	}
	e.mu.Unlock()
	e.broadcast()
}

// ---------- örnek işleme ----------

func (e *Engine) process(q Q1, s Settings) {
	t := time.Now()
	cells := float64(s.Cells)
	cell := q.BattV
	pack := q.BattV
	if q.BattV < 3 { // hücre başına veriliyor
		pack = q.BattV * cells
	} else {
		cell = q.BattV / cells
	}
	w := q.Load / 100 * s.RatedW

	e.mu.Lock()
	defer e.mu.Unlock()

	prevT := e.live.LastOK
	dt := 0.0
	if prevT > 0 {
		dt = float64(t.UnixMilli()-prevT) / 1000
		if dt > 30 {
			dt = 0 // uzun boşlukları enerjiye katma
		}
	}

	L := &e.live
	L.LastOK = t.UnixMilli()
	L.Connected = true
	L.InV, L.OutV, L.Load, L.Freq, L.Temp = q.InV, q.OutV, q.Load, q.Freq, q.Temp
	L.CellV, L.PackV = cell, pack
	L.Bits = q.Bits
	testing := q.Testing() || (e.testRun != nil && time.Since(e.testRun.start) < 40*time.Second)
	if testing && q.OnBattery() {
		q.Bits = "0" + q.Bits[1:] // test sırasında akü modu kesinti sayılmaz
	}
	L.OnBattery, L.BattLow, L.Bypass, L.Fault = q.OnBattery(), q.BattLow(), q.Bypass(), q.Fault()
	L.StandbyType, L.Testing, L.ShutdownAct, L.Beeper = q.StandbyType(), q.Testing(), q.ShutdownActive(), q.Beeper()
	L.W = w
	switch {
	case q.Fault():
		L.Mode = "fault"
	case q.Testing():
		L.Mode = "test"
	case q.OnBattery():
		L.Mode = "battery"
	case q.Bypass():
		L.Mode = "bypass"
	default:
		L.Mode = "line"
	}

	// enerji
	wh := w * dt / 3600
	L.TodayWh += wh
	L.MonthWh += wh
	if day := t.Format("2006-01-02"); e.agg.day != "" && e.agg.day != day {
		L.TodayWh = wh
		e.computeTodayFromEventsLocked()
		if t.Format("2006-01") != e.agg.month {
			L.MonthWh = wh
		}
	}

	// SoC ve süre modeli
	e.updateSoC(q, s, cell, w, dt)

	// olaylar
	e.detectEvents(q, s, t, cell, w, dt)

	// akü testi takibi
	e.trackTest(q, cell, t)

	// koruma
	e.checkProtect(s, t)

	// günlük istatistik
	if !q.OnBattery() && q.InV > 0 {
		if L.Today.InMin == 0 || q.InV < L.Today.InMin {
			L.Today.InMin = q.InV
		}
		if q.InV > L.Today.InMax {
			L.Today.InMax = q.InV
		}
		if q.Freq > 0 {
			if L.Today.FreqMin == 0 || q.Freq < L.Today.FreqMin {
				L.Today.FreqMin = q.Freq
			}
			if q.Freq > L.Today.FreqMax {
				L.Today.FreqMax = q.Freq
			}
		}
	}

	smp := Sample{T: t.UnixMilli(), InV: q.InV, OutV: q.OutV, Load: q.Load, W: w, Freq: q.Freq, CellV: cell, PackV: pack, Temp: q.Temp, Batt: q.OnBattery(), SoC: L.SoC}
	e.ring = append(e.ring, smp)
	cut := t.Add(-65 * time.Minute).UnixMilli()
	i := 0
	for i < len(e.ring) && e.ring[i].T < cut {
		i++
	}
	if i > 0 {
		e.ring = append([]Sample(nil), e.ring[i:]...)
	}
	e.agg.add(e, smp, dt)
}

// Çalışma süresi modeli: 2×12 V 9 Ah için yaklaşık 450 W'ta 7 dk, 900 W'ta 2,5 dk.
// T(P) = 7 · (450/P)^1.49 · (Ah/9) · diziler. İlk kesintilerden sonra kalibre edilecek.
func fullRuntime(s Settings, w float64) float64 {
	if w < 30 {
		w = 30
	}
	return 7 * math.Pow(450/w, 1.49) * (s.BatteryAh / 9) * float64(s.BatteryStrings)
}

func (e *Engine) updateSoC(q Q1, s Settings, cell, w, dt float64) {
	L := &e.live
	soc := L.SoC
	full := fullRuntime(s, w)
	if q.OnBattery() {
		if dt > 0 {
			soc -= dt / 60 / full * 100
		}
		// gerilim koruması (yük altında hücre gerilimi)
		switch {
		case q.BattLow():
			soc = math.Min(soc, 10)
		case cell > 0 && cell < 1.80:
			soc = math.Min(soc, 5)
		case cell > 0 && cell < 1.87:
			soc = math.Min(soc, 20)
		}
	} else if !q.Testing() {
		if dt > 0 {
			soc += dt / 3600 / s.ChargeHours * 100
		}
		if cell >= 2.27 && soc < 100 && L.OutageSince == 0 {
			// float gerilimine oturduysa ve uzun süredir şebekedeyse dolu say
			if e.lastOutageEnd() > 0 && time.Since(time.UnixMilli(e.lastOutageEnd())) > time.Duration(s.ChargeHours*float64(time.Hour)) {
				soc = 100
			}
		}
	}
	soc = math.Max(0, math.Min(100, soc))
	L.SoC = soc
	L.FullRuntime = full
	L.RuntimeMin = soc / 100 * full
	if math.Abs(soc-e.state.SoC) >= 0.5 || time.Since(time.UnixMilli(e.state.SoCUpdated)) > time.Minute {
		e.state.SoC = soc
		e.state.SoCUpdated = now()
		b, _ := json.Marshal(e.state)
		_ = os.WriteFile(filepath.Join(e.dir, "state.json"), b, 0644)
	}
}

func (e *Engine) lastOutageEnd() int64 {
	for i := len(e.events) - 1; i >= 0; i-- {
		if e.events[i].Type == "outage" && e.events[i].End > 0 {
			return e.events[i].End
		}
	}
	return 1 // hiç kesinti yoksa çok eski say
}

func (e *Engine) detectEvents(q Q1, s Settings, t time.Time, cell, w, dt float64) {
	L := &e.live
	ms := t.UnixMilli()

	// kesinti
	if q.OnBattery() {
		if e.outage == nil {
			ev := Event{T: ms, Type: "outage", Level: "crit", Title: "Elektrik kesintisi", Data: map[string]any{"startSoC": round1(L.SoC), "load": q.Load, "startCell": cell}}
			e.outage = &ev
			e.outMinCell = cell
			L.OutageSince = ms
			L.OutageWh = 0
			e.protectSuppressed = false
			go e.doNotify("Elektrik kesildi", fmt.Sprintf("UPS aküden çalışıyor · %.0f W · tahmini %.0f dk", w, L.RuntimeMin))
		}
		L.OutageWh += w * dt / 3600
		if cell > 0 && cell < e.outMinCell {
			e.outMinCell = cell
		}
	} else if e.outage != nil {
		ev := *e.outage
		ev.End = ms
		dur := float64(ev.End-ev.T) / 1000
		ev.Level = "warn"
		ev.Detail = fmt.Sprintf("%s sürdü · %s Wh harcandı · kapasite %%%.0f → %%%.0f", fmtDur(dur), trf(L.OutageWh, 1), ev.Data["startSoC"], L.SoC)
		ev.Data["durationSec"] = round1(dur)
		ev.Data["wh"] = round1(L.OutageWh)
		ev.Data["minCell"] = e.outMinCell
		ev.Data["endSoC"] = round1(L.SoC)
		e.outage = nil
		L.OutageSince = 0
		e.addEventLocked(ev)
		L.Today.Outages++
		L.Today.OutageSec += dur
		if L.Protect.Active {
			L.Protect = Protect{}
			e.addEventLocked(Event{T: ms, Type: "protect_cancel", Level: "ok", Title: "Elektrik geldi, koruma eylemi iptal edildi"})
		}
		go e.doNotify("Elektrik geldi", ev.Detail)
	}

	// gerilim düşmesi / yükselmesi (sadece şebekedeyken)
	if !q.OnBattery() && q.InV > 50 {
		e.window(&e.sagOpen, q.InV < s.VLow, q.InV > s.VLow+2, ms, "sag", "Düşük şebeke gerilimi", q.InV, true, func() { L.Today.Sags++ })
		e.window(&e.swellOpen, q.InV > s.VHigh, q.InV < s.VHigh-2, ms, "swell", "Yüksek şebeke gerilimi", q.InV, false, func() { L.Today.Swells++ })
		if q.Freq > 0 {
			dev := math.Abs(q.Freq - nomHz(L.Nominal))
			e.window(&e.freqOpen, dev > s.FreqDev, dev < s.FreqDev*0.8, ms, "freq", "Frekans sapması", q.Freq, q.Freq < nomHz(L.Nominal), func() { L.Today.FreqEv++ })
		}
	}

	// bit değişimleri
	if e.haveLast {
		if q.Fault() && !e.lastFault {
			e.addEventLocked(Event{T: ms, Type: "fault", Level: "crit", Title: "UPS arıza bildirdi"})
			go e.doNotify("UPS arızası", "UPS arıza biti etkin. Cihazı kontrol et.")
		} else if !q.Fault() && e.lastFault {
			e.addEventLocked(Event{T: ms, Type: "fault_clear", Level: "ok", Title: "UPS arızası kalktı"})
		}
		if q.BattLow() && !e.lastBattLow {
			e.addEventLocked(Event{T: ms, Type: "battlow", Level: "crit", Title: "Akü zayıf uyarısı"})
			go e.doNotify("Akü zayıf", "UPS akü zayıf uyarısı veriyor.")
		}
		if q.Bypass() != e.lastBypass {
			if q.Bypass() {
				e.addEventLocked(Event{T: ms, Type: "bypass", Level: "warn", Title: "UPS bypass moduna geçti", Detail: "Yük doğrudan şebekeden besleniyor"})
			} else {
				e.addEventLocked(Event{T: ms, Type: "bypass_end", Level: "ok", Title: "UPS bypass modundan çıktı"})
			}
		}
		if q.Beeper() != e.lastBeeper {
			st := "kapatıldı"
			if q.Beeper() {
				st = "açıldı"
			}
			e.addEventLocked(Event{T: ms, Type: "beeper", Level: "info", Title: "UPS uyarı sesi " + st})
		}
	}
	e.lastFault, e.lastBattLow, e.lastBypass, e.lastBeeper = q.Fault(), q.BattLow(), q.Bypass(), q.Beeper()
	e.haveLast = true
}

func nomHz(n Nominal) float64 {
	if n.Hz > 0 {
		return n.Hz
	}
	return 50
}

// window: eşik dışına çıkış / geri dönüş penceresini olay olarak kaydeder.
func (e *Engine) window(open **Event, startCond, endCond bool, ms int64, typ, title string, v float64, lowIsWorse bool, onClose func()) {
	if *open == nil && startCond {
		*open = &Event{T: ms, Type: typ, Level: "warn", Title: title, Data: map[string]any{"extreme": v}}
		return
	}
	if *open != nil {
		ex := (*open).Data["extreme"].(float64)
		if (lowIsWorse && v < ex) || (!lowIsWorse && v > ex) {
			(*open).Data["extreme"] = v
		}
		if endCond {
			ev := **open
			ev.End = ms
			dur := float64(ev.End-ev.T) / 1000
			unit := "V"
			if typ == "freq" {
				unit = "Hz"
			}
			ev.Detail = fmt.Sprintf("en uç %s %s · %s", trf(ev.Data["extreme"].(float64), 1), unit, fmtDur(dur))
			ev.Data["durationSec"] = round1(dur)
			e.addEventLocked(ev)
			*open = nil
			onClose()
		}
	}
}

func (e *Engine) avgCell(n int) float64 {
	if len(e.ring) == 0 {
		return e.live.CellV
	}
	sum, c := 0.0, 0
	for i := len(e.ring) - 1; i >= 0 && c < n; i-- {
		sum += e.ring[i].CellV
		c++
	}
	return sum / float64(c)
}

func (e *Engine) trackTest(q Q1, cell float64, t time.Time) {
	tr := e.testRun
	if tr == nil {
		return
	}
	if q.Testing() {
		tr.seen = true
		if cell > 0 && cell < tr.min {
			tr.min = cell
		}
		return
	}
	elapsed := t.Sub(tr.start)
	if (tr.seen && !q.Testing()) || elapsed > 40*time.Second {
		res := TestResult{T: tr.start.UnixMilli(), PreCell: tr.pre, MinCell: tr.min, DropMV: round1((tr.pre - tr.min) * 1000), Load: tr.load, W: tr.w}
		if !tr.seen {
			res.Note = "UPS test bitini hiç göstermedi; test desteklenmiyor olabilir."
		} else if q.Fault() || q.BattLow() {
			res.Note = "Test sonrası UPS uyarı verdi."
		} else {
			res.OK = true
			if len(e.tests) > 0 {
				base := e.tests[0]
				for _, x := range e.tests {
					if x.OK {
						base = x
						break
					}
				}
				if base.OK && base.DropMV > 0 {
					res.Note = fmt.Sprintf("İlk teste göre gerilim düşüşü %+.0f mV", res.DropMV-base.DropMV)
				}
			} else {
				res.Note = "İlk test: bundan sonraki testler buna göre kıyaslanacak."
			}
		}
		e.tests = append(e.tests, res)
		e.appendJSONL("tests.jsonl", res)
		lvl := "ok"
		if !res.OK {
			lvl = "warn"
		}
		e.addEventLocked(Event{T: t.UnixMilli(), Type: "test_result", Level: lvl, Title: "Akü testi tamamlandı", Detail: fmt.Sprintf("hücre %s → %s V (düşüş %.0f mV) · %s", trf(res.PreCell, 3), trf(res.MinCell, 3), res.DropMV, res.Note)})
		e.testRun = nil
		go e.doNotify("Akü testi tamamlandı", fmt.Sprintf("Gerilim düşüşü %.0f mV/hücre", res.DropMV))
	}
}

func (e *Engine) checkProtect(s Settings, t time.Time) {
	L := &e.live
	if !s.ProtectEnabled || !L.OnBattery || e.protectSuppressed || L.Protect.Done {
		if !L.OnBattery && L.Protect.Done {
			L.Protect = Protect{}
		}
		return
	}
	if !L.Protect.Active {
		reason := ""
		dur := float64(t.UnixMilli()-L.OutageSince) / 1000
		switch {
		case L.BattLow:
			reason = "UPS akü zayıf uyarısı verdi"
		case s.ProtectCapacity > 0 && L.SoC <= s.ProtectCapacity:
			reason = fmt.Sprintf("tahmini akü kapasitesi %%%.0f'in altına indi", s.ProtectCapacity)
		case s.ProtectMinutes > 0 && dur >= s.ProtectMinutes*60:
			reason = "kesinti " + fmtDur(s.ProtectMinutes*60) + " sürdü"
		}
		if reason == "" {
			return
		}
		cd := s.ProtectCountdown
		if L.BattLow && cd > 20 {
			cd = 20
		}
		L.Protect = Protect{Active: true, Deadline: t.Add(time.Duration(cd) * time.Second).UnixMilli(), Action: s.ProtectAction, Reason: reason}
		e.addEventLocked(Event{T: t.UnixMilli(), Type: "protect_arm", Level: "crit", Title: "Koruma geri sayımı başladı", Detail: fmt.Sprintf("%s · %s · %d sn", reason, actionName(s.ProtectAction), cd)})
		go e.doNotify("Koruma devrede: "+actionName(s.ProtectAction), fmt.Sprintf("%s. %d saniye içinde işlem yapılacak. Panelden iptal edebilirsin.", strings.ToUpper(reason[:1])+reason[1:], cd))
		return
	}
	if t.UnixMilli() >= L.Protect.Deadline {
		act := L.Protect.Action
		L.Protect.Active = false
		L.Protect.Done = true
		e.addEventLocked(Event{T: t.UnixMilli(), Type: "protect_exec", Level: "crit", Title: "Koruma eylemi uygulandı: " + actionName(act), Detail: L.Protect.Reason})
		go func() {
			if act == "warn" {
				e.doNotify("Akü azalıyor", "Çalışmalarını kaydet, bilgisayarı kapatman önerilir.")
				return
			}
			if err := systemPowerAction(act); err != nil {
				log.Printf("güç eylemi hatası: %v", err)
			}
		}()
	}
}

func actionName(a string) string {
	switch a {
	case "hibernate":
		return "Hazırda bekletme"
	case "shutdown":
		return "Kapatma"
	}
	return "Uyarı"
}

func (e *Engine) doNotify(title, msg string) {
	if !e.settings.get().Notify || e.notify == nil {
		return
	}
	e.notify(title, msg)
}

// ---------- olay kaydı ----------

func (e *Engine) addEventLocked(ev Event) {
	e.events = append(e.events, ev)
	if len(e.events) > 2000 {
		e.events = e.events[len(e.events)-2000:]
	}
	e.appendJSONL("events.jsonl", ev)
}

func (e *Engine) appendJSONL(name string, v any) {
	f, err := os.OpenFile(e.dataPath(name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(v)
	f.Write(append(b, '\n'))
}

func (e *Engine) loadEvents() {
	f, err := os.Open(e.dataPath("events.jsonl"))
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var ev Event
		if json.Unmarshal(sc.Bytes(), &ev) == nil {
			e.events = append(e.events, ev)
		}
	}
	if len(e.events) > 2000 {
		e.events = e.events[len(e.events)-2000:]
	}
}

func (e *Engine) loadTests() {
	f, err := os.Open(e.dataPath("tests.jsonl"))
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r TestResult
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			e.tests = append(e.tests, r)
		}
	}
}

func (e *Engine) computeTodayFromEvents() {
	e.mu.Lock()
	e.computeTodayFromEventsLocked()
	e.mu.Unlock()
}

func (e *Engine) computeTodayFromEventsLocked() {
	d := DayStats{}
	y, m, dd := time.Now().Date()
	start := time.Date(y, m, dd, 0, 0, 0, 0, time.Local).UnixMilli()
	for _, ev := range e.events {
		if ev.T < start {
			continue
		}
		switch ev.Type {
		case "outage":
			if ev.End > 0 {
				d.Outages++
				d.OutageSec += float64(ev.End-ev.T) / 1000
			}
		case "sag":
			d.Sags++
		case "swell":
			d.Swells++
		case "freq":
			d.FreqEv++
		}
	}
	// gün içi min/max dakikalık kayıtlardan
	for _, r := range readMinuteFile(e.dataPath(time.Now().Format("2006-01-02") + ".csv")) {
		if r.InMin > 50 && (d.InMin == 0 || r.InMin < d.InMin) {
			d.InMin = r.InMin
		}
		if r.InMax > d.InMax {
			d.InMax = r.InMax
		}
		if r.FreqMin > 0 && (d.FreqMin == 0 || r.FreqMin < d.FreqMin) {
			d.FreqMin = r.FreqMin
		}
		if r.FreqMax > d.FreqMax {
			d.FreqMax = r.FreqMax
		}
	}
	e.live.Today = d
}

// ---------- dakikalık kayıt ----------

type MinuteRec struct {
	T       int64   `json:"t"` // unix ms (dakika başı)
	N       int     `json:"n"`
	InAvg   float64 `json:"in"`
	InMin   float64 `json:"inMin"`
	InMax   float64 `json:"inMax"`
	OutAvg  float64 `json:"out"`
	LoadAvg float64 `json:"load"`
	LoadMax float64 `json:"loadMax"`
	FreqAvg float64 `json:"hz"`
	FreqMin float64 `json:"hzMin"`
	FreqMax float64 `json:"hzMax"`
	CellAvg float64 `json:"cell"`
	CellMin float64 `json:"cellMin"`
	TempAvg float64 `json:"temp"`
	WAvg    float64 `json:"w"`
	Wh      float64 `json:"wh"`
	BattSec float64 `json:"battSec"`
	SoC     float64 `json:"soc"`
}

type aggMinute struct {
	minute int64
	day    string
	month  string
	r      MinuteRec
	sums   [8]float64
	inN    int
}

func (a *aggMinute) add(e *Engine, s Sample, dt float64) {
	t := time.UnixMilli(s.T)
	m := t.Truncate(time.Minute).UnixMilli()
	if a.minute != 0 && m != a.minute {
		a.flush(e)
	}
	if a.minute != m {
		a.minute = m
		a.day = t.Format("2006-01-02")
		a.month = t.Format("2006-01")
		a.r = MinuteRec{T: m, InMin: math.Inf(1), FreqMin: math.Inf(1), CellMin: math.Inf(1)}
		a.sums = [8]float64{}
		a.inN = 0
	}
	r := &a.r
	r.N++
	if !s.Batt && s.InV > 50 {
		a.inN++
		a.sums[0] += s.InV
		r.InMin = math.Min(r.InMin, s.InV)
		r.InMax = math.Max(r.InMax, s.InV)
		if s.Freq > 0 {
			a.sums[3] += s.Freq
			r.FreqMin = math.Min(r.FreqMin, s.Freq)
			r.FreqMax = math.Max(r.FreqMax, s.Freq)
		}
	}
	a.sums[1] += s.OutV
	a.sums[2] += s.Load
	r.LoadMax = math.Max(r.LoadMax, s.Load)
	a.sums[4] += s.CellV
	r.CellMin = math.Min(r.CellMin, s.CellV)
	a.sums[5] += s.Temp
	a.sums[6] += s.W
	r.Wh += s.W * dt / 3600
	if s.Batt {
		r.BattSec += dt
	}
	r.SoC = s.SoC
}

func (a *aggMinute) flush(e *Engine) {
	r := a.r
	if r.N == 0 {
		return
	}
	n := float64(r.N)
	if a.inN > 0 {
		r.InAvg = a.sums[0] / float64(a.inN)
		r.FreqAvg = a.sums[3] / float64(a.inN)
	}
	r.OutAvg = a.sums[1] / n
	r.LoadAvg = a.sums[2] / n
	r.CellAvg = a.sums[4] / n
	r.TempAvg = a.sums[5] / n
	r.WAvg = a.sums[6] / n
	for _, p := range []*float64{&r.InMin, &r.FreqMin, &r.CellMin} {
		if math.IsInf(*p, 0) {
			*p = 0
		}
	}
	path := e.dataPath(a.day + ".csv")
	newFile := false
	if _, err := os.Stat(path); err != nil {
		newFile = true
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	if newFile {
		f.WriteString("t,n,in,inMin,inMax,out,load,loadMax,hz,hzMin,hzMax,cell,cellMin,temp,w,wh,battSec,soc\n")
	}
	ff := func(v float64, p int) string { return strconv.FormatFloat(v, 'f', p, 64) }
	fmt.Fprintf(f, "%d,%d,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n",
		r.T/1000, r.N, ff(r.InAvg, 1), ff(r.InMin, 1), ff(r.InMax, 1), ff(r.OutAvg, 1),
		ff(r.LoadAvg, 1), ff(r.LoadMax, 0), ff(r.FreqAvg, 2), ff(r.FreqMin, 1), ff(r.FreqMax, 1),
		ff(r.CellAvg, 3), ff(r.CellMin, 3), ff(r.TempAvg, 1), ff(r.WAvg, 1), ff(r.Wh, 3), ff(r.BattSec, 0), ff(r.SoC, 1))
}

func readMinuteFile(path string) []MinuteRec {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	rd := csv.NewReader(f)
	rd.FieldsPerRecord = -1
	rows, _ := rd.ReadAll()
	var out []MinuteRec
	for i, row := range rows {
		if i == 0 || len(row) < 18 {
			continue
		}
		p := func(j int) float64 { v, _ := strconv.ParseFloat(row[j], 64); return v }
		ts, _ := strconv.ParseInt(row[0], 10, 64)
		n, _ := strconv.Atoi(row[1])
		out = append(out, MinuteRec{T: ts * 1000, N: n, InAvg: p(2), InMin: p(3), InMax: p(4), OutAvg: p(5), LoadAvg: p(6), LoadMax: p(7), FreqAvg: p(8), FreqMin: p(9), FreqMax: p(10), CellAvg: p(11), CellMin: p(12), TempAvg: p(13), WAvg: p(14), Wh: p(15), BattSec: p(16), SoC: p(17)})
	}
	return out
}

func (e *Engine) loadEnergyTotals() {
	t := time.Now()
	today := t.Format("2006-01-02")
	month := t.Format("2006-01")
	files, _ := filepath.Glob(e.dataPath(month + "-*.csv"))
	for _, f := range files {
		sum := 0.0
		for _, r := range readMinuteFile(f) {
			sum += r.Wh
		}
		e.live.MonthWh += sum
		if strings.HasSuffix(f, today+".csv") {
			e.live.TodayWh = sum
		}
	}
}

// History: aralığa göre kovalara bölünmüş dakikalık kayıtlar.
func (e *Engine) History(rangeKey string) []MinuteRec {
	var span, bucket time.Duration
	switch rangeKey {
	case "24h":
		span, bucket = 24*time.Hour, 2*time.Minute
	case "7d":
		span, bucket = 7*24*time.Hour, 10*time.Minute
	case "30d":
		span, bucket = 30*24*time.Hour, time.Hour
	case "365d":
		span, bucket = 365*24*time.Hour, 24*time.Hour
	default:
		span, bucket = 24*time.Hour, 2*time.Minute
	}
	end := time.Now()
	start := end.Add(-span)
	var recs []MinuteRec
	for d := start.Truncate(24 * time.Hour).Add(-24 * time.Hour); !d.After(end); d = d.Add(24 * time.Hour) {
		for _, r := range readMinuteFile(e.dataPath(d.Format("2006-01-02") + ".csv")) {
			if r.T >= start.UnixMilli() {
				recs = append(recs, r)
			}
		}
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].T < recs[j].T })
	return bucketize(recs, bucket)
}

func bucketize(recs []MinuteRec, bucket time.Duration) []MinuteRec {
	if bucket <= time.Minute {
		return recs
	}
	var out []MinuteRec
	bms := bucket.Milliseconds()
	var cur *MinuteRec
	var cnt, inCnt float64
	flush := func() {
		if cur == nil {
			return
		}
		cur.OutAvg /= cnt
		cur.LoadAvg /= cnt
		cur.CellAvg /= cnt
		cur.TempAvg /= cnt
		cur.WAvg /= cnt
		if inCnt > 0 {
			cur.InAvg /= inCnt
			cur.FreqAvg /= inCnt
		}
		out = append(out, *cur)
	}
	for _, r := range recs {
		b := r.T - r.T%bms
		if cur == nil || cur.T != b {
			flush()
			cur = &MinuteRec{T: b}
			cnt, inCnt = 0, 0
		}
		cnt++
		cur.N += r.N
		if r.InAvg > 50 {
			inCnt++
			cur.InAvg += r.InAvg
			cur.FreqAvg += r.FreqAvg
			if cur.InMin == 0 || (r.InMin > 50 && r.InMin < cur.InMin) {
				cur.InMin = r.InMin
			}
			cur.InMax = math.Max(cur.InMax, r.InMax)
			if cur.FreqMin == 0 || (r.FreqMin > 0 && r.FreqMin < cur.FreqMin) {
				cur.FreqMin = r.FreqMin
			}
			cur.FreqMax = math.Max(cur.FreqMax, r.FreqMax)
		}
		cur.OutAvg += r.OutAvg
		cur.LoadAvg += r.LoadAvg
		cur.LoadMax = math.Max(cur.LoadMax, r.LoadMax)
		cur.CellAvg += r.CellAvg
		if cur.CellMin == 0 || (r.CellMin > 0 && r.CellMin < cur.CellMin) {
			cur.CellMin = r.CellMin
		}
		cur.TempAvg += r.TempAvg
		cur.WAvg += r.WAvg
		cur.Wh += r.Wh
		cur.BattSec += r.BattSec
		cur.SoC = r.SoC
	}
	flush()
	return out
}

// Günlük enerji (son N gün)
type DayEnergy struct {
	Day     string  `json:"day"`
	Wh      float64 `json:"wh"`
	BattSec float64 `json:"battSec"`
}

func (e *Engine) DailyEnergy(days int) []DayEnergy {
	var out []DayEnergy
	t := time.Now()
	for i := days - 1; i >= 0; i-- {
		d := t.AddDate(0, 0, -i).Format("2006-01-02")
		de := DayEnergy{Day: d}
		for _, r := range readMinuteFile(e.dataPath(d + ".csv")) {
			de.Wh += r.Wh
			de.BattSec += r.BattSec
		}
		out = append(out, de)
	}
	// bugünün henüz yazılmamış dakikasını canlı değerden düzelt
	e.mu.RLock()
	if len(out) > 0 {
		out[len(out)-1].Wh = e.live.TodayWh
	}
	e.mu.RUnlock()
	return out
}

func (e *Engine) Flush() {
	e.mu.Lock()
	e.agg.flush(e)
	e.agg.r.N = 0
	e.mu.Unlock()
}

// ---------- yardımcılar ----------

// trf: Türkçe ondalık (virgül)
func trf(v float64, prec int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', prec, 64), ".", ",", 1)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func fmtDur(sec float64) string {
	s := int(sec + 0.5)
	switch {
	case s < 60:
		return fmt.Sprintf("%d sn", s)
	case s < 3600:
		return fmt.Sprintf("%d dk %d sn", s/60, s%60)
	default:
		return fmt.Sprintf("%d sa %d dk", s/3600, (s%3600)/60)
	}
}
