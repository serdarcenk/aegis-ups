//go:build !windows

package main

import (
	"os"
	"os/signal"
)

func runTray(e *Engine, url string, quit func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
	quit()
}
