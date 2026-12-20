package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const appVersion = "0.1.0"
const listenAddr = "127.0.0.1:17777"

func main() {
	trayOnly := flag.Bool("tray", false, "Pencere açmadan tepside başla")
	portFlag := flag.String("port", "", "Seri portu zorla (ör. COM2)")
	dirFlag := flag.String("dir", "", "Veri klasörü")
	flag.Parse()

	dir := appDataDir()
	if *dirFlag != "" {
		dir = *dirFlag
	}
	_ = os.MkdirAll(dir, 0755)
	if lf, err := os.OpenFile(filepath.Join(dir, "aegis.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err == nil {
		log.SetOutput(io.MultiWriter(lf, os.Stderr))
	}

	url := "http://" + listenAddr + "/"
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		// zaten çalışıyor: sadece pencereyi aç
		if resp, e2 := http.Get(url + "api/open"); e2 == nil {
			resp.Body.Close()
			openWindow(url)
			return
		}
		fmt.Fprintln(os.Stderr, "port 17777 kullanılamıyor:", err)
		os.Exit(1)
	}

	st := loadSettings(dir)
	if *portFlag != "" {
		s := st.get()
		s.Port = *portFlag
		_ = st.set(s)
	}
	e := newEngine(dir, st)
	e.notify = notifyToast
	startWeb(e, ln)
	go e.Run()
	log.Printf("AEGIS %s başladı, veri: %s", appVersion, dir)

	if !*trayOnly {
		go func() { time.Sleep(400 * time.Millisecond); openWindow(url) }()
	}
	runTray(e, url, func() {
		e.Flush()
		log.Printf("AEGIS kapandı")
		os.Exit(0)
	})
}
