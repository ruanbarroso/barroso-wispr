//go:build linux

package main

import "errors"

func simularAtalho(string) error {
	return errors.New("--simular-atalho não é suportado no Linux")
}
