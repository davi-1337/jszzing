# jszzing

`jszzing` is a fast, profile-driven fuzzer for the V8 JavaScript engine.

The project is written in Go and is designed around small focused campaigns:
TurboFan, Maglev, object maps, regexp, GC pressure, and JS/Wasm boundaries.
Profiles are YAML files so target flags, generators, mutators, coverage mode,
and oracles can be changed without recompiling the fuzzer.

## Status

This repository is being built in layers:

1. CLI and repository bootstrap.
2. YAML profiles with validation.
3. Compact JavaScript IR, lifter, generators, and mutators.
4. REPRL-compatible V8 executor.
5. Coverage-guided corpus, triage, and minimization.

## Quick Start

```bash
go run ./cmd/jszzing version
go run ./cmd/jszzing validate-profile profiles/v8.yaml
go run ./cmd/jszzing gen --profile profiles/v8-turbofan.yaml --count 1 --seed 1337
go build -o bin/fake-reprl ./cmd/fake-reprl
go run ./cmd/jszzing run --profile profiles/v8.yaml --target ./bin/fake-reprl --workdir work/smoke --iterations 100
go run ./cmd/jszzing check-v8 --profile profiles/v8.yaml --target ./bin/fake-reprl --workdir work/check-fake
```

Profiles define the target, coverage transport, campaign domain, enabled
generators/mutators, and oracle behavior. See `profiles/v8.yaml` for the base
V8 profile.

Included V8 campaigns:

- `profiles/v8-turbofan.yaml`
- `profiles/v8-maglev.yaml`
- `profiles/v8-wasm-js.yaml`
- `profiles/v8-regexp.yaml`
- `profiles/v8-objects.yaml`
- `profiles/v8-gc.yaml`

## Building V8

From a V8 checkout with Fuzzilli integration:

```bash
/path/to/jszzing/patches/v8/build.sh --test
```

The build script mirrors Fuzzilli's `Targets/V8/fuzzbuild.sh`, enables
`v8_fuzzilli=true` plus sanitizer `trace-pc-guard` coverage, and runs
`jszzing check-v8` to verify `FUZZILLI_PRINT`, REPRL reset, coverage, and an
intentional `FUZZILLI_CRASH`.
