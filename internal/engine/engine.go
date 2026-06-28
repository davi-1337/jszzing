package engine

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/davi-1337/jszzing/internal/corpus"
	"github.com/davi-1337/jszzing/internal/coverage"
	"github.com/davi-1337/jszzing/internal/executor"
	"github.com/davi-1337/jszzing/internal/generator"
	"github.com/davi-1337/jszzing/internal/ir"
	"github.com/davi-1337/jszzing/internal/mutator"
	"github.com/davi-1337/jszzing/internal/profile"
	"github.com/davi-1337/jszzing/internal/triage"
)

type Options struct {
	Profile    *profile.Profile
	Target     string
	WorkDir    string
	Iterations int
	Seed       int64
	MinStmts   int
	MaxStmts   int
	LogEvery   int
}

type Stats struct {
	Iterations int
	Corpus     int
	NewEdges   int
	Crashes    int
	Timeouts   int
	Failures   int
	Findings   int
}

type ProgressFunc func(Stats)

func Run(ctx context.Context, options Options, progress ProgressFunc) (Stats, error) {
	if options.Profile == nil {
		return Stats{}, fmt.Errorf("profile is required")
	}
	if options.Target == "" {
		return Stats{}, fmt.Errorf("target is required")
	}
	if options.WorkDir == "" {
		options.WorkDir = "work/jszzing"
	}
	if options.Iterations <= 0 {
		options.Iterations = 1000
	}
	if options.MinStmts <= 0 {
		options.MinStmts = 12
	}
	if options.MaxStmts < options.MinStmts {
		options.MaxStmts = options.MinStmts
	}
	if options.LogEvery <= 0 {
		options.LogEvery = 100
	}
	if err := os.MkdirAll(options.WorkDir, 0o755); err != nil {
		return Stats{}, err
	}

	var covMap *coverage.Bitmap
	env := copyEnv(options.Profile.Target.Env)
	if options.Profile.Coverage.Mode == profile.CoverageSanitizerPCGuard {
		var err error
		covMap, err = coverage.NewBitmap(options.Profile.Coverage.SHMSize)
		if err != nil {
			return Stats{}, err
		}
		defer covMap.Close()
		for key, value := range covMap.Env() {
			env[key] = value
		}
	}

	runner, err := executor.NewREPRL(executor.Options{
		Target:             options.Target,
		Args:               options.Profile.Target.Argv,
		Env:                env,
		WorkDir:            filepath.Join(options.WorkDir, "reprl"),
		Timeout:            time.Duration(options.Profile.Target.TimeoutMS) * time.Millisecond,
		MaxExecsPerProcess: options.Profile.Target.MaxExecsPerProcess,
	})
	if err != nil {
		return Stats{}, err
	}
	defer runner.Close()

	corp, err := corpus.New(filepath.Join(options.WorkDir, "corpus"), options.Seed)
	if err != nil {
		return Stats{}, err
	}
	crashes, err := triage.New(filepath.Join(options.WorkDir, "crashes"))
	if err != nil {
		return Stats{}, err
	}

	rng := rand.New(rand.NewSource(options.Seed))
	lifter := ir.NewLifter()
	mut := mutator.New(options.Profile, options.Seed^0x5eed)
	var irCorpus []ir.Program
	stats := Stats{}

	for i := 0; i < options.Iterations; i++ {
		select {
		case <-ctx.Done():
			return stats, ctx.Err()
		default:
		}

		program := generateProgram(options, rng, irCorpus, mut, i)
		source := lifter.Lift(program)
		if covMap != nil && covMap.Initialized() {
			covMap.Clear()
		}
		execResult, err := runner.Run(ctx, source)
		if err != nil {
			return stats, err
		}
		if covMap != nil && !covMap.Initialized() {
			if err := covMap.FinishInitialization(true); err != nil {
				return stats, err
			}
		}

		covResult := coverage.Result{}
		if covMap != nil {
			if execResult.Outcome == executor.OutcomeCrashed {
				covResult = covMap.EvaluateCrash()
			} else {
				covResult = covMap.Evaluate()
			}
			covMap.Clear()
		} else if corp.Len() == 0 && execResult.Outcome == executor.OutcomeSucceeded {
			covResult.NewEdges = []uint32{1}
			covResult.HitEdges = 1
		}

		stats.Iterations++
		switch execResult.Outcome {
		case executor.OutcomeSucceeded:
			entry, added, err := corp.Add(source, covResult, execResult.Duration)
			if err != nil {
				return stats, err
			}
			if added {
				_ = entry
				irCorpus = append(irCorpus, program)
				stats.Corpus = corp.Len()
				stats.NewEdges += len(covResult.NewEdges)
				if finding, err := runDifferential(ctx, options, source, execResult); err != nil {
					return stats, err
				} else if finding != "" {
					diffResult := executor.Result{Outcome: executor.OutcomeFailed, Status: -1, Stderr: finding, Duration: execResult.Duration}
					if _, added, err := crashes.Save(source, diffResult, covResult); err != nil {
						return stats, err
					} else if added {
						stats.Findings++
					}
				}
			}
		case executor.OutcomeCrashed:
			if _, added, err := crashes.Save(source, execResult, covResult); err != nil {
				return stats, err
			} else if added {
				stats.Crashes++
				stats.Findings++
			}
		case executor.OutcomeTimedOut:
			stats.Timeouts++
			if options.Profile.Oracle.Timeout {
				if _, added, err := crashes.Save(source, execResult, covResult); err != nil {
					return stats, err
				} else if added {
					stats.Findings++
				}
			}
		case executor.OutcomeFailed:
			stats.Failures++
		}

		if progress != nil && (stats.Iterations%options.LogEvery == 0 || stats.Iterations == options.Iterations) {
			progress(stats)
		}
	}
	return stats, nil
}

func generateProgram(options Options, rng *rand.Rand, irCorpus []ir.Program, mut *mutator.Mutator, iteration int) ir.Program {
	if len(irCorpus) > 0 && rng.Intn(100) < 80 {
		base := irCorpus[rng.Intn(len(irCorpus))]
		return mut.Mutate(base, irCorpus)
	}
	gen := generator.New(generator.Options{
		Seed:     options.Seed + int64(iteration)*0x9e3779b1,
		MinStmts: options.MinStmts,
		MaxStmts: options.MaxStmts,
		Profile:  options.Profile,
	})
	return gen.Generate()
}

func runDifferential(ctx context.Context, options Options, source string, baseline executor.Result) (string, error) {
	if len(options.Profile.Oracle.DifferentialFlags) == 0 {
		return "", nil
	}
	for _, flags := range options.Profile.Oracle.DifferentialFlags {
		args := append([]string{}, options.Profile.Target.Argv...)
		args = append(args, flags...)
		runner, err := executor.NewREPRL(executor.Options{
			Target:             options.Target,
			Args:               args,
			Env:                options.Profile.Target.Env,
			WorkDir:            filepath.Join(options.WorkDir, "differential"),
			Timeout:            time.Duration(options.Profile.Target.TimeoutMS) * time.Millisecond,
			MaxExecsPerProcess: 1,
		})
		if err != nil {
			return "", err
		}
		result, runErr := runner.Run(ctx, source)
		closeErr := runner.Close()
		if runErr != nil {
			return "", runErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if result.Outcome != baseline.Outcome || result.Status != baseline.Status || result.Signal != baseline.Signal {
			return fmt.Sprintf("differential mismatch flags=%v baseline=%s/%d/%d got=%s/%d/%d", flags, baseline.Outcome, baseline.Status, baseline.Signal, result.Outcome, result.Status, result.Signal), nil
		}
	}
	return "", nil
}

func copyEnv(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
