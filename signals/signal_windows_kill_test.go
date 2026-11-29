//go:build windows
// +build windows

package signals

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The tests start this test binary again as the program to stop; the role says
// what it does.
const helperRoleEnv = "SUPERVISORD_SIGNALS_TEST_HELPER"

func TestHelperProcess(t *testing.T) {
	switch os.Getenv(helperRoleEnv) {
	case "":
		return // not a helper: a normal test run
	case "wait":
		select {} // until stopped
	case "exit":
		os.Exit(0)
	case "parent":
		child := helperCommand("wait")
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Println(child.Process.Pid)
		select {} // until stopped
	}
}

// helperCommand returns the helper with the given role, started the way
// supervisord starts a program: in a process group of its own.
func helperCommand(role string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), helperRoleEnv+"="+role)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	return cmd
}

// hasConsole reports whether this process is attached to a console, which
// GenerateConsoleCtrlEvent needs.
func hasConsole() bool {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	var pids [1]uint32
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&pids[0])), 1)
	return n > 0
}

func TestKill_CtrlBreakStopsTheProgram(t *testing.T) {
	if !hasConsole() {
		t.Skip("no console attached: CTRL_BREAK_EVENT needs one")
	}
	cmd := helperCommand("wait")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()

	if err := Kill(cmd.Process, []string{"TERM"}, false, 10); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("TERM (CTRL_BREAK_EVENT) did not stop the program: %v", err)
	}
	<-waited
}

func TestKill_KillEndsTheProgramAndItsChildren(t *testing.T) {
	cmd := helperCommand("parent")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("no child pid from the helper: %v", err)
	}
	childPid, err := strconv.ParseUint(strings.TrimSpace(line), 10, 32)
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("bad child pid %q: %v", line, err)
	}
	defer terminate(uint32(childPid)) // only matters when the test fails
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()

	if err := Kill(cmd.Process, []string{"KILL"}, false, 10); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("KILL did not end the program: %v", err)
	}
	<-waited
	if !waitForExit(uint32(childPid), 10) {
		t.Fatalf("the program's child process %d is still running", childPid)
	}
}

func TestKill_ExitedProgramCountsAsStopped(t *testing.T) {
	cmd := helperCommand("exit")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Until Wait, cmd.Process keeps a handle open, so Windows cannot give the
	// exited program's id to another process.
	if !waitForExit(uint32(cmd.Process.Pid), 10) {
		_ = cmd.Process.Kill()
		t.Fatal("the helper did not exit")
	}
	if err := Kill(cmd.Process, []string{"TERM"}, false, 1); err != nil {
		t.Errorf("expected nil for a program that has already exited, got %v", err)
	}
	_ = cmd.Wait()
}
