package main

import (
	"os"

	"mihomoctl/internal/cmd"
)

func main() {
	os.Exit(cmd.Run(os.Args[1:]))
}
