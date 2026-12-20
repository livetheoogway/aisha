// Package shell embeds the shell integration scripts.
package shell

import (
	"embed"
	"fmt"
	"strings"
)

//go:embed aisha.*
var scripts embed.FS

// Script returns the integration script for a shell, bound to socket.
func Script(name, socket string) (string, error) {
	b, err := scripts.ReadFile("aisha." + name)
	if err != nil {
		return "", fmt.Errorf("unsupported shell %q (supported: zsh, bash, fish)", name)
	}
	return strings.ReplaceAll(string(b), "__AISHA_SOCK__", quote(socket)), nil
}

// quote single-quotes s for POSIX-like shells.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
