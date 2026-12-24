package mobilebuild

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestAndroidAPK(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program for two architectures")
	}
	dir := t.TempDir()
	path, err := Build(context.Background(), Options{Target: Android, Dir: "testdata/app", Output: dir,
		ID: "org.example.app", Name: "app", Keystore: filepath.Join(dir, "key.pem")})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	libs := 0
	for _, f := range z.File {
		if filepath.Base(f.Name) != "libmain.so" {
			continue
		}
		libs++
		offset, err := f.DataOffset()
		if err != nil || offset%0x4000 != 0 || f.Method != zip.Store {
			t.Errorf("%s: offset %d, method %d, %v", f.Name, offset, f.Method, err)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if _, err := b.ReadFrom(r); err != nil {
			t.Fatal(err)
		}
		checkLibrary(t, b.Bytes())
	}
	if libs != 2 {
		t.Errorf("%d libraries", libs)
	}
}

func checkLibrary(t *testing.T, so []byte) {
	f, err := elf.NewFile(bytes.NewReader(so))
	if err != nil {
		t.Fatal(err)
	}
	symbols, err := f.DynamicSymbols()
	if err != nil {
		t.Fatal(err)
	}
	var exports, imports []string
	for _, s := range symbols {
		if s.Section == elf.SHN_UNDEF {
			imports = append(imports, s.Name)
		} else {
			exports = append(exports, s.Name)
		}
	}
	if !slices.Equal(exports, []string{"ANativeActivity_onCreate"}) ||
		!slices.Equal(imports, []string{"dlopen", "dlsym", "environ", "pthread_create"}) {
		t.Errorf("exports %v, imports %v", exports, imports)
	}
	if needed, _ := f.DynString(elf.DT_NEEDED); !slices.Equal(needed, []string{"libc.so", "libdl.so"}) {
		t.Errorf("needed %v", needed)
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP || p.Type == elf.PT_TLS {
			t.Errorf("program header %v", p.Type)
		}
		if p.Type == elf.PT_LOAD && (p.Flags&(elf.PF_W|elf.PF_X) == elf.PF_W|elf.PF_X || p.Off%0x4000 != p.Vaddr%0x4000) {
			t.Errorf("load segment %+v", p.ProgHeader)
		}
	}
}

func TestSimulatorImage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	app, err := Build(context.Background(), Options{Target: IOSSimulator, Dir: "testdata/app", Output: t.TempDir(),
		ID: "org.example.app", Name: "app"})
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(filepath.Join(app, "app"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := macho.NewFile(bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	var platform uint32
	var signature []byte
	var codeLimit int
	for _, l := range f.Loads {
		raw := l.Raw()
		switch binary.LittleEndian.Uint32(raw) {
		case lcBuildVersion:
			platform = binary.LittleEndian.Uint32(raw[8:])
		case lcCodeSignature:
			codeLimit = int(binary.LittleEndian.Uint32(raw[8:]))
			signature = image[codeLimit:]
			if int(binary.LittleEndian.Uint32(raw[12:])) != len(signature) {
				t.Errorf("signature size differs from the load command")
			}
		}
	}
	if platform != platformIOSSimulator {
		t.Errorf("platform %d", platform)
	}
	// Every page hash covers the file as written.
	be := binary.BigEndian
	directory := signature[be.Uint32(signature[16:]):]
	hashes := directory[be.Uint32(directory[16:]):]
	for i := 0; i*4096 < codeLimit; i++ {
		sum := sha256.Sum256(image[i*4096 : min((i+1)*4096, codeLimit)])
		if !bytes.Equal(sum[:], hashes[i*32:(i+1)*32]) {
			t.Fatalf("page %d does not match its hash", i)
		}
	}
	// The signal stack patch took effect: with the ios tag alone the runtime's
	// minit installs none on arm64.
	minit, err := exec.Command("go", "tool", "objdump", "-s", `^runtime\.minit$`, filepath.Join(app, "app")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, minit)
	}
	if !bytes.Contains(minit, []byte("minitSignalStack")) && !bytes.Contains(minit, []byte("sigaltstack")) {
		t.Errorf("runtime.minit sets up no signal stack:\n%s", minit)
	}
}
