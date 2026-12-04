//go:build !windows

package main

func enableVT() bool           { return true }
func setConsoleTitle(t string) {}
func enableTUIInput() bool     { return false }
func disableTUIInput()         {}
func beep()                    {}
