package main

import (
	"io"
	"os"

	"github.com/avitamin/gopherspass/internal/buildinfo"
	"github.com/avitamin/gopherspass/internal/client"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	runner := client.NewCommandRunner(client.CommandRunnerConfig{
		Stdin:     os.Stdin,
		Stdout:    stdout,
		Stderr:    stderr,
		Version:   buildinfo.Version,
		BuildDate: buildinfo.BuildDate,
	})

	return runner.Run(args)
}
