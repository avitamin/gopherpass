package main

import (
	"fmt"
	"io"
	"os"

	"github.com/avitamin/gopherspass/internal/buildinfo"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "version", "-version", "--version":
			fmt.Fprint(stdout, buildinfo.Text())
			return 0
		case "help", "-h", "--help":
			printUsage(stdout)
			return 0
		}
	}

	fmt.Fprintln(stderr, "gopherspass-server bootstrap is not implemented yet")
	printUsage(stderr)
	return 1
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: gopherspass-server [version]")
}
