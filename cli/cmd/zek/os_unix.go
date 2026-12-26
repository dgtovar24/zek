//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// harden impide que un fallo vuelque los secretos a un archivo. El programa
// ejecutado hereda el límite.
func harden() {
	_ = unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{})
	undumpable()
}

func console() (in, out *os.File, err error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	return f, f, err
}

// forwarded son las señales que se reenvían al programa. La consola ya envía
// Ctrl+C a todo el grupo, así que entonces no se repite.
func forwarded(interactive bool) []os.Signal {
	s := []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR1, syscall.SIGUSR2}
	if !interactive {
		s = append(s, syscall.SIGINT, syscall.SIGQUIT)
	}
	return s
}

var ignored = []os.Signal{syscall.SIGINT, syscall.SIGQUIT}

func status(s *exec.ExitError) int {
	if w, ok := s.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return 128 + int(w.Signal())
	}
	return s.ExitCode()
}
