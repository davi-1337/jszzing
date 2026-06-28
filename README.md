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
