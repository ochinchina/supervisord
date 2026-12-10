//go:build windows
// +build windows

package main

import (
	"os"
	"os/signal"
	"syscall"

	log "github.com/sirupsen/logrus"
)

// stopOnShutdown stops all programs and exits when Windows ends supervisord:
// on system shutdown, on logoff, when its console is closed, and in a Windows
// container on `docker stop`, which sends CTRL_SHUTDOWN_EVENT.
//
// Go delivers those console events as SIGTERM. kardianos/service only waits for
// os.Interrupt (Ctrl+C, Ctrl+Break) when supervisord does not run as a Windows
// service, so without this supervisord was ended at once and its programs were
// left running until Windows killed them. While a SIGTERM is being handled, Go
// keeps the console control handler from returning, so Windows does not end
// supervisord before the programs have stopped.
func stopOnShutdown(prg *program) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	go func() {
		<-sigs
		log.Info("Windows is ending supervisord (shutdown, logoff, console closed or docker stop); stopping all programs")
		_ = prg.Stop(nil)
		os.Exit(0)
	}()
}
