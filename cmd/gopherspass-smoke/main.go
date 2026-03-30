package main

import (
	"os"

	"github.com/avitamin/gopherspass/internal/smoke"
)

func main() {
	os.Exit(smoke.Main(os.Args[1:], os.Stdout, os.Stderr))
}
