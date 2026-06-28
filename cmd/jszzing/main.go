package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("jszzing %s\n", version)
		return
	}

	fmt.Fprintln(os.Stderr, "usage: jszzing <command>")
	fmt.Fprintln(os.Stderr, "commands: version")
	os.Exit(2)
}

