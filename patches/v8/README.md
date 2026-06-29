# V8 Fuzzilli Build Support

Run `patches/v8/build.sh` from a V8 checkout, or pass `--v8-root`.

The script mirrors Fuzzilli's V8 build shape:

- `v8_fuzzilli=true`
- `sanitizer_coverage_flags="trace-pc-guard"`
- `dcheck_always_on=true`
- `v8_enable_verify_heap=true`
- `v8_enable_partition_alloc=false`

Modern V8 already carries the Fuzzilli integration in `src/fuzzilli`,
`src/d8`, and `BUILD.gn`. Local patches can still be placed in
`patches/v8/patches/*.patch`; the build script applies them before `gn gen`.

Example:

```bash
cd /path/to/v8
/path/to/jszzing/patches/v8/build.sh --test
```

Use `--dry-run` to validate the checkout and print the build commands without
starting a V8 build. Use `--gn-only` to run `gn gen` and stop before the
expensive Ninja build.

If the compiler is killed by the OOM killer, resume with lower parallelism:

```bash
/path/to/jszzing/patches/v8/build.sh --test --jobs 1
```
