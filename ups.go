package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

// Megatec Q1 protokolü üzerinden konuşan UPS sürücüsü.

type Q1 struct {
	InV, InFaultV, OutV, Load, Freq, BattV, Temp float64
	Bits                                         string
}

func (q Q1) bit(i int) bool { // i: 7 (sol) … 0 (sağ)
	idx := 7 - i
	return idx >= 0 && idx < len(q.Bits) && q.Bits[idx] == '1'
}
func (q Q1) OnBattery() bool      { return q.bit(7) }
func (q Q1) BattLow() bool        { return q.bit(6) }
func (q Q1) Bypass() bool         { return q.bit(5) }
func (q Q1) Fault() bool          { return q.bit(4) }
func (q Q1) StandbyType() bool    { return q.bit(3) }
func (q Q1) Testing() bool        { return q.bit(2) }
func (q Q1) ShutdownActive() bool { return q.bit(1) }
func (q Q1) Beeper() bool         { return q.bit(0) }

func parseQ1(resp string) (Q1, error) {
	t := strings.TrimSpace(resp)
	if !strings.HasPrefix(t, "(") {
		return Q1{}, fmt.Errorf("geçersiz Q1: %q", t)
	}
	f := strings.Fields(strings.TrimPrefix(t, "("))
	if len(f) < 8 || len(f[7]) != 8 {
		return Q1{}, fmt.Errorf("eksik Q1: %q", t)
	}
	vals := make([]float64, 7)
	for i := 0; i < 7; i++ {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			v = 0 // bazı cihazlar "--.-" döndürür
		}
		vals[i] = v
	}
	for _, c := range f[7] {
		if c != '0' && c != '1' {
			return Q1{}, fmt.Errorf("bozuk durum bitleri: %q", f[7])
		}
	}
	return Q1{vals[0], vals[1], vals[2], vals[3], vals[4], vals[5], vals[6], f[7]}, nil
}

type Nominal struct {
	V, A, BattV, Hz float64
}

func parseF(resp string) (Nominal, bool) {
	t := strings.TrimPrefix(strings.TrimSpace(resp), "#")
	f := strings.Fields(t)
	if len(f) < 4 {
		return Nominal{}, false
	}
	var n Nominal
	n.V, _ = strconv.ParseFloat(f[0], 64)
	n.A, _ = strconv.ParseFloat(f[1], 64)
	n.BattV, _ = strconv.ParseFloat(f[2], 64)
	n.Hz, _ = strconv.ParseFloat(f[3], 64)
	return n, true
}

type Info struct {
	Mfr, Model, Firmware string
}

func parseI(resp string) (Info, bool) {
	t := strings.TrimRight(resp, "\r\n")
	if !strings.HasPrefix(t, "#") {
		return Info{}, false
	}
	t = t[1:] + strings.Repeat(" ", 40)
	return Info{strings.TrimSpace(t[0:15]), strings.TrimSpace(t[16:26]), strings.TrimSpace(t[27:37])}, true
}

// ---------- seri bağlantı ----------

type link struct {
	port serial.Port
	name string
}

var errBusy = errors.New("port başka bir program tarafından kullanılıyor")

func openLink(name string, baud int) (*link, error) {
	p, err := serial.Open(name, &serial.Mode{BaudRate: baud, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit})
	if err != nil {
		var pe *serial.PortError
		if errors.As(err, &pe) && pe.Code() == serial.PortBusy {
			return nil, errBusy
		}
		return nil, err
	}
	_ = p.SetDTR(true)
	_ = p.SetRTS(false)
	_ = p.SetReadTimeout(100 * time.Millisecond)
	return &link{port: p, name: name}, nil
}

func (l *link) close() { l.port.Close() }

// İzin verilen komutlar: sorgular + akü testi + bip değiştirme. Kapatma yok.
var allowedCmds = map[string]bool{"Q1": true, "F": true, "I": true, "T": true, "Q": true, "CT": true}

func (l *link) ask(cmd string, timeout time.Duration) (string, error) {
	if !allowedCmds[cmd] {
		return "", fmt.Errorf("komut engellendi: %s", cmd)
	}
	_ = l.port.ResetInputBuffer()
	if _, err := l.port.Write([]byte(cmd + "\r")); err != nil {
		return "", err
	}
	var buf []byte
	tmp := make([]byte, 128)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		n, err := l.port.Read(tmp)
		if err != nil {
			return string(buf), err
		}
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if i := strings.IndexByte(string(buf), '\r'); i >= 0 {
				return string(buf[:i+1]), nil
			}
		}
	}
	if len(buf) == 0 {
		return "", errors.New("zaman aşımı")
	}
	return string(buf), nil
}

// probe: portta Megatec UPS var mı?
func probe(name string, baud int) (*link, error) {
	l, err := openLink(name, baud)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 2; i++ {
		r, err := l.ask("Q1", 1500*time.Millisecond)
		if err == nil {
			if _, perr := parseQ1(r); perr == nil {
				return l, nil
			}
		}
	}
	l.close()
	return nil, errors.New("UPS cevap vermedi")
}

func findUPS(pref string, baud int) (*link, error) {
	if pref != "" && strings.ToLower(pref) != "auto" {
		return probe(pref, baud)
	}
	ports, _ := serial.GetPortsList()
	// COM2'yi (bilinen yer) öne al
	ordered := []string{}
	for _, p := range ports {
		if strings.EqualFold(p, "COM2") {
			ordered = append([]string{p}, ordered...)
		} else {
			ordered = append(ordered, p)
		}
	}
	var lastErr error = errors.New("seri port bulunamadı")
	sawBusy := false
	for _, p := range ordered {
		l, err := probe(p, baud)
		if err == nil {
			return l, nil
		}
		if errors.Is(err, errBusy) {
			sawBusy = true
		}
		lastErr = err
	}
	if sawBusy {
		return nil, errBusy
	}
	return nil, lastErr
}
