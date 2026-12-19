package main

import (
	"os"

	"mihomoctl/internal/cmd"
	"mihomoctl/internal/daemon"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "daemon" {
		os.Exit(daemon.Main(os.Args[2:]))
	}
	os.Exit(cmd.Run(os.Args[1:]))
}
