//go:build linux

package plataforma

import (
	"bytes"
	"errors"
	"os/exec"
	"strconv"
)

// playPCM toca PCM s16le mono por paplay, aplay ou pw-play, o que existir.
func playPCM(pcm []byte, sampleRate int) error {
	if len(pcm) == 0 || len(pcm)%2 != 0 || sampleRate <= 0 {
		return errors.New("invalid PCM tone buffer")
	}
	taxa := strconv.Itoa(sampleRate)
	opcoes := []struct {
		nome string
		args []string
	}{
		{"paplay", []string{"--raw", "--rate=" + taxa, "--channels=1", "--format=s16le"}},
		{"aplay", []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", taxa, "-c", "1"}},
		{"pw-play", []string{"--rate", taxa, "--channels", "1", "--format", "s16", "-"}},
	}
	for _, o := range opcoes {
		caminho, err := exec.LookPath(o.nome)
		if err != nil {
			continue
		}
		cmd := exec.Command(caminho, o.args...)
		cmd.Stdin = bytes.NewReader(pcm)
		return cmd.Run()
	}
	return errors.New("nenhum reprodutor de áudio encontrado (paplay/aplay)")
}
