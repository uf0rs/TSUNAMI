//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode  = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode  = kernel32.NewProc("SetConsoleMode")
	procGetStdHandle    = kernel32.NewProc("GetStdHandle")
	procSetConsoleTitle = kernel32.NewProc("SetConsoleTitleW")
	procSetConsoleCP    = kernel32.NewProc("SetConsoleCP")
	procSetConsoleOutCP = kernel32.NewProc("SetConsoleOutputCP")
	user32              = syscall.NewLazyDLL("user32.dll")
	procMessageBeep     = user32.NewProc("MessageBeep")

	oldInputMode uint32
	inputHandle  uintptr
	inputModeSet bool
)

const (
	stdInputHandle         = 0xFFFFFFF6 // -10
	enableEchoInput        = 0x0004
	enableLineInput        = 0x0002
	enableMouseInput       = 0x0010
	enableVirtualTermInput = 0x0200
)

// enableTUIInput переключает ввод консоли в сырой VT-режим:
// без echo и построчного режима — события мыши и символы приходят как байты.
func enableTUIInput() bool {
	h, _, _ := procGetStdHandle.Call(stdInputHandle)
	inputHandle = h
	var mode uint32
	if r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode))); r == 0 {
		return false
	}
	oldInputMode = mode
	m := mode | enableVirtualTermInput | enableMouseInput
	m &^= enableLineInput | enableEchoInput
	if r, _, _ := procSetConsoleMode.Call(h, uintptr(m)); r == 0 {
		return false
	}
	inputModeSet = true
	return true
}

// disableTUIInput возвращает исходный режим ввода.
func disableTUIInput() {
	if inputModeSet && inputHandle != 0 {
		procSetConsoleMode.Call(inputHandle, uintptr(oldInputMode))
		inputModeSet = false
	}
}

// beep — короткий звук «тынь» (новый ПК, тест завершён).
func beep() {
	procMessageBeep.Call(0) // MB_OK
}

// enableVT включает ANSI-цвета и UTF-8 в консоли Windows.
func enableVT() bool {
	// UTF-8 для ввода/вывода, чтобы кирилица не ломалась в старых консолях
	procSetConsoleCP.Call(65001)
	procSetConsoleOutCP.Call(65001)

	const stdOutputHandle = 0xFFFFFFF5 // -11
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	var mode uint32
	r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode)))
	if r == 0 {
		return false
	}
	// ENABLE_VIRTUAL_TERMINAL_PROCESSING
	r2, _, _ := procSetConsoleMode.Call(h, uintptr(mode|0x0004))
	return r2 != 0
}

func setConsoleTitle(t string) {
	p, _ := syscall.UTF16PtrFromString(t)
	procSetConsoleTitle.Call(uintptr(unsafe.Pointer(p)))
}
