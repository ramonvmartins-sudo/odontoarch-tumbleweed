//go:build !windows && !linux

package whatsapp

import (
	"errors"
	"os/exec"
)

func hideWindow(cmd *exec.Cmd) {}

func bindToParent(cmd *exec.Cmd) {}

func listProcesses() ([]procInfo, error) {
	return nil, errors.New("listar processos não é suportado neste sistema")
}

func killPID(pid int) error {
	return errors.New("encerrar processo não é suportado neste sistema")
}
