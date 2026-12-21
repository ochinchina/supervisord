package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A program whose section changes must be recreated by Reload with the new
// settings rather than dropped.
func TestReloadRecreatesChangedProgram(t *testing.T) {
	confFile := filepath.Join(t.TempDir(), "supervisord.conf")
	writeConf := func(command string) {
		t.Helper()
		conf := "[program:demo]\ncommand = " + command + "\nautostart = false\n"
		if err := os.WriteFile(confFile, []byte(conf), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeConf("sleep 60")
	s := NewSupervisor(confFile)
	if err := s.Reload(RestartAll); err != nil {
		t.Fatal(err)
	}

	writeConf("sleep 120")
	if err := s.Reload(RestartAll); err != nil {
		t.Fatal(err)
	}

	if _, ok := s.GetConfig().GetEntry("demo"); !ok {
		t.Error("demo was removed from the active config")
	}
	proc := s.procMgr.Find("demo")
	if proc == nil {
		t.Fatal("demo was not recreated after reload")
	}
	if got := proc.GetConfig().GetString("command", ""); got != "sleep 120" {
		t.Errorf("command = %q, want %q", got, "sleep 120")
	}
}
