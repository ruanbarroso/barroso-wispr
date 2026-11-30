//go:build linux

package instalacao

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// EncerrarOutrasCopias fecha as outras cópias do app que rodam do mesmo
// executável: a que subiu por último vale. Melhor esforço.
func EncerrarOutrasCopias() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return encerrarCopiasDe(exe)
}

func encerrarCopiasDe(exe string) error {
	exe = strings.TrimSuffix(exe, " (deleted)")
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	entradas, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	self := os.Getpid()
	for _, e := range entradas {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		alvo, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if err != nil {
			continue
		}
		alvo = strings.TrimSuffix(alvo, " (deleted)")
		if alvo == exe {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	return nil
}
