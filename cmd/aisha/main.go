// Command aisha turns free text into a shell command typed into the prompt.
package main

import (
	"fmt"
	"os"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println(version)
		return 0
	default:
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: aisha <command>

  ask <text>    print a shell command for <text>
  init <shell>  print shell integration (zsh)
  version       print version
`)
}
