package process

import (
	"testing"

	"github.com/ochinchina/supervisord/config"
)

var procs *Manager = NewManager()

func TestProcessMgrAdd(t *testing.T) {
	entry := &config.Entry{ConfigDir: ".", Group: "test", Name: "program:test1"}
	procs.Clear()
	procs.Add("test1", NewProcess("supervisord", entry, nil))

	if procs.Find("test1") == nil {
		t.Error("fail to add process")
	}
}

func TestProcMgrRemove(t *testing.T) {
	entry := &config.Entry{ConfigDir: ".", Group: "test", Name: "program:test1"}
	procs.Clear()
	procs.Add("test1", NewProcess("supervisord", entry, nil))
	proc := procs.Remove("test1")

	if proc == nil {
		t.Error("fail to remove process")
	}

	proc = procs.Remove("test1")
	if proc != nil {
		t.Error("fail to remove process")
	}
}
