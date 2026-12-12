package main

import (
	"os"

	"nvt/internal/nvt"
)

func main() {
	os.Exit(nvt.RunShim(os.Args))
}
