//go:build windows

package updater

import (
	"os/exec"
	"syscall"
)

// hideWindow evita que a compilação abra janelas de console na frente do
// usuário.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
