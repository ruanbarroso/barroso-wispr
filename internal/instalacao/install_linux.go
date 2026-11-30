//go:build linux

// Package instalacao instala o Barroso Wispr para o usuário atual no Linux:
// binário em ~/.local/bin, chave em ~/.barroso-wispr/env (0600) e início
// automático pelo autostart XDG (Cinnamon, GNOME, KDE, XFCE...). Nunca pede root.
package instalacao

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ruanbarroso/barroso-wispr/internal/config"
)

const (
	ExecutableName = "barroso-wispr"
	APIKeyEnv      = "WISPR_API_KEY"
	maxExecutable  = 256 << 20
)

var (
	ErrSudoNotAllowed = errors.New("não execute o instalador do Barroso Wispr com sudo ou como root")
	ErrAPIKeyRequired = errors.New("defina WISPR_API_KEY antes de instalar o Barroso Wispr (ex.: WISPR_API_KEY=sua-chave ./barroso-wispr-linux-amd64 --install)")
)

// Deps permite testar sem tocar a pasta pessoal real. Valores zerados usam o
// sistema.
type Deps struct {
	Source        func() (string, error)
	Home          func() (string, error)
	APIKey        func() string
	RunningAsRoot func() bool
	// Iniciar sobe a cópia instalada; nil usa o padrão (processo desacoplado).
	Iniciar func(exe, chave string) error
	Aviso   io.Writer
}

// Install copia o executável, grava a chave e o autostart e inicia o app.
func Install(deps Deps) error {
	root := deps.RunningAsRoot
	if root == nil {
		root = func() bool { return os.Geteuid() == 0 || os.Geteuid() != os.Getuid() }
	}
	if root() {
		return ErrSudoNotAllowed
	}
	aviso := deps.Aviso
	if aviso == nil {
		aviso = os.Stderr
	}
	sourceFn := deps.Source
	if sourceFn == nil {
		sourceFn = os.Executable
	}
	source, err := sourceFn()
	if err != nil {
		return fmt.Errorf("localizar o executável do instalador: %w", err)
	}
	homeFn := deps.Home
	if homeFn == nil {
		homeFn = os.UserHomeDir
	}
	home, err := homeFn()
	if err != nil || strings.TrimSpace(home) == "" {
		return fmt.Errorf("localizar a pasta pessoal: %v", err)
	}

	keyFn := deps.APIKey
	if keyFn == nil {
		keyFn = func() string { return os.Getenv(APIKeyEnv) }
	}
	chave := strings.TrimSpace(keyFn())
	envPath := filepath.Join(home, ".barroso-wispr", "env")
	if chave == "" {
		// Reinstalação sem a variável: reaproveita a chave já gravada.
		if b, err := os.ReadFile(envPath); err == nil {
			chave = lerChave(string(b))
		}
	}
	if chave == "" {
		return ErrAPIKeyRequired
	}

	alvo := filepath.Join(home, ".local", "bin", ExecutableName)
	if err := os.MkdirAll(filepath.Dir(alvo), 0o755); err != nil {
		return fmt.Errorf("criar ~/.local/bin: %w", err)
	}
	if err := copiarExecutavel(source, alvo); err != nil {
		return fmt.Errorf("instalar o executável: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(envPath), 0o700); err != nil {
		return fmt.Errorf("criar ~/.barroso-wispr: %w", err)
	}
	if err := escreverAtomico(envPath, []byte(APIKeyEnv+"="+chave+"\n"), 0o600); err != nil {
		return fmt.Errorf("gravar a chave: %w", err)
	}

	desktop := desktopEntry(alvo)
	autostart := filepath.Join(home, ".config", "autostart", "barroso-wispr.desktop")
	menu := filepath.Join(home, ".local", "share", "applications", "barroso-wispr.desktop")
	for _, p := range []string{autostart, menu} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("criar %s: %w", filepath.Dir(p), err)
		}
		if err := escreverAtomico(p, []byte(desktop), 0o644); err != nil {
			return fmt.Errorf("gravar %s: %w", p, err)
		}
	}

	for _, l := range dependenciasFaltando() {
		fmt.Fprintln(aviso, "aviso:", l)
	}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		fmt.Fprintln(aviso, "aviso: sessão Wayland detectada; o atalho global só funciona numa sessão X11 (no Linux Mint, Cinnamon usa X11 por padrão).")
	}

	_ = encerrarCopiasDe(alvo)
	iniciar := deps.Iniciar
	if iniciar == nil {
		iniciar = iniciarDesacoplado
	}
	if err := iniciar(alvo, chave); err != nil {
		return fmt.Errorf("iniciar o app instalado: %w", err)
	}
	fmt.Fprintf(aviso, "Barroso Wispr instalado em %s e iniciado. Segure Ctrl+Alt esquerdos para ditar. Log: %s\n", alvo, filepath.Join(config.Home(), "wispr.log"))
	return nil
}

func lerChave(conteudo string) string {
	for _, ln := range strings.Split(conteudo, "\n") {
		ln = strings.TrimSpace(ln)
		if v, ok := strings.CutPrefix(ln, APIKeyEnv+"="); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// desktopEntry é o .desktop do autostart e do menu; o caminho vai entre
// aspas (a especificação XDG exige escapar espaços e aspas no Exec).
func desktopEntry(exe string) string {
	exec := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(exe) + `"`
	return "[Desktop Entry]\nType=Application\nName=Barroso Wispr\nComment=Ditado por voz ao vivo\nExec=" + exec +
		"\nTerminal=false\nCategories=Utility;\nX-GNOME-Autostart-enabled=true\n"
}

func dependenciasFaltando() []string {
	var faltas []string
	if _, err := exec.LookPath("xdotool"); err != nil {
		faltas = append(faltas, "xdotool não encontrado (necessário para colar o texto)")
	}
	_, e1 := exec.LookPath("xclip")
	_, e2 := exec.LookPath("xsel")
	if e1 != nil && e2 != nil {
		faltas = append(faltas, "xclip não encontrado (necessário para colar o texto)")
	}
	_, a := exec.LookPath("parecord")
	_, b := exec.LookPath("pw-record")
	_, c := exec.LookPath("arecord")
	if a != nil && b != nil && c != nil {
		faltas = append(faltas, "nenhum gravador de áudio encontrado (parecord/pw-record/arecord)")
	}
	if len(faltas) > 0 {
		faltas = append(faltas, "instale com: sudo apt install xdotool xclip pulseaudio-utils")
	}
	return faltas
}

func copiarExecutavel(origem, destino string) error {
	if a, err := filepath.EvalSymlinks(origem); err == nil {
		origem = a
	}
	if d, err := filepath.EvalSymlinks(destino); err == nil && d == origem {
		return nil // já é o instalado
	}
	src, err := os.Open(origem)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(destino), ".barroso-wispr-install-*")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmp.Name())
		}
	}()
	n, err := io.Copy(tmp, io.LimitReader(src, maxExecutable+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxExecutable {
		return fmt.Errorf("tamanho do executável inválido: %d", n)
	}
	if err := tmp.Chmod(0o755); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), destino); err != nil {
		return err
	}
	ok = true
	return nil
}

func escreverAtomico(caminho string, dados []byte, modo os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(caminho), ".tmp-*")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(dados); err != nil {
		return err
	}
	if err := tmp.Chmod(modo); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), caminho); err != nil {
		return err
	}
	ok = true
	return nil
}

func iniciarDesacoplado(exe, chave string) error {
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), APIKeyEnv+"="+chave)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		defer null.Close()
		cmd.Stdin, cmd.Stdout, cmd.Stderr = null, null, null
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
