//go:build linux

package atualizacao

func assetNome(arch string) string {
	switch arch {
	case "amd64":
		return "barroso-wispr-linux-amd64"
	case "arm64":
		return "barroso-wispr-linux-arm64"
	default:
		return ""
	}
}

func updateTempPattern() string { return "wispr-update-*" }
