//go:build !windows

package services

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func openExplorerCmd(abs string, isDir bool) *exec.Cmd {
	if runtime.GOOS == "darwin" {
		if isDir {
			return exec.Command("open", abs)
		}
		return exec.Command("open", "-R", abs)
	}
	dir := abs
	if !isDir {
		dir = filepath.Dir(abs)
	}
	return exec.Command("xdg-open", dir)
}
