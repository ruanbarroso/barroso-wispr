//go:build linux

package plataforma

import (
	"errors"
	"io"
	"os/exec"
	"sync"
)

const (
	TaxaAmostras = 16000
	BlocoBytes   = TaxaAmostras * 2 / 10 // bloco de 100 ms, PCM s16le mono
)

// gravadores são tentados em ordem: PulseAudio (também atendido pelo
// PipeWire no Mint/Ubuntu), PipeWire nativo e ALSA.
var gravadores = []struct {
	nome string
	args []string
}{
	{"parecord", []string{"--raw", "--format=s16le", "--rate=16000", "--channels=1", "--latency-msec=50"}},
	{"pw-record", []string{"--rate", "16000", "--channels", "1", "--format", "s16", "-"}},
	{"arecord", []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", "16000", "-c", "1"}},
}

// Microfone captura do dispositivo de entrada padrão por um subprocesso que
// escreve PCM s16le 16 kHz mono no stdout (sem CGO nem biblioteca de áudio).
type Microfone struct {
	mu  sync.Mutex
	cmd *exec.Cmd
	fim chan struct{}
}

func (m *Microfone) Iniciar(bloco func([]byte)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil {
		return errors.New("microfone já está gravando")
	}
	var ultimo error
	achou := false
	for _, g := range gravadores {
		caminho, err := exec.LookPath(g.nome)
		if err != nil {
			continue
		}
		achou = true
		cmd := exec.Command(caminho, g.args...)
		saida, err := cmd.StdoutPipe()
		if err != nil {
			ultimo = err
			continue
		}
		if err := cmd.Start(); err != nil {
			ultimo = err
			continue
		}
		m.cmd = cmd
		m.fim = make(chan struct{})
		go m.ler(cmd, saida, bloco, m.fim)
		return nil
	}
	if !achou {
		return errors.New("nenhum gravador de áudio encontrado: instale com `sudo apt install pulseaudio-utils` (parecord) ou alsa-utils (arecord)")
	}
	return ultimo
}

func (m *Microfone) ler(cmd *exec.Cmd, saida io.Reader, bloco func([]byte), fim chan struct{}) {
	defer close(fim)
	buf := make([]byte, BlocoBytes)
	for {
		n, err := io.ReadFull(saida, buf)
		if n > 0 {
			b := make([]byte, n)
			copy(b, buf[:n])
			bloco(b)
		}
		if err != nil {
			break
		}
	}
	_ = cmd.Wait()
}

func (m *Microfone) Parar() {
	m.mu.Lock()
	cmd, fim := m.cmd, m.fim
	m.cmd, m.fim = nil, nil
	m.mu.Unlock()
	if cmd == nil {
		return
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	<-fim
}
