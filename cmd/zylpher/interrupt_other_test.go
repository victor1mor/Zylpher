//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func allowInterrupt(*exec.Cmd) {}

func interrupt(process *os.Process) error { return process.Signal(os.Interrupt) }
