package mobilebuild

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Mach-O constants of mach-o/loader.h.
const (
	machMagic64     = 0xfeedfacf
	cpuArm64        = 0x0100000c
	lcSegment64     = 0x19
	lcLoadDylib     = 0xc
	lcCodeSignature = 0x1d
	lcBuildVersion  = 0x32

	platformIOSSimulator = 7
)

// simulatorImage turns a macOS executable built by the Go linker with the iOS
// standard library into an iOS Simulator one: the simulator runs the same
// machine code against its own system libraries. It changes the platform the
// image declares, points frameworks at their iOS paths and signs it again,
// since both changes break the linker's ad-hoc signature.
func simulatorImage(exe []byte, identifier string, minOS uint32) ([]byte, error) {
	le := binary.LittleEndian
	if len(exe) < 32 || le.Uint32(exe) != machMagic64 {
		return nil, errors.New("not a 64-bit Mach-O file")
	}
	out := append([]byte{}, exe...)
	arm := le.Uint32(out[4:]) == cpuArm64
	ncmds := int(le.Uint32(out[16:]))
	offset := 32
	var sigCommand, linkedit int
	var textSize uint64
	version := false
	for range ncmds {
		if offset+8 > len(out) {
			return nil, errors.New("truncated load commands")
		}
		cmd, size := le.Uint32(out[offset:]), int(le.Uint32(out[offset+4:]))
		if size < 8 || size > len(out)-offset {
			return nil, errors.New("bad load command size")
		}
		c := out[offset : offset+size]
		switch {
		case cmd == lcBuildVersion && size >= 24:
			le.PutUint32(c[8:], platformIOSSimulator)
			le.PutUint32(c[12:], minOS)
			le.PutUint32(c[16:], minOS)
			version = true
		case cmd == lcLoadDylib && size >= 24:
			name := int(le.Uint32(c[8:]))
			if name >= size {
				return nil, errors.New("bad library name offset")
			}
			path, _, _ := strings.Cut(string(c[name:]), "\x00")
			if strings.HasPrefix(path, "/System/Library/Frameworks/") {
				path = strings.Replace(path, ".framework/Versions/A/", ".framework/", 1)
				clear(c[name:])
				copy(c[name:], path)
			}
		case cmd == lcCodeSignature && size >= 16:
			sigCommand = offset
		case cmd == lcSegment64 && size >= 72:
			switch strings.TrimRight(string(c[8:24]), "\x00") {
			case "__TEXT":
				textSize = le.Uint64(c[48:]) // filesize
			case "__LINKEDIT":
				linkedit = offset
			}
		}
		offset += size
	}
	if !version {
		return nil, errors.New("no LC_BUILD_VERSION load command")
	}
	if sigCommand == 0 {
		if arm {
			return nil, errors.New("no code signature to replace")
		}
		return out, nil // x86-64 simulator processes need no signature
	}
	if linkedit == 0 {
		return nil, errors.New("no __LINKEDIT segment")
	}
	start := int(le.Uint32(out[sigCommand+8:]))
	if start <= 0 || start > len(out) {
		return nil, fmt.Errorf("bad signature offset %d", start)
	}
	// The sizes are inside the signed pages, so they are set before hashing.
	sigSize := signatureSize(identifier, start)
	le.PutUint32(out[sigCommand+12:], uint32(sigSize))
	fileOff := le.Uint64(out[linkedit+40:])
	linkSize := uint64(start+sigSize) - fileOff
	le.PutUint64(out[linkedit+48:], linkSize)
	le.PutUint64(out[linkedit+32:], roundUp(linkSize, 0x4000)) // vmsize
	out = out[:start]
	return append(out, adHocSignature(out, identifier, textSize)...), nil
}

// The code signature format of Apple's kern/cs_blobs.h: a SuperBlob holding a
// CodeDirectory of SHA-256 page hashes, all big-endian.
const (
	codeDirectoryHeader = 88
	signaturePage       = 4096
)

func signatureSize(identifier string, codeLimit int) int {
	pages := (codeLimit + signaturePage - 1) / signaturePage
	return 20 + codeDirectoryHeader + len(identifier) + 1 + pages*sha256.Size
}

func adHocSignature(code []byte, identifier string, textSize uint64) []byte {
	be := binary.BigEndian
	pages := (len(code) + signaturePage - 1) / signaturePage
	total := signatureSize(identifier, len(code))
	b := be.AppendUint32(nil, 0xfade0cc0) // embedded signature
	b = be.AppendUint32(b, uint32(total))
	b = be.AppendUint32(b, 1)  // one blob
	b = be.AppendUint32(b, 0)  // the code directory
	b = be.AppendUint32(b, 20) // at this offset
	b = be.AppendUint32(b, 0xfade0c02)
	b = be.AppendUint32(b, uint32(total-20))
	b = be.AppendUint32(b, 0x20400)                                       // version
	b = be.AppendUint32(b, 0x2)                                           // ad hoc
	b = be.AppendUint32(b, uint32(codeDirectoryHeader+len(identifier)+1)) // hashes
	b = be.AppendUint32(b, codeDirectoryHeader)                           // identifier
	b = be.AppendUint32(b, 0)                                             // special slots
	b = be.AppendUint32(b, uint32(pages))                                 // code slots
	b = be.AppendUint32(b, uint32(len(code)))                             // code limit
	b = append(b, sha256.Size, 2 /* SHA-256 */, 0 /* platform */, 12 /* page shift */)
	b = append(b, make([]byte, 4+4+4+4+8)...) // spare, scatter, team, spare, 64-bit limit
	b = be.AppendUint64(b, 0)                 // executable segment base
	b = be.AppendUint64(b, textSize)
	b = be.AppendUint64(b, 1) // main binary
	b = append(append(b, identifier...), 0)
	for i := 0; i < len(code); i += signaturePage {
		sum := sha256.Sum256(code[i:min(i+signaturePage, len(code))])
		b = append(b, sum[:]...)
	}
	return b
}
