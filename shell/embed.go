// Package shell embeds the shell integration scripts.
package shell

import (
	"embed"
	"fmt"
)

//go:embed aisha.*
var scripts embed.FS

// Script returns the integration script for a shell.
func Script(name string) (string, error) {
	b, err := scripts.ReadFile("aisha." + name)
	if err != nil {
		return "", fmt.Errorf("unsupported shell %q (supported: zsh)", name)
	}
	return string(b), nil
}
