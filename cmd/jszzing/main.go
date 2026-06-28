package main

import (
	"fmt"
	"os"

	"github.com/davi-1337/jszzing/internal/profile"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "version":
		fmt.Printf("jszzing %s\n", version)
	case "validate-profile":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: jszzing validate-profile <profile.yaml>")
			os.Exit(2)
		}
		p, err := profile.Load(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid profile: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("profile %q ok: domain=%s coverage=%s timeout=%dms\n", p.Name, p.Campaign.Domain, p.Coverage.Mode, p.Target.TimeoutMS)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: jszzing <command>")
	fmt.Fprintln(os.Stderr, "commands: version, validate-profile")
}
