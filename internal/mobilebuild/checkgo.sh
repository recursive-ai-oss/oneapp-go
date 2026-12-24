#!/usr/bin/env bash
# Checks a Go release against the mobile builds, without a device:
#
#   checkgo.sh GOROOT
#
# It builds the proof app for each target, which applies both runtime patches,
# and runs the tests that need only this machine (x86-64 or arm64 Linux). Run it
# inside a go.work holding this module and oneplatform. ARM64_SYSROOT, an arm64
# C library tree, lets an x86-64 machine run the arm64 tests under qemu-aarch64.
# A release that passes is added to testedGo in versions.go.
set -u
[ $# = 1 ] && [ -x "$1/bin/go" ] || { echo "usage: checkgo.sh GOROOT" >&2; exit 2; }
root=$(cd "$1" && pwd)
unset GOROOT
export PATH="$root/bin:$PATH" GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS="${GOFLAGS:--p=4}"
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"' EXIT
platform=$(cd "$here" && go list -m -f '{{.Dir}}' recursiveai.org/go/oneplatform) || exit 1
host=$(go env GOHOSTARCH)
go version
failed=0

# step NAME DIR COMMAND... runs a command in DIR and reports it.
step() {
	local name=$1 dir=$2
	shift 2
	if (cd "$dir" && "$@") >"$work/log" 2>&1; then
		echo "  pass  $name"
	else
		echo "  FAIL  $name"
		grep -v '^ *$' "$work/log" | head -12 | sed 's/^/        /'
		ok=0
	fi
}

result() {
	if [ $ok = 1 ]; then echo "PASS $1${2:+ ($2)}"; else echo "FAIL $1"; failed=1; fi
}

build() { step "build the proof app" "$platform" "$work/oneapp" build --target "$1" --arch "$2" --output "$work/out" --keystore "$work/key.pem" tools/mobileproof; }

loader="./internal/ffi/mobile ./tools/mobileproof"

ok=1
step "build the oneapp command" "$here/../.." go build -tags oneapp_checkgo -o "$work/oneapp" ./cmd/oneapp
step "pipe protocol test" "$platform" go test -count=1 ./internal/ffi/mobile
step "package tests, with the signal stack patch" "$here" go test -count=1 -tags oneapp_checkgo -run 'APK|SimulatorImage|GoVersion' .
result common

for arch in amd64 arm64; do
	ok=1 note=
	run=() sysroot=
	if [ $arch != "$host" ]; then
		if [ $arch = arm64 ] && [ -n "${ARM64_SYSROOT:-}" ] && command -v qemu-aarch64 >/dev/null; then
			run=(-exec "qemu-aarch64 -L $ARM64_SYSROOT") sysroot=$ARM64_SYSROOT note="under qemu"
		else
			run=(-exec true) note="signal tests compiled, not run"
		fi
	fi
	build android $arch
	step "vet" "$platform" env GOOS=linux GOARCH=$arch go vet -tags android ./internal/ffi/android $loader
	step "signal dispatcher test" "$platform" env GOOS=linux GOARCH=$arch go test -count=1 -timeout 60s -buildmode=pie -tags android "${run[@]}" ./internal/ffi/android
	if [ $arch = "$host" ] || [ -n "$sysroot" ]; then
		step "signals 32-34 patch" "$here" env ARM64_SYSROOT="$sysroot" go test -count=1 -tags oneapp_checkgo -run "BionicSignalsStayBlocked/$arch" .
	fi
	result android/$arch "$note"
done

for arch in arm64 amd64; do
	ok=1
	build ios-simulator $arch
	step "vet" "$platform" env GOOS=darwin GOARCH=$arch go vet -tags ios ./internal/ffi/ios $loader
	result ios-simulator/$arch "built only; running it needs a simulator"
done
exit $failed
