//go:build linux

package plataforma

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Colar no Linux (X11): põe o ditado no clipboard (xclip/xsel), manda Ctrl+V
// (Ctrl+Shift+V em terminais) com xdotool e devolve o texto anterior do
// clipboard. Digitar com `xdotool type` é o plano B.

const esperaColar = 300 * time.Millisecond

var classesTerminal = map[string]bool{
	"gnome-terminal": true, "gnome-terminal-server": true, "xfce4-terminal": true, "konsole": true,
	"tilix": true, "xterm": true, "kitty": true, "alacritty": true, "terminator": true,
	"mate-terminal": true, "lxterminal": true, "urxvt": true, "rxvt": true, "st": true,
	"wezterm": true, "foot": true, "guake": true, "tilda": true, "terminology": true,
	"qterminal": true, "sakura": true, "cool-retro-term": true, "x-terminal-emulator": true,
}

func Colar(texto string) error {
	_, err := ColarDiagnostico(texto)
	return err
}

func ColarDiagnostico(texto string) (d DiagnosticoColagem, err error) {
	t0 := time.Now()
	defer func() { d.Duracao = time.Since(t0) }()
	d.Etapa = "início"
	d.FocoAntes = FocoAtual()
	if texto == "" {
		d.Etapa = "texto vazio"
		return d, nil
	}
	if _, e := exec.LookPath("xdotool"); e != nil {
		d.Etapa = "xdotool ausente"
		return d, errors.New("xdotool não está instalado: sudo apt install xdotool")
	}
	if err = colarClipboardX11(texto, &d); err == nil {
		return d, nil
	}
	d.Fallback = "xdotool type: " + err.Error()
	d.FocoNoEnvio = FocoAtual()
	ignorarTeclasPor(3 * time.Second)
	cmd := exec.Command("xdotool", "type", "--clearmodifiers", "--delay", "1", "--file", "-")
	cmd.Stdin = strings.NewReader(texto)
	if out, e := cmd.CombinedOutput(); e != nil {
		d.Etapa = "fallback xdotool type falhou"
		return d, errors.New(strings.TrimSpace(e.Error() + ": " + string(out)))
	}
	d.EventosDigitacao = len([]rune(texto))
	d.FocoDepois = FocoAtual()
	d.Etapa = "fallback xdotool type enviado; inserção não confirmada"
	return d, nil
}

func colarClipboardX11(texto string, d *DiagnosticoColagem) error {
	d.FocoDepoisDaEspera = FocoAtual()
	// Com Ctrl/Alt ainda físicos o Ctrl+V seria outro atalho; --clearmodifiers
	// do xdotool solta os modificadores durante o envio.
	anterior, errLeitura := copiarClipboardX11()
	if errLeitura != nil {
		d.ClipboardReadError = errLeitura.Error()
	}
	if err := gravarClipboardX11(texto); err != nil {
		d.Etapa = "gravar texto no clipboard"
		return err
	}
	if lido, err := lerClipboardX11(); err != nil || lido != texto {
		d.Etapa = "verificar texto no clipboard"
		d.ClipboardReadError = "não foi possível ler de volta o texto gravado"
		return errors.New("texto não foi confirmado no clipboard")
	}
	d.ClipboardVerificado = true
	d.FocoNoEnvio = FocoAtual()
	d.Etapa = "enviar Ctrl+V"
	combinacao := "ctrl+v"
	if classesTerminal[strings.ToLower(d.FocoNoEnvio.App)] {
		combinacao = "ctrl+shift+v"
	}
	ignorarTeclasPor(1500 * time.Millisecond)
	if out, err := exec.Command("xdotool", "key", "--clearmodifiers", combinacao).CombinedOutput(); err != nil {
		if errLeitura == nil {
			if e := anterior.restaurar(); e != nil {
				d.ClipboardRestoreError = e.Error()
			}
		}
		return errors.New(strings.TrimSpace(err.Error() + ": " + string(out)))
	}
	d.EventosPaste = 4
	time.Sleep(esperaColar)
	d.FocoDepois = FocoAtual()
	// Só devolve o conteúdo anterior se o clipboard ainda é o ditado.
	if errLeitura == nil {
		if atual, err := lerClipboardX11(); err == nil && atual == texto {
			if e := anterior.restaurar(); e != nil {
				d.ClipboardRestoreError = e.Error()
			}
		}
	}
	d.Etapa = combinacao + " enviado; inserção não confirmada pelo sistema"
	return nil
}

// gravarClipboardX11 entrega o texto ao clipboard. xclip/xsel ficam vivos
// como dono da seleção, por isso o processo é solto sem esperar o fim.
func gravarClipboardX11(texto string) error {
	return gravarClipboardX11Alvo([]byte(texto), "")
}

// gravarClipboardX11Alvo grava bytes no clipboard com o alvo (tipo MIME) dado;
// alvo vazio é texto.
func gravarClipboardX11Alvo(dados []byte, alvo string) error {
	var cmd *exec.Cmd
	switch {
	case existe("xclip"):
		args := []string{"-selection", "clipboard", "-i"}
		if alvo != "" {
			args = append([]string{"-t", alvo}, args...)
		}
		cmd = exec.Command("xclip", args...)
	case existe("xsel") && alvo == "":
		cmd = exec.Command("xsel", "--clipboard", "--input")
	default:
		return errors.New("instale xclip: sudo apt install xclip")
	}
	cmd.Stdin = bytes.NewReader(dados)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	time.Sleep(40 * time.Millisecond)
	return nil
}

func lerClipboardX11() (string, error) {
	var cmd *exec.Cmd
	switch {
	case existe("xclip"):
		cmd = exec.Command("xclip", "-selection", "clipboard", "-o")
	case existe("xsel"):
		cmd = exec.Command("xsel", "--clipboard", "--output")
	default:
		return "", errors.New("xclip/xsel não instalado")
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return "", errors.New(strings.TrimSpace(err.Error() + ": " + stderr.String()))
		}
		return out.String(), nil
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		return "", errors.New("tempo esgotado lendo o clipboard")
	}
}

func existe(nome string) bool {
	_, err := exec.LookPath(nome)
	return err == nil
}

// copiaClipboardX11 é o conteúdo anterior do clipboard. O xclip só serve um
// alvo por processo, então guarda-se um: imagem PNG se houver, senão texto.
// Outros formatos (HTML, lista de arquivos) não voltam.
type copiaClipboardX11 struct {
	alvo  string // "" = texto
	dados []byte
}

func (c copiaClipboardX11) restaurar() error {
	return gravarClipboardX11Alvo(c.dados, c.alvo)
}

const maxCopiaClipboardX11 = 64 << 20

func copiarClipboardX11() (copiaClipboardX11, error) {
	if existe("xclip") {
		if alvos, err := saidaComTempo(exec.Command("xclip", "-selection", "clipboard", "-t", "TARGETS", "-o")); err == nil {
			for _, a := range strings.Fields(string(alvos)) {
				if a == "image/png" {
					img, err := saidaComTempo(exec.Command("xclip", "-selection", "clipboard", "-t", "image/png", "-o"))
					if err != nil {
						return copiaClipboardX11{}, err
					}
					if len(img) > maxCopiaClipboardX11 {
						return copiaClipboardX11{}, errors.New("clipboard grande demais para copiar")
					}
					return copiaClipboardX11{alvo: "image/png", dados: img}, nil
				}
			}
		}
	}
	texto, err := lerClipboardX11()
	if err != nil {
		return copiaClipboardX11{}, err
	}
	return copiaClipboardX11{dados: []byte(texto)}, nil
}

func saidaComTempo(cmd *exec.Cmd) ([]byte, error) {
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return nil, errors.New(strings.TrimSpace(err.Error() + ": " + stderr.String()))
		}
		return out.Bytes(), nil
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		return nil, errors.New("tempo esgotado lendo o clipboard")
	}
}
