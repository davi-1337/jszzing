package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/davi-1337/jszzing/internal/generator"
	"github.com/davi-1337/jszzing/internal/ir"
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
	case "gen":
		if err := generate(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "gen: %v\n", err)
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func generate(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	profilePath := fs.String("profile", "profiles/v8.yaml", "profile path")
	count := fs.Int("count", 1, "number of programs")
	seed := fs.Int64("seed", 1, "base random seed")
	minStmts := fs.Int("min-stmts", 10, "minimum generated statements")
	maxStmts := fs.Int("max-stmts", 32, "maximum generated statements")
	noV8Native := fs.Bool("no-v8-native", false, "avoid V8 native syntax intrinsics")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *count <= 0 {
		return fmt.Errorf("count must be positive")
	}
	p, err := profile.Load(*profilePath)
	if err != nil {
		return err
	}
	lifter := ir.NewLifter()
	for i := 0; i < *count; i++ {
		g := generator.New(generator.Options{
			Seed:       *seed + int64(i),
			MinStmts:   *minStmts,
			MaxStmts:   *maxStmts,
			Profile:    p,
			NoV8Native: *noV8Native,
		})
		if i > 0 {
			fmt.Println()
		}
		fmt.Print(lifter.Lift(g.Generate()))
	}
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: jszzing <command>")
	fmt.Fprintln(os.Stderr, "commands: version, validate-profile, gen")
}
