//go:build linux

package main

import (
	"os"
	"os/exec"

	"golang.org/x/sys/unix"

	"github.com/ruanbarroso/barroso-wispr/internal/config"
)

// Apps iniciados pelo autostart do desktop não herdam o ambiente do shell:
// a chave vem de ~/.barroso-wispr/env (gravado pelo --install).
func init() { config.CarregarArquivoEnv() }

func mostrarMensagem(titulo, mensagem string) {
	// Em um terminal o erro já saiu no stderr.
	if _, err := unix.IoctlGetTermios(int(os.Stderr.Fd()), unix.TCGETS); err == nil {
		return
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		_ = exec.Command(p, "--error", "--title", titulo, "--no-markup", "--text", mensagem).Run()
		return
	}
	if p, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command(p, titulo, mensagem).Run()
	}
}
