#!/usr/bin/env bash
set -euo pipefail

zig_version=0.17.1
version=${1-0.1.0}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo 'expected version X.Y.Z' >&2
  exit 2
fi

case "$(uname -s)/$(uname -m)" in
  Linux/x86_64)
    target=x86_64-linux
    sha256=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a
    checksum=(sha256sum)
    engine=docker
    platform=(--platform linux/amd64)
    ;;
  Darwin/arm64)
    target=aarch64-macos
    sha256=75f1bc7a1e9852f17ec9a0c1895f767c4ec56d46bc8a834920eece1d0359dd8d
    checksum=(shasum -a 256)
    unset DOCKER_HOST
    engine=podman
    platform=(--arch amd64 --os linux)
    ;;
  *)
    echo 'unsupported Zig host' >&2
    exit 1
    ;;
esac

cache=${XDG_CACHE_HOME:-$HOME/.cache}/jobranger/zig/$zig_version-$target
parent=${cache%/*}
temporary=''
image=''
build_pattern='build.??????????'

cleanup() {
  status=$?
  set +e
  if [[ -n $image ]]; then
    "$engine" rmi "$image"
  fi
  if [[ $temporary == "$parent"/$build_pattern && -d $temporary && ! -L $temporary ]]; then
    find "$temporary" -depth -delete
  fi
  exit "$status"
}
trap cleanup EXIT

mkdir -p "$parent"
temporary=$(mktemp -d "$parent/build.XXXXXXXXXX")
if [[ ! -d $cache ]]; then
  package=zig-$target-$zig_version
  archive=$temporary/$package.tar.xz
  curl --proto '=https' -fLsS "https://ziglang.org/download/$zig_version/$package.tar.xz" -o "$archive"
  digest=$("${checksum[@]}" "$archive")
  if [[ ${digest%% *} != "$sha256" ]]; then
    echo 'Zig checksum mismatch' >&2
    exit 1
  fi
  tar -xJf "$archive" -C "$temporary"
  [[ $("$temporary/$package/zig" version) == "$zig_version" ]]
  mv "$temporary/$package" "$cache"
fi

export PATH="$cache:$PATH"
[[ $(zig version) == "$zig_version" ]]
mkdir -p bin
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-musl" \
  go build -trimpath -tags sqlite_omit_load_extension \
  -ldflags "-X main.version=$version -linkmode external -extldflags \"-static\"" \
  -o bin/jobranger ./cmd/jobranger
file bin/jobranger | grep -E 'ELF 64-bit.*x86-64.*statically linked'

go tool nm bin/jobranger > "$temporary/symbols"
if ! grep -Eq ' T sqlite3_open_v2$' "$temporary/symbols"; then
  echo 'missing sqlite3_open_v2 in bin/jobranger' >&2
  exit 1
fi

image=$(tar -C bin -cf - jobranger | "$engine" import "${platform[@]}" -)
"$engine" run --rm --platform linux/amd64 --network none "$image" /jobranger --version > "$temporary/actual"
printf 'jobranger %s\n' "$version" > "$temporary/expected"
diff -u "$temporary/expected" "$temporary/actual"
