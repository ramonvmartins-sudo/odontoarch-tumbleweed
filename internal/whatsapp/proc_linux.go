//go:build linux

package whatsapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// hideWindow, no Linux, não tem janela para esconder; aproveita para pedir
// ao kernel que mate o sidecar se o app morrer (Pdeathsig). O sinal vale
// para a thread que criou o filho; como o loop do sidecar não prende
// thread, na prática é o processo do app.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

func bindToParent(cmd *exec.Cmd) {}

func listProcesses() ([]procInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var procs []procInfo
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		// /proc/<pid>/stat: "pid (comm) estado ppid ..."; comm pode ter
		// espaços e parênteses, então corta depois do último ')'.
		s := string(stat)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		fields := strings.Fields(s[i+1:])
		if len(fields) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(fields[1])
		name := ""
		if exe, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe")); err == nil {
			name = filepath.Base(exe)
		}
		procs = append(procs, procInfo{PID: pid, PPID: ppid, Name: name})
	}
	return procs, nil
}

func killPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}
