//go:build windows

package whatsapp

import (
	"fmt"
	"log"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// hideWindow roda o sidecar em segundo plano: ele é um executável de
// console e, sem isso, abre uma janela preta na frente do usuário. A saída
// dele continua indo para o log pelos pipes de stdout/stderr.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

var (
	killJobOnce sync.Once
	killJob     windows.Handle
	killJobErr  error
)

// sidecarJob cria (uma vez por execução) um job object com
// KILL_ON_JOB_CLOSE. O handle fica aberto até o processo do app acabar;
// quando ele acaba, de qualquer jeito (fechar normal, crash, os.Exit,
// Gerenciador de Tarefas), o Windows fecha o handle e mata tudo o que está
// no job. Assim o sidecar não fica vivo segurando a porta 8421.
func sidecarJob() (windows.Handle, error) {
	killJobOnce.Do(func() {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			killJobErr = fmt.Errorf("criar job object: %w", err)
			return
		}
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			_ = windows.CloseHandle(job)
			killJobErr = fmt.Errorf("configurar job object: %w", err)
			return
		}
		killJob = job
	})
	return killJob, killJobErr
}

// bindToParent põe o sidecar recém-iniciado no job object. Se falhar, o
// app segue normal; só perde a garantia de matar o filho num crash (e a
// limpeza de sidecar órfão na próxima abertura cobre esse caso).
func bindToParent(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	job, err := sidecarJob()
	if err != nil {
		log.Printf("whatsapp: %v; o sidecar pode sobrar se o app fechar de repente", err)
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		log.Printf("whatsapp: abrir o processo do sidecar para o job object: %v", err)
		return
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		log.Printf("whatsapp: pôr o sidecar no job object: %v; ele pode sobrar se o app fechar de repente", err)
	}
}

func listProcesses() ([]procInfo, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}
	var procs []procInfo
	for {
		procs = append(procs, procInfo{
			PID:  int(entry.ProcessID),
			PPID: int(entry.ParentProcessID),
			Name: windows.UTF16ToString(entry.ExeFile[:]),
		})
		if err := windows.Process32Next(snap, &entry); err != nil {
			if err == windows.ERROR_NO_MORE_FILES {
				break
			}
			return procs, err
		}
	}
	return procs, nil
}

func killPID(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}
