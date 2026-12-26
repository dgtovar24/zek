package main

import "golang.org/x/sys/unix"

// undumpable impide que otros procesos del mismo usuario lean la memoria.
func undumpable() { _ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }
