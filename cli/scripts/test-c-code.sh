#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

fuzz_seconds=30
cli=$(cd "$(dirname "$0")/.." && pwd -P)
parent=$(cd -- "${TMPDIR:-/tmp}" && pwd -P)
if [[ $parent/ == "${cli%/*}/"* ]]; then
  parent=$(cd /tmp && pwd -P)
fi

require_llvm() {
  printf 'Cannot use %s\n' "$1" >&2
  echo 'C tests require LLVM: install Homebrew llvm on macOS or clang, clang-tidy, clang-format and compiler-rt with libFuzzer on Linux.' >&2
  exit 1
}

system=$(uname -s) || require_llvm uname
case "$system" in
  Darwin|Linux) ;;
  *) require_llvm "$system" ;;
esac

llvm=''
if [[ -n ${LLVM_BIN+x} ]]; then
  [[ -n $LLVM_BIN ]] || require_llvm LLVM_BIN
  llvm=$(cd -- "$LLVM_BIN" && pwd -P) || require_llvm LLVM_BIN
elif [[ $system == Darwin ]]; then
  prefix=$(brew --prefix llvm) || require_llvm brew
  [[ -n $prefix ]] || require_llvm brew
  llvm=$prefix/bin
fi

find_tool() {
  local path
  if [[ -n $llvm ]]; then
    path=$llvm/$1
  else
    path=$(type -P "$1") || require_llvm "$1"
    [[ $path == /* ]] || path=$PWD/$path
  fi
  [[ -f $path && -x $path ]] || require_llvm "$path"
  printf '%s\n' "$path"
}

clang=$(find_tool clang)
tidy=$(find_tool clang-tidy)
format=$(find_tool clang-format)
warnings=(
  -std=c17 -Wall -Wextra -Wpedantic -Wshadow -Wconversion -Wsign-conversion
  -Wstrict-prototypes -Wold-style-definition -Wformat=2 -Wformat-security -Wvla
  -Wundef -Wnull-dereference -Wdouble-promotion -Wimplicit-fallthrough
  -Werror=return-type -Wcast-align -Wcast-qual -Werror -Wmissing-prototypes
  -Wunsequenced -I.
)
sanitizers=(-O1 -g -fno-omit-frame-pointer '-fsanitize=address,undefined' -fno-sanitize-recover=all)
export ASAN_OPTIONS=detect_stack_use_after_return=1:strict_string_checks=1
if [[ $system == Darwin ]]; then
  sdk=$(xcrun --show-sdk-path) || require_llvm xcrun
  [[ -d $sdk ]] || require_llvm xcrun
  warnings+=(-isysroot "$sdk")
else
  ASAN_OPTIONS+=:detect_leaks=1
fi

invalid_input() {
  printf 'Missing or invalid C test input: %s\n' "$1" >&2
  exit 1
}

require_files() {
  local file
  for file in "$@"; do
    [[ -f $file && -r $file ]] || invalid_input "$file"
  done
}

require_files "$cli/.clang-tidy" "$cli/.clang-format"
cd "$cli/internal/relay-session"
units=(socket_messages json_reader hub_messages relay_session)
require_files relay_session.go
[[ -d tests && ! -L tests ]] || invalid_input tests
for unit in "${units[@]}"; do
  require_files "$unit.c" "$unit.h" "tests/${unit}_test.c"
done
require_files tests/relay_test_messages.h tests/test_failures.h tests/random_relay_input.c
sources=(./*.c)
shopt -s dotglob nullglob
for entry in tests/*; do
  [[ -f $entry && ! -L $entry ]] || invalid_input "$entry"
  case "$entry" in
    tests/.*) invalid_input "$entry" ;;
    tests/*_test.c|tests/random_relay_input.c|tests/*.h) ;;
    *) invalid_input "$entry" ;;
  esac
done
shopt -u dotglob nullglob

cleanup() {
  status=$?
  set +e
  if [[ $status == 0 ]]; then
    if [[ $work == "$parent"/build.?????????? && -d $work && ! -L $work ]] &&
      rm "${outputs[@]}" && rmdir "$work"; then
      exit 0
    fi
    status=1
  fi
  printf 'C test files: %s\n' "$work" >&2
  exit "$status"
}

outputs=()
work=$(mktemp -d "$parent/build.XXXXXXXXXX")
trap cleanup EXIT

compile() {
  outputs+=("$2")
  "$clang" "${warnings[@]}" "${sanitizers[@]}" -c "$1" -o "$2"
}

link() {
  local executable=$1
  shift
  outputs+=("$executable")
  "$clang" "${warnings[@]}" "${sanitizers[@]}" "$@" -o "$executable" || {
    printf "Cannot link %s\n" "${executable##*/}" >&2
    echo "If a sanitizer or fuzzer library is missing, install compiler-rt with libFuzzer." >&2
    exit 1
  }
}

compile_sources() {
  local source object
  objects=()
  for source in "${sources[@]}"; do
    object=$work/$1-${source#./}.o
    compile "$source" "$object"
    objects+=("$object")
  done
}

compile_sources unit
for source in tests/*_test.c; do
  program=$work/${source##*/}
  compile "$source" "$program.o"
  link "$program" "$program.o" "${objects[@]}"
  "$program"
done

"$tidy" --config-file="$cli/.clang-tidy" ./*.c tests/*.c -- "${warnings[@]}"
"$format" --style=file:"$cli/.clang-format" --dry-run --Werror ./*.c ./*.h tests/*.c tests/*.h

sanitizers=(-O1 -g -fno-omit-frame-pointer '-fsanitize=fuzzer,address,undefined' -fno-sanitize-recover=all)
compile_sources fuzz
compile tests/random_relay_input.c "$work/random.o"
link "$work/random" "$work/random.o" "${objects[@]}"
cd "$work"
./random -max_total_time="$fuzz_seconds" -max_len=262144 -timeout=5
