//go:build linux

package plataforma

import (
	"os/exec"
	"strconv"
	"strings"
)

// FocoAtual registra só a classe da janela ativa e o PID (xdotool), sem título.
func FocoAtual() FocoSnapshot {
	f := FocoSnapshot{}
	if _, err := exec.LookPath("xdotool"); err != nil {
		f.MetadataError = "xdotool não instalado"
		return f
	}
	f.App = strings.TrimSpace(saida("xdotool", "getactivewindow", "getwindowclassname"))
	if pid, err := strconv.Atoi(strings.TrimSpace(saida("xdotool", "getactivewindow", "getwindowpid"))); err == nil {
		f.PID = int32(pid)
	}
	if f.App == "" {
		f.MetadataError = "sem janela ativa"
	}
	return f
}

func saida(nome string, args ...string) string {
	out, err := exec.Command(nome, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}
