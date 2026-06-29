package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/davi-1337/jszzing/internal/coverage"
	"github.com/davi-1337/jszzing/internal/executor"
	"github.com/davi-1337/jszzing/internal/profile"
)

func checkV8(args []string) error {
	fs := flag.NewFlagSet("check-v8", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	profilePath := fs.String("profile", "profiles/v8.yaml", "profile path")
	target := fs.String("target", "", "REPRL-enabled d8 path")
	workDir := fs.String("workdir", "work/check-v8", "working directory")
	crashID := fs.Int("crash-id", 0, "FUZZILLI_CRASH id to trigger")
	timeoutMS := fs.Int("timeout-ms", 5000, "per-probe timeout; values below the profile timeout use the profile timeout")
	skipCrash := fs.Bool("skip-crash", false, "skip the intentional crash probe")
	noCoverage := fs.Bool("no-coverage", false, "skip sanitizer coverage shared-memory check")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *target == "" {
		return fmt.Errorf("target is required")
	}
	p, err := profile.Load(*profilePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*workDir, 0o755); err != nil {
		return err
	}
	timeout := p.Target.TimeoutMS
	if *timeoutMS > timeout {
		timeout = *timeoutMS
	}

	env := copyStringMap(p.Target.Env)
	var covMap *coverage.Bitmap
	if !*noCoverage && p.Coverage.Mode == profile.CoverageSanitizerPCGuard {
		covMap, err = coverage.NewBitmap(p.Coverage.SHMSize)
		if err != nil {
			return err
		}
		defer covMap.Close()
		for key, value := range covMap.Env() {
			env[key] = value
		}
	}

	runner, err := executor.NewREPRL(executor.Options{
		Target:             *target,
		Args:               p.Target.Argv,
		Env:                env,
		WorkDir:            filepath.Join(*workDir, "reprl"),
		Timeout:            time.Duration(timeout) * time.Millisecond,
		MaxExecsPerProcess: p.Target.MaxExecsPerProcess,
	})
	if err != nil {
		return err
	}
	defer runner.Close()

	ctx := context.Background()
	printResult, err := runner.Run(ctx, "fuzzilli('FUZZILLI_PRINT', 'jszzing-check')")
	if err != nil {
		return err
	}
	if printResult.Outcome != executor.OutcomeSucceeded {
		return fmt.Errorf("FUZZILLI_PRINT outcome=%s status=%d signal=%d stderr=%q", printResult.Outcome, printResult.Status, printResult.Signal, printResult.Stderr)
	}
	if strings.TrimSpace(printResult.Fuzzout) == "" {
		return fmt.Errorf("FUZZILLI_PRINT produced empty fuzzout")
	}
	fmt.Printf("ok print fuzzout=%q\n", strings.TrimSpace(printResult.Fuzzout))

	if covMap != nil {
		if err := covMap.FinishInitialization(true); err != nil {
			return err
		}
		covResult := covMap.Evaluate()
		if covResult.HitEdges == 0 {
			return fmt.Errorf("coverage initialized with %d edges but no edge bits were hit", covMap.NumEdges())
		}
		fmt.Printf("ok coverage edges=%d hit=%d new=%d shm=%s\n", covMap.NumEdges(), covResult.HitEdges, len(covResult.NewEdges), covMap.Name())
		covMap.Clear()
	}

	failResult, err := runner.Run(ctx, "throw 'jszzing-check-failure';")
	if err != nil {
		return err
	}
	if failResult.Outcome != executor.OutcomeFailed {
		return fmt.Errorf("throw probe outcome=%s, want failed", failResult.Outcome)
	}
	fmt.Println("ok failure detection")

	if err := expectSuccess(ctx, runner, "globalThis.__jszzing_state = 1337; Object.prototype.__jszzing_proto = 1;"); err != nil {
		return fmt.Errorf("state setup: %w", err)
	}
	if err := expectSuccess(ctx, runner, "if (typeof globalThis.__jszzing_state !== 'undefined') throw 'state leak'; if (typeof ({}).__jszzing_proto !== 'undefined') throw 'proto leak';"); err != nil {
		return fmt.Errorf("state reset: %w", err)
	}
	fmt.Println("ok reprl reset")

	if !*skipCrash {
		crashResult, err := runner.Run(ctx, fmt.Sprintf("fuzzilli('FUZZILLI_CRASH', %d)", *crashID))
		if err != nil {
			return err
		}
		if crashResult.Outcome != executor.OutcomeCrashed {
			return fmt.Errorf("FUZZILLI_CRASH outcome=%s status=%d signal=%d stderr=%q", crashResult.Outcome, crashResult.Status, crashResult.Signal, crashResult.Stderr)
		}
		fmt.Printf("ok intentional crash signal=%d\n", crashResult.Signal)
		if err := expectSuccess(ctx, runner, "fuzzilli('FUZZILLI_PRINT', 'post-crash')"); err != nil {
			return fmt.Errorf("post-crash respawn: %w", err)
		}
		fmt.Println("ok respawn after crash")
	}

	fmt.Println("v8 fuzzilli instrumentation ok")
	return nil
}

func expectSuccess(ctx context.Context, runner *executor.Runner, source string) error {
	result, err := runner.Run(ctx, source)
	if err != nil {
		return err
	}
	if result.Outcome != executor.OutcomeSucceeded {
		return fmt.Errorf("outcome=%s status=%d signal=%d stderr=%q", result.Outcome, result.Status, result.Signal, result.Stderr)
	}
	return nil
}

func copyStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
