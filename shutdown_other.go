//go:build !windows
// +build !windows

package main

// stopOnShutdown is needed on Windows only (see shutdown_windows.go); elsewhere
// kardianos/service already stops the programs on SIGTERM.
func stopOnShutdown(_ *program) {}
