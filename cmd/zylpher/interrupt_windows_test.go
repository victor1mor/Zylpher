package main

import (
	"os"
	"os/exec"
	"syscall"
)

// allowInterrupt gives the child its own group, so the interrupt does not reach the test.
func allowInterrupt(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func interrupt(process *os.Process) error {
	send := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	if ok, _, err := send.Call(syscall.CTRL_BREAK_EVENT, uintptr(process.Pid)); ok == 0 {
		return err
	}
	return nil
}
