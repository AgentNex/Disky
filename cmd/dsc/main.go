// Command dsc is Disky, a terminal disk space manager for Termux and desktop
// systems.
package main

import (
	"os"

	"github.com/AgentNex/Disky/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
