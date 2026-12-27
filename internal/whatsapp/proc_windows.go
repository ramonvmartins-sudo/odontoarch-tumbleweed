//go:build windows

package whatsapp

import (
	"os/exec"
	"syscall"
)

// hideWindow roda o sidecar em segundo plano: ele é um executável de
// console e, sem isso, abre uma janela preta na frente do usuário. A saída
// dele continua indo para o log pelos pipes de stdout/stderr.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
