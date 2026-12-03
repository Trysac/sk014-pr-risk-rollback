package main

import (
	"os"

	"github.com/Trysac/sk014-pr-risk-rollback"
)

func main() {
	os.Exit(prriskrollback.RunCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
