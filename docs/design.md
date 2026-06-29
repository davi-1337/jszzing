# jszzing Design Notes

`jszzing` is built for fast, focused V8 campaigns. It keeps the useful pieces
of Fuzzilli's model, especially REPRL and coverage-guided corpus growth, while
removing friction that makes targeted experimentation slow.

## Fuzzilli Pain Points Addressed

- Profiles are compiled Swift code. `jszzing` moves target flags, generators,
  mutators, coverage, and oracles to YAML profiles.
- The hot path copies immutable IR programs heavily. `jszzing` uses a compact
  Go IR and keeps mutation local.
- Weight tuning is spread across source files. `jszzing` reads campaign weights
  from profile YAML.
- REPRL failure handling can sleep and retry slowly. `jszzing` respawns workers
  immediately on crash/timeout and keeps backoff outside the hot path.
- Corpus synchronization in Fuzzilli often needs reexecution to recover edge
  state. `jszzing` persists source and metadata directly with edge IDs.
- General campaigns dilute signal. `jszzing` has first-class profiles for
  TurboFan, Maglev, JS/Wasm, RegExp, object maps/properties, and GC pressure.

## Runtime Shape

The fuzzing loop is:

1. Generate or mutate a compact IR program.
2. Lift to deterministic JavaScript.
3. Execute through REPRL FDs 100-103.
4. Read sanitizer coverage from `SHM_ID`.
5. Add only coverage-interesting programs to corpus.
6. Run differential flags for newly interesting programs.
7. Save crashes, timeouts, and differential findings with dedupe metadata.

The first supported coverage mode is compatible with V8's existing Fuzzilli
coverage integration. This keeps the V8 patch surface small and makes the MVP
usable with an already instrumented `d8`.

`patches/v8/build.sh` mirrors Fuzzilli's V8 build args and verifies the
instrumentation through `jszzing check-v8`, including the intentional
`FUZZILLI_CRASH` probe.

## Campaign Direction

Each profile should bias generation toward one V8 subsystem instead of trying
to fuzz all JS features at once. New profiles should start by selecting a
domain, enabling only the relevant generators, and tuning weights from observed
coverage growth and crash uniqueness.
