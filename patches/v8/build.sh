#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
JSZZING_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

V8_ROOT="$PWD"
OUT_DIR="out/fuzzbuild"
TARGET_CPU="x64"
RUN_TESTS=0
DRY_RUN=0
GN_ONLY=0
APPLY_PATCHES=1
JSZZING_CHECK=1
IS_DEBUG=false
ASAN=false
NINJA_JOBS="${JSZZING_NINJA_JOBS:-}"

usage() {
  cat <<'USAGE'
usage: build.sh [options]

Build V8 d8 with Fuzzilli REPRL + sanitizer coverage instrumentation.

Options:
  --v8-root DIR          V8 checkout root (default: current directory)
  --out-dir DIR          GN output directory relative to V8 root (default: out/fuzzbuild)
  --target-cpu CPU       GN target_cpu value (default: x64)
  --debug                Build debug instead of release
  --asan                 Enable AddressSanitizer
  --jobs N               Pass -j N to Ninja (or set JSZZING_NINJA_JOBS)
  --test                 Run v8_fuzzilli_test and jszzing check-v8 after build
  --no-tests             Do not run tests (default)
  --skip-patches         Do not apply patches/v8/patches/*.patch
  --skip-jszzing-check   Skip jszzing check-v8 during --test
  --gn-only              Run gn gen, then stop before Ninja
  --dry-run              Validate and print commands without executing GN/Ninja
  -h, --help             Show this help
USAGE
}

while (($#)); do
  case "$1" in
    --v8-root)
      V8_ROOT="$2"
      shift 2
      ;;
    --out-dir)
      OUT_DIR="$2"
      shift 2
      ;;
    --target-cpu)
      TARGET_CPU="$2"
      shift 2
      ;;
    --debug)
      IS_DEBUG=true
      shift
      ;;
    --asan)
      ASAN=true
      shift
      ;;
    --jobs)
      NINJA_JOBS="$2"
      shift 2
      ;;
    --test)
      RUN_TESTS=1
      shift
      ;;
    --no-tests)
      RUN_TESTS=0
      shift
      ;;
    --skip-patches)
      APPLY_PATCHES=0
      shift
      ;;
    --skip-jszzing-check)
      JSZZING_CHECK=0
      shift
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --gn-only)
      GN_ONLY=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

V8_ROOT="$(cd "$V8_ROOT" && pwd)"

die() {
  echo "error: $*" >&2
  exit 1
}

need_file() {
  [ -f "$V8_ROOT/$1" ] || die "missing $1; run this from a V8 checkout or pass --v8-root"
}

find_tool() {
  local name="$1"
  shift
  if command -v "$name" >/dev/null 2>&1; then
    command -v "$name"
    return 0
  fi
  for candidate in "$@"; do
    if [ -x "$V8_ROOT/$candidate" ]; then
      printf '%s\n' "$V8_ROOT/$candidate"
      return 0
    fi
  done
  return 1
}

run_cmd() {
  printf '+'
  printf ' %q' "$@"
  printf '\n'
  if [ "$DRY_RUN" -eq 0 ]; then
    "$@"
  fi
}

validate_fuzzilli_integration() {
  need_file BUILD.gn
  need_file gni/v8.gni
  need_file src/d8/d8.cc
  need_file src/fuzzilli/fuzzilli.cc
  need_file src/fuzzilli/cov.cc
  need_file src/fuzzilli/fuzzilli.h
  grep -q 'v8_fuzzilli' "$V8_ROOT/gni/v8.gni" || die "gni/v8.gni does not declare v8_fuzzilli"
  grep -q 'V8_FUZZILLI' "$V8_ROOT/BUILD.gn" || die "BUILD.gn does not wire V8_FUZZILLI"
  grep -q 'FUZZILLI_CRASH' "$V8_ROOT/src/fuzzilli/fuzzilli.cc" || die "FUZZILLI_CRASH test hook is missing"
  grep -q 'REPRL_CRFD' "$V8_ROOT/src/fuzzilli/fuzzilli.h" || die "REPRL fd definitions are missing"
}

apply_patches() {
  [ "$APPLY_PATCHES" -eq 1 ] || return 0
  local patch_dir="$SCRIPT_DIR/patches"
  [ -d "$patch_dir" ] || return 0
  shopt -s nullglob
  local patches=("$patch_dir"/*.patch)
  shopt -u nullglob
  [ "${#patches[@]}" -gt 0 ] || return 0
  for patch in "${patches[@]}"; do
    if git -C "$V8_ROOT" apply --check "$patch"; then
      run_cmd git -C "$V8_ROOT" apply "$patch"
    elif git -C "$V8_ROOT" apply --reverse --check "$patch"; then
      echo "patch already applied: $patch"
    else
      die "patch does not apply cleanly: $patch"
    fi
  done
}

validate_fuzzilli_integration
apply_patches

GN="$(find_tool gn buildtools/linux64/gn third_party/depot_tools/gn)" || die "gn not found"
NINJA="$(find_tool ninja third_party/ninja/ninja third_party/depot_tools/ninja)" || die "ninja not found"
NINJA_ARGS=()
if [ -n "$NINJA_JOBS" ]; then
  [[ "$NINJA_JOBS" =~ ^[0-9]+$ ]] || die "--jobs must be a positive integer"
  [ "$NINJA_JOBS" -gt 0 ] || die "--jobs must be positive"
  NINJA_ARGS+=("-j" "$NINJA_JOBS")
fi

GN_ARGS=$(cat <<ARGS
is_debug=$IS_DEBUG
dcheck_always_on=true
v8_static_library=true
v8_enable_verify_heap=true
v8_enable_partition_alloc=false
v8_fuzzilli=true
sanitizer_coverage_flags="trace-pc-guard"
target_cpu="$TARGET_CPU"
ARGS
)

if [ "$ASAN" = true ]; then
  GN_ARGS="$GN_ARGS
is_asan=true"
fi

echo "V8 root: $V8_ROOT"
echo "out dir: $OUT_DIR"
echo "gn args:"
echo "$GN_ARGS"

(
  cd "$V8_ROOT"
  run_cmd "$GN" gen "$OUT_DIR" --args="$GN_ARGS"
  if [ "$GN_ONLY" -eq 1 ]; then
    exit 0
  fi
  if [ "$RUN_TESTS" -eq 1 ]; then
    run_cmd "$NINJA" -C "$OUT_DIR" "${NINJA_ARGS[@]}" d8 v8_fuzzilli_test
  else
    run_cmd "$NINJA" -C "$OUT_DIR" "${NINJA_ARGS[@]}" d8
  fi
)

if [ "$DRY_RUN" -eq 1 ]; then
  echo "dry-run complete"
  exit 0
fi

if [ "$GN_ONLY" -eq 1 ]; then
  echo "gn gen complete: $V8_ROOT/$OUT_DIR"
  exit 0
fi

D8="$V8_ROOT/$OUT_DIR/d8"
[ -x "$D8" ] || die "d8 was not built at $D8"

if [ "$RUN_TESTS" -eq 1 ]; then
  FUZZILLI_TEST="$V8_ROOT/$OUT_DIR/v8_fuzzilli_test"
  if [ -x "$FUZZILLI_TEST" ]; then
    run_cmd "$FUZZILLI_TEST" "$D8"
  else
    echo "warning: v8_fuzzilli_test not found at $FUZZILLI_TEST" >&2
  fi

  if [ "$JSZZING_CHECK" -eq 1 ]; then
    if command -v go >/dev/null 2>&1; then
      GO_BIN="$(command -v go)"
    elif [ -x /usr/local/go/bin/go ]; then
      GO_BIN=/usr/local/go/bin/go
    else
      die "go not found; install Go or pass --skip-jszzing-check"
    fi
    (
      cd "$JSZZING_ROOT"
      run_cmd "$GO_BIN" run ./cmd/jszzing check-v8 \
        --profile "$JSZZING_ROOT/profiles/v8.yaml" \
        --target "$D8" \
        --workdir "$V8_ROOT/$OUT_DIR/jszzing-check"
    )
  fi
fi

echo "built Fuzzilli-instrumented d8: $D8"
