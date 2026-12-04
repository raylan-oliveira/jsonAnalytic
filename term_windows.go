//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	k32                 = syscall.NewLazyDLL("kernel32.dll")
	pSetConsoleMode     = k32.NewProc("SetConsoleMode")
	pSetConsoleOutputCP = k32.NewProc("SetConsoleOutputCP")
	pGetCSBI            = k32.NewProc("GetConsoleScreenBufferInfo")
)

// initTerm reports whether stdout is a console and, if so, switches it to
// UTF-8 with ANSI escape processing enabled.
func initTerm() bool {
	pSetConsoleOutputCP.Call(65001)
	h := syscall.Handle(os.Stdout.Fd())
	var mode uint32
	if syscall.GetConsoleMode(h, &mode) != nil {
		return false
	}
	pSetConsoleMode.Call(uintptr(h), uintptr(mode|0x0004))
	return true
}

type coord struct{ X, Y int16 }
type smallRect struct{ L, T, R, B int16 }
type csbi struct {
	Size   coord
	Cursor coord
	Attr   uint16
	Win    smallRect
	Max    coord
}

func termWidth() int {
	var i csbi
	r, _, _ := pGetCSBI.Call(os.Stdout.Fd(), uintptr(unsafe.Pointer(&i)))
	if r == 0 {
		return 0
	}
	return int(i.Win.R-i.Win.L) + 1
}
