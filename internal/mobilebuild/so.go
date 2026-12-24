package mobilebuild

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// The loader package the program links (see its symbols below).
const androidGlue = "/internal/ffi/android."

// The system library that provides each symbol the loader imports.
var androidImports = map[string]string{
	"dlopen":         "libdl.so",
	"dlsym":          "libdl.so",
	"pthread_create": "libc.so",
	"environ":        "libc.so",
}

type dynSym struct {
	name    string
	value   uint64
	size    uint64
	defined bool
	slot    uint64 // for imports: the variable the dynamic linker fills
}

// sharedObject turns a position-independent executable built by the Go linker
// into a shared object Android's dynamic linker loads: it exports the loader's
// cexp_ functions, has the linker fill its cimp_ variables, and needs no
// interpreter. The loaded image is unchanged; a new writable segment holds the
// dynamic linking tables, and the symbol table and debug information go.
//
// Layout follows the System V ABI chapters 4 and 5.
func sharedObject(exe []byte, soname string) ([]byte, error) {
	f, err := elf.NewFile(bytes.NewReader(exe))
	if err != nil {
		return nil, err
	}
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_DYN {
		return nil, errors.New("not a 64-bit position-independent executable")
	}
	var relative, globDat uint32
	switch f.Machine {
	case elf.EM_X86_64:
		relative, globDat = uint32(elf.R_X86_64_RELATIVE), uint32(elf.R_X86_64_GLOB_DAT)
	case elf.EM_AARCH64:
		relative, globDat = uint32(elf.R_AARCH64_RELATIVE), uint32(elf.R_AARCH64_GLOB_DAT)
	default:
		return nil, fmt.Errorf("unsupported machine %v", f.Machine)
	}

	symbols, err := f.Symbols()
	if err != nil {
		return nil, fmt.Errorf("symbol table: %w", err)
	}
	var exports, imports []dynSym
	for _, s := range symbols {
		i := strings.Index(s.Name, androidGlue)
		if i < 0 {
			continue
		}
		name := strings.TrimSuffix(s.Name[i+len(androidGlue):], ".abi0")
		if n, ok := strings.CutPrefix(name, "cexp_"); ok {
			exports = append(exports, dynSym{name: n, value: s.Value, size: s.Size, defined: true})
		} else if n, ok := strings.CutPrefix(name, "cimp_"); ok {
			if androidImports[n] == "" {
				return nil, fmt.Errorf("the loader imports %s from an unknown library", n)
			}
			imports = append(imports, dynSym{name: n, slot: s.Value})
		}
	}
	if len(exports) == 0 || len(imports) != len(androidImports) {
		return nil, errors.New("the program does not link the Android loader (does it call its Run?)")
	}
	image := bytes.Clone(exe)
	if err := blockBionicSignals(f, symbols, image); err != nil {
		return nil, err
	}
	sort.Slice(exports, func(i, j int) bool { return exports[i].name < exports[j].name })
	sort.Slice(imports, func(i, j int) bool { return imports[i].name < imports[j].name })

	// The existing relocations must all be load-base ones in writable memory.
	rela := f.Section(".rela")
	if rela == nil {
		return nil, errors.New("no .rela section")
	}
	relocs, err := rela.Data()
	if err != nil {
		return nil, err
	}
	writable := func(addr uint64) bool {
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && p.Flags&elf.PF_W != 0 && addr >= p.Vaddr && addr-p.Vaddr < p.Memsz {
				return true
			}
		}
		return false
	}
	le := binary.LittleEndian
	for i := 0; i+24 <= len(relocs); i += 24 {
		if uint32(le.Uint64(relocs[i+8:])) != relative || !writable(le.Uint64(relocs[i:])) {
			return nil, fmt.Errorf("relocation %d is not a relative one in writable memory", i/24)
		}
	}

	var align, fileEnd, memEnd uint64 = 0x4000, 0, 0
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		align = max(align, p.Align)
		fileEnd = max(fileEnd, p.Off+p.Filesz)
		memEnd = max(memEnd, p.Vaddr+p.Memsz)
	}
	if fileEnd > uint64(len(exe)) {
		return nil, errors.New("truncated executable")
	}
	base := roundUp(fileEnd, align) // file offset of the new segment
	vbase := roundUp(memEnd, align) // and its address

	// Which program headers survive: there is no interpreter, and Go's runtime
	// does not use the ELF TLS segment.
	var progs []elf.ProgHeader
	for _, p := range f.Progs {
		if p.Type != elf.PT_INTERP && p.Type != elf.PT_TLS {
			progs = append(progs, p.ProgHeader)
		}
	}
	phsize := uint64(len(progs)+1) * 56

	seg := make([]byte, phsize)
	add := func(b []byte) (offset uint64) {
		for len(seg)%8 != 0 {
			seg = append(seg, 0)
		}
		offset = uint64(len(seg))
		seg = append(seg, b...)
		return offset
	}

	// .dynstr
	strtab := []byte{0}
	str := func(s string) uint32 {
		off := uint32(len(strtab))
		strtab = append(append(strtab, s...), 0)
		return off
	}
	needed := []string{"libc.so", "libdl.so"}
	var neededOff []uint32
	for _, n := range needed {
		neededOff = append(neededOff, str(n))
	}
	sonameOff := str(soname)

	// The output's section headers, keeping those of the loaded image.
	type section struct {
		name string
		h    elf.Section64
	}
	sections := []section{{}}
	textIndex := 0
	replaced := map[string]bool{".interp": true, ".tbss": true, ".gnu.version": true, ".gnu.version_r": true,
		".rela": true, ".rela.plt": true, ".dynstr": true, ".dynsym": true, ".hash": true, ".dynamic": true}
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 || replaced[s.Name] {
			continue
		}
		if s.Name == ".text" {
			textIndex = len(sections)
		}
		sections = append(sections, section{s.Name, elf.Section64{
			Type: uint32(s.Type), Flags: uint64(s.Flags), Addr: s.Addr, Off: s.Offset,
			Size: s.Size, Addralign: s.Addralign, Entsize: s.Entsize,
		}})
	}

	// .dynsym: the null symbol, then imports and exports.
	dynsym := make([]byte, 24)
	var hashNames int
	all := append(append([]dynSym{}, imports...), exports...)
	for _, s := range all {
		var e [24]byte
		le.PutUint32(e[0:], str(s.name))
		if s.defined {
			e[4] = elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC)
			le.PutUint16(e[6:], uint16(textIndex))
			le.PutUint64(e[8:], s.value)
			le.PutUint64(e[16:], s.size)
		} else {
			e[4] = elf.ST_INFO(elf.STB_GLOBAL, elf.STT_NOTYPE)
		}
		dynsym = append(dynsym, e[:]...)
		hashNames++
	}
	// A System V hash table with a single bucket chaining every symbol.
	count := hashNames + 1
	hash := make([]byte, 4*(3+count))
	le.PutUint32(hash[0:], 1)
	le.PutUint32(hash[4:], uint32(count))
	le.PutUint32(hash[8:], 1)
	for i := 1; i < count-1; i++ {
		le.PutUint32(hash[12+4*i:], uint32(i+1))
	}

	newRela := append([]byte{}, relocs...)
	for i, s := range imports {
		var e [24]byte
		le.PutUint64(e[0:], s.slot)
		le.PutUint64(e[8:], uint64(i+1)<<32|uint64(globDat))
		newRela = append(newRela, e[:]...)
	}

	symOff := add(dynsym)
	strOff := add(strtab)
	hashOff := add(hash)
	relaOff := add(newRela)
	var dyn []byte
	tag := func(t elf.DynTag, v uint64) {
		dyn = le.AppendUint64(le.AppendUint64(dyn, uint64(t)), v)
	}
	for _, off := range neededOff {
		tag(elf.DT_NEEDED, uint64(off))
	}
	tag(elf.DT_SONAME, uint64(sonameOff))
	tag(elf.DT_HASH, vbase+hashOff)
	tag(elf.DT_SYMTAB, vbase+symOff)
	tag(elf.DT_SYMENT, 24)
	tag(elf.DT_STRTAB, vbase+strOff)
	tag(elf.DT_STRSZ, uint64(len(strtab)))
	tag(elf.DT_RELA, vbase+relaOff)
	tag(elf.DT_RELASZ, uint64(len(newRela)))
	tag(elf.DT_RELAENT, 24)
	tag(elf.DT_NULL, 0)
	dynOff := add(dyn)
	size := uint64(len(seg))

	// Program headers.
	for i := range progs {
		p := &progs[i]
		switch p.Type {
		case elf.PT_PHDR:
			p.Off, p.Vaddr, p.Paddr, p.Filesz, p.Memsz = base, vbase, vbase, phsize, phsize
		case elf.PT_DYNAMIC:
			p.Off, p.Vaddr, p.Paddr = base+dynOff, vbase+dynOff, vbase+dynOff
			p.Filesz, p.Memsz = uint64(len(dyn)), uint64(len(dyn))
		}
	}
	progs = append(progs, elf.ProgHeader{Type: elf.PT_LOAD, Flags: elf.PF_R | elf.PF_W,
		Off: base, Vaddr: vbase, Paddr: vbase, Filesz: size, Memsz: size, Align: align})
	var ph []byte
	for _, p := range progs {
		ph = le.AppendUint32(le.AppendUint32(ph, uint32(p.Type)), uint32(p.Flags))
		for _, v := range []uint64{p.Off, p.Vaddr, p.Paddr, p.Filesz, p.Memsz, p.Align} {
			ph = le.AppendUint64(ph, v)
		}
	}
	copy(seg, ph)

	// The new sections, then their names and the header table.
	first := uint32(len(sections))
	dynsymIndex, dynstrIndex := first, first+1
	section64 := func(name string, typ elf.SectionType, flags elf.SectionFlag, off, size uint64, link, info uint32, entsize uint64) {
		sections = append(sections, section{name, elf.Section64{Type: uint32(typ), Flags: uint64(flags | elf.SHF_ALLOC),
			Addr: vbase + off, Off: base + off, Size: size, Link: link, Info: info, Addralign: 8, Entsize: entsize}})
	}
	section64(".dynsym", elf.SHT_DYNSYM, 0, symOff, uint64(len(dynsym)), dynstrIndex, 1, 24)
	section64(".dynstr", elf.SHT_STRTAB, 0, strOff, uint64(len(strtab)), 0, 0, 0)
	section64(".hash", elf.SHT_HASH, 0, hashOff, uint64(len(hash)), dynsymIndex, 0, 4)
	section64(".rela.dyn", elf.SHT_RELA, 0, relaOff, uint64(len(newRela)), dynsymIndex, 0, 24)
	section64(".dynamic", elf.SHT_DYNAMIC, elf.SHF_WRITE, dynOff, uint64(len(dyn)), dynstrIndex, 0, 16)

	out := make([]byte, base, base+size+4096)
	copy(out, image[:fileEnd])
	out = append(out, seg...)
	names := []byte{0}
	for i := 1; i < len(sections); i++ {
		sections[i].h.Name = uint32(len(names))
		names = append(append(names, sections[i].name...), 0)
	}
	shName := uint32(len(names))
	names = append(names, ".shstrtab\x00"...)
	sections = append(sections, section{".shstrtab", elf.Section64{Name: shName, Type: uint32(elf.SHT_STRTAB),
		Off: uint64(len(out)), Size: uint64(len(names)), Addralign: 1}})
	out = append(out, names...)
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	shoff := uint64(len(out))
	for _, s := range sections {
		if out, err = binary.Append(out, le, s.h); err != nil {
			return nil, err
		}
	}

	// ELF header: e_entry, e_phoff, e_shoff, e_phnum, e_shnum, e_shstrndx.
	le.PutUint64(out[24:], 0)
	le.PutUint64(out[32:], base)
	le.PutUint64(out[40:], shoff)
	le.PutUint16(out[56:], uint16(len(progs)))
	le.PutUint16(out[60:], uint16(len(sections)))
	le.PutUint16(out[62:], uint16(len(sections)-1))
	return out, nil
}

// blockBionicSignals keeps signals 32-34 blocked on the Go runtime's threads.
// The runtime unblocks them for glibc's sake, but to bionic 33 means "dump
// your stack": its handler needs bionic's thread-local storage, which the
// runtime's threads lack, so a stack dump of the app (SIGQUIT, a bug report)
// would crash it. The runtime keeps a signal in its threads' mask unless its
// entry in runtime.sigtable, {int32 flags; string name}, has _SigUnblock; this
// clears it in the image. A runtime laid out otherwise fails the build.
//
// The runtime also uses signal 33 for syscall.AllThreadsSyscall (and so
// Setuid and its kin), which therefore never returns in such a program; apps
// are not permitted those calls anyway.
func blockBionicSignals(f *elf.File, symbols []elf.Symbol, image []byte) error {
	const (
		entry    = 24
		setStack = 64
		unblock  = 128
	)
	for _, s := range symbols {
		if s.Name != "runtime.sigtable" || int(s.Section) >= len(f.Sections) {
			continue
		}
		section := f.Sections[s.Section]
		off := section.Offset + s.Value - section.Addr
		if section.Type != elf.SHT_PROGBITS || s.Size < 35*entry || off > uint64(len(image)) || s.Size > uint64(len(image))-off {
			break
		}
		for signal := uint64(32); signal <= 34; signal++ {
			flags := image[off+signal*entry:]
			if binary.LittleEndian.Uint32(flags) != setStack|unblock {
				return errors.New("this Go release lays out runtime.sigtable differently")
			}
			binary.LittleEndian.PutUint32(flags, setStack)
		}
		return nil
	}
	return errors.New("runtime.sigtable not found in the program")
}

func roundUp(v, to uint64) uint64 { return (v + to - 1) / to * to }
