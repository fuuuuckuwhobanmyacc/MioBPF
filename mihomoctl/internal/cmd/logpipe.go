package cmd

import (
	"fmt"
	"io"
	"os"

	"mihomoctl/internal/logx"
)

// runLogPipe is an internal helper process. The parent connects mihomo's
// stdout/stderr to our stdin; every write crosses the rotating writer so a
// long-lived core can never grow mihomo.log past the hard cap.
func runLogPipe(args []string) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl __logpipe <log-path>")
		return 2
	}
	w, err := logx.NewWriter(args[0], logx.DefaultMaxBytes, logx.DefaultKeep)
	if err != nil {
		fmt.Fprintln(os.Stderr, "logpipe:", err)
		return 1
	}
	defer w.Close()
	if _, err := io.Copy(w, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "logpipe:", err)
		return 1
	}
	return 0
}
