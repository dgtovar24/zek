package main

import (
	"os"
	"os/exec"
)

func harden() {} // Windows no genera volcados con memoria completa por defecto

func console() (in, out *os.File, err error) {
	if in, err = os.OpenFile("CONIN$", os.O_RDWR, 0); err != nil {
		return nil, nil, err
	}
	out, err = os.OpenFile("CONOUT$", os.O_RDWR, 0)
	return in, out, err
}

func forwarded(bool) []os.Signal { return nil }

var ignored = []os.Signal{os.Interrupt}

func status(s *exec.ExitError) int { return s.ExitCode() }
