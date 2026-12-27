//go:build windows

package services

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func openExplorerCmd(abs string, isDir bool) *exec.Cmd {
	clean := filepath.FromSlash(filepath.Clean(abs))
	escaped := strings.ReplaceAll(clean, `"`, "")
	cmd := exec.Command("explorer.exe")
	if isDir {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `explorer.exe "` + escaped + `"`,
		}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `explorer.exe /select,"` + escaped + `"`,
		}
	}
	return cmd
}
