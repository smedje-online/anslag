package main

import (
	"os"

	"github.com/smedje-online/anslag/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
