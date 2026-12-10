//go:build windows
// +build windows

package signals

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/windows"
)

// convert a signal name to signal
func ToSignal(signalName string) (os.Signal, error) {
	switch signalName {
	case "HUP":
		return syscall.SIGHUP, nil
	case "INT":
		return syscall.SIGINT, nil
	case "QUIT":
		return syscall.SIGQUIT, nil
	case "KILL":
		return syscall.SIGKILL, nil
	case "USR1":
		log.Warn("signal USR1 is not supported in windows")
		return nil, errors.New("signal USR1 is not supported in windows")
	case "USR2":
		log.Warn("signal USR2 is not supported in windows")
		return nil, errors.New("signal USR2 is not supported in windows")
	default:
		return syscall.SIGTERM, nil

	}

}

// Kill stops a process, trying each signal in turn and waiting up to
// stopWaitSecs after each for the process to exit.
//
// Windows has no signals, so every signal but KILL is sent as CTRL_BREAK_EVENT
// to the process group the program was started in (see setDeathsig): a console
// program can handle it and exit cleanly (Node.js, for one, raises SIGBREAK),
// and the event reaches the program's own child processes in that group too.
// KILL terminates the process and its child processes.
//
// This uses the Windows API rather than taskkill.exe, which Windows Nano Server
// (the base of most Windows containers) does not have.
//
// Args:
//
//	process - the process
//	sigs - the signals
//	sigChildren - ignored: CTRL_BREAK_EVENT reaches the whole group, and KILL
//	              always terminates the child processes, as taskkill /T did
func Kill(process *os.Process, sigs []string, sigChildren bool, stopWaitSecs int) error {
	pid := uint32(process.Pid)
	if waitForExit(pid, 0) {
		return nil // already exited
	}
	for _, sig := range sigs {
		if sig == "KILL" {
			if err := terminateTree(pid); err != nil {
				log.WithFields(log.Fields{"pid": pid}).Warnf("cannot terminate the process: %v", err)
				continue
			}
		} else if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, pid); err != nil {
			log.WithFields(log.Fields{"pid": pid, "signal": sig}).Warnf("cannot send CTRL_BREAK_EVENT: %v", err)
			continue
		}
		if waitForExit(pid, stopWaitSecs) {
			return nil
		}
	}

	return fmt.Errorf("failed to kill process %d after %d seconds", pid, stopWaitSecs)
}

// waitForExit reports whether the process has exited within seconds.
func waitForExit(pid uint32, seconds int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		// No process with that id any more: it has exited.
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	event, err := windows.WaitForSingleObject(h, uint32(seconds)*1000)
	return err == nil && event == windows.WAIT_OBJECT_0
}

// terminateTree terminates a process and all of its descendants, the
// descendants first.
func terminateTree(pid uint32) error {
	descendants, err := findDescendants(pid)
	if err != nil {
		log.WithFields(log.Fields{"pid": pid}).Warnf("cannot list the child processes: %v", err)
	}
	for i := len(descendants) - 1; i >= 0; i-- {
		_ = terminate(descendants[i])
	}
	return terminate(pid)
}

func terminate(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil // already gone
		}
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// findDescendants returns the processes below pid, parents before their children.
// A process is only taken as a child when it started after its parent: the
// parent id Windows records can belong to an earlier process that has exited
// and whose id has since been given to another.
func findDescendants(pid uint32) ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)

	children := make(map[uint32][]uint32)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ProcessID != entry.ParentProcessID {
			children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}

	var result []uint32
	var visit func(parent uint32, parentStart int64)
	visit = func(parent uint32, parentStart int64) {
		for _, child := range children[parent] {
			start, ok := startTime(child)
			if !ok || start < parentStart {
				continue
			}
			result = append(result, child)
			visit(child, start)
		}
	}
	if start, ok := startTime(pid); ok {
		visit(pid, start)
	}
	return result, nil
}

// startTime returns when a process started, in 100-nanosecond intervals.
func startTime(pid uint32) (int64, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0, false
	}
	return int64(creation.HighDateTime)<<32 | int64(creation.LowDateTime), true
}
