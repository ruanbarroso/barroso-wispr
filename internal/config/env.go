package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// ArquivoEnv é o arquivo KEY=VALUE (modo 0600) em que o instalador do Linux
// guarda a chave: apps lançados pelo autostart do desktop não herdam o
// ambiente do shell.
func ArquivoEnv() string { return filepath.Join(Home(), "env") }

// LerArquivoEnv devolve os pares KEY=VALUE de ArquivoEnv; linhas vazias e
// comentários (#) são ignorados e aspas simples ou duplas são removidas.
func LerArquivoEnv() map[string]string {
	f, err := os.Open(ArquivoEnv())
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		ln = strings.TrimPrefix(ln, "export ")
		k, v, ok := strings.Cut(ln, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[strings.TrimSpace(k)] = v
	}
	return out
}

// CarregarArquivoEnv define WISPR_API_KEY a partir de ArquivoEnv quando o
// ambiente ainda não a tem.
func CarregarArquivoEnv() {
	if strings.TrimSpace(os.Getenv(EnvAPIKey)) != "" {
		return
	}
	if v := strings.TrimSpace(LerArquivoEnv()[EnvAPIKey]); v != "" {
		_ = os.Setenv(EnvAPIKey, v)
	}
}
