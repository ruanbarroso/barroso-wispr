//go:build linux

package atualizacao

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ruanbarroso/barroso-wispr/internal/config"
)

// executavelInstalado é o nome que o instalador (internal/instalacao) usa em
// ~/.local/bin. Duplicado aqui para o atualizador não depender do instalador.
const executavelInstalado = "barroso-wispr"

// CaminhoPronto devolve o arquivo que este processo deve criar quando estiver
// pronto, se ele foi iniciado pelo auxiliar de atualização. Vem do ambiente
// e só vale um caminho .wispr-ready-* em Home/update.
func CaminhoPronto() string {
	p := os.Getenv(envPronto)
	if p != "" {
		_ = os.Unsetenv(envPronto)
	}
	if p == "" || !caminhoProntoValido(p) {
		return ""
	}
	return p
}

func caminhoProntoValido(p string) bool {
	dir := filepath.Join(config.Home(), "update")
	return filepath.IsAbs(p) && filepath.Clean(p) == p && filepath.Dir(p) == filepath.Clean(dir) &&
		strings.HasPrefix(filepath.Base(p), ".wispr-ready-")
}

// validarAlvo exige o executável instalado: caminho absoluto e limpo, arquivo
// regular (sem symlink) chamado barroso-wispr.
func validarAlvo(target string) error {
	if !filepath.IsAbs(target) || filepath.Clean(target) != target {
		return errors.New("executável alvo inválido")
	}
	if filepath.Base(target) != executavelInstalado {
		return errors.New("executável alvo não se chama " + executavelInstalado + " (instale com --install)")
	}
	fi, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errors.New("executável alvo não é arquivo regular")
	}
	return nil
}

// backupDir fica ao lado do executável (mesmo volume, rename atômico).
func backupDir(target string) string {
	return filepath.Join(filepath.Dir(target), ".barroso-wispr-backups")
}

// prepararAuxiliar: no Linux o auxiliar roda do próprio executável instalado;
// renomear o arquivo de um processo em execução é permitido.
func prepararAuxiliar(exe, _ string) (string, func(), error) {
	return exe, func() {}, nil
}

func desacoplar(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// waitForProcess confirma que o PID existe, sinaliza o ack e espera o app
// antigo sair, sondando com kill(pid, 0).
func waitForProcess(pid int, ack string) bool {
	if pid < 1 || pid == os.Getpid() || !processoVivo(pid) {
		return false
	}
	if err := os.WriteFile(ack, []byte("ready"), 0o600); err != nil {
		return false
	}
	for processoVivo(pid) {
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

func processoVivo(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func posInstalar(string) error { return nil }

func relancar(cfg handoff) (instancia, error) {
	cmd, err := launch(cfg.Target, cfg.Args, cfg.Dir, withEnv(os.Environ(), envPronto, cfg.Ready))
	if err != nil {
		return instancia{}, err
	}
	return instanciaDe(cmd), nil
}

func relancarAntigo(cfg handoff) {
	_, _ = launch(cfg.Target, cfg.Args, cfg.Dir, os.Environ())
}

func limparPronto(cfg handoff) { _ = os.Remove(cfg.Ready) }
