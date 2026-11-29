//go:build windows
// +build windows

package process

import (
	"syscall"
)

// setDeathsig starts the program in a process group of its own. Windows has no
// parent-death signal; the group is what lets signals.Kill send the program
// CTRL_BREAK_EVENT without that event also reaching supervisord or the other
// programs sharing its console.
func setDeathsig(sysProcAttr *syscall.SysProcAttr) {
	sysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}
