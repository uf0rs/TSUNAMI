//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func beep() {}

// confirmInstall без GUI — сразу согласие (headless-среда).
func confirmInstall() bool { return true }

func installDir() string {
	return filepath.Join(os.Getenv("APPDATA"), "StressForge", "agent")
}

func installedExe() string { return filepath.Join(installDir(), "sf-agent.exe") }

func isInstalledPath(exe string) bool {
	e, err := filepath.Abs(exe)
	if err != nil {
		return false
	}
	d, err := filepath.Abs(installDir())
	return err == nil && filepath.Dir(e) == d
}

func installAndHandoff(orig string) error { return os.ErrPermission }

func removeAutostart() {}

func cleanupOriginal(orig string) {}

func selfDelete() {}
