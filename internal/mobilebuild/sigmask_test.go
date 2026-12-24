//go:build linux && (amd64 || arm64)

package mobilebuild

import (
	"bytes"
	"context"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// The patched runtime keeps signals 32 to 34 blocked on its threads when it
// starts with them blocked, as it does in an Android app; unpatched it
// unblocks them. No device is needed: the programs run here, and arm64 ones on
// another machine under qemu-aarch64 when ARM64_SYSROOT names an arm64 C
// library tree.
func TestBionicSignalsStayBlocked(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	runners := map[string][]string{runtime.GOARCH: nil}
	if root := os.Getenv("ARM64_SYSROOT"); root != "" && runtime.GOARCH != "arm64" {
		runners["arm64"] = []string{"qemu-aarch64", "-L", root}
	}
	for arch, runner := range runners {
		t.Run(arch, func(t *testing.T) {
			dir := t.TempDir()
			exe, err := goBuild(context.Background(), "testdata/sigmask", filepath.Join(dir, "exe"), "linux", arch, "android",
				"-buildmode=pie", "-ldflags=-w")
			if err != nil {
				t.Fatal(err)
			}
			f, err := elf.NewFile(bytes.NewReader(exe))
			if err != nil {
				t.Fatal(err)
			}
			symbols, err := f.Symbols()
			if err != nil {
				t.Fatal(err)
			}
			patched := bytes.Clone(exe)
			if err := blockBionicSignals(f, symbols, patched); err != nil {
				t.Fatal(err)
			}
			// Unpatched, 33 and perhaps others are unblocked: all of 32-34 carry
			// the flag that the patch clears.
			for name, want := range map[string]struct {
				image []byte
				mask  string
			}{"patched": {patched, "7"}, "unpatched": {exe, "0"}} {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, want.image, 0o755); err != nil {
					t.Fatal(err)
				}
				out, err := runBlocked(append(append([]string{}, runner...), path))
				if err != nil {
					t.Fatalf("%s: %v\n%s", name, err, out)
				}
				if got := strings.Fields(out); strings.Join(got, "") != strings.Repeat(want.mask, 4) {
					t.Errorf("%s: blocked signals 32-34 per thread %v, want %s on each", name, got, want.mask)
				}
			}
		})
	}
}

// runBlocked runs a command that inherits a mask blocking every signal: a
// child gets the mask of the thread that starts it.
func runBlocked(args []string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const block, setMask = 0, 2
	all, old := ^uint64(0), uint64(0)
	mask := func(how uintptr, set, previous *uint64) {
		syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, how, uintptr(unsafe.Pointer(set)), uintptr(unsafe.Pointer(previous)), 8, 0, 0)
	}
	mask(block, &all, &old)
	defer mask(setMask, &old, nil)
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	return string(out), err
}
