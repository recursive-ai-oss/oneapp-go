// Package sysfont finds the fonts installed on the system and hands them to
// the layout engine when a page needs a family or a character that the
// packaged fonts do not have. Listing reads only the headers and name tables of
// each file; a file is read whole the first time text needs it.
package sysfont

import (
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onerender"
)

// Bounds on what listing reads, so a damaged or hostile font folder costs a
// bounded amount of work.
const (
	maxFiles      = 20000
	maxDepth      = 8
	maxTables     = 128
	maxFaces      = 64
	maxNameTable  = 1 << 20
	maxFontFile   = 512 << 20
	maxCandidates = 24 // faces whose character map is read for one character
)

type face struct {
	path        string
	index       int
	family      string // as the font names it (typographic when present)
	legacy      string
	weight      int
	italic      bool
	ranges      [4]uint32 // OS/2 ulUnicodeRange1..4
	hasOutlines bool
}

// Provider is the installed fonts of a machine. It is safe for concurrent use.
type Provider struct {
	dirs []string

	once  sync.Once
	faces []face
	byKey map[string][]int

	mu     sync.Mutex
	data   map[string][]byte
	parsed map[string]*onefont.Face
	given  map[string]bool // family keys handed to the engine
}

// New returns a provider over the given folders, or over the platform's font
// folders when none are given. Nothing is read until it is first asked.
func New(dirs ...string) *Provider {
	if len(dirs) == 0 {
		dirs = platformDirs()
	}
	return &Provider{dirs: dirs, data: map[string][]byte{}, parsed: map[string]*onefont.Face{}, given: map[string]bool{}}
}

// Key folds a family name as CSS compares family names: ignoring case and
// surrounding space (CSS Fonts 4, 5.1).
func Key(name string) string {
	return strings.Map(unicode.ToLower, strings.TrimSpace(name))
}

// Installed reports whether a family of this name was handed out to the engine.
func (p *Provider) Installed(family string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.given[Key(family)]
}

// Families lists the installed family names.
func (p *Provider) Families() []string {
	p.list()
	seen := map[string]bool{}
	var out []string
	for _, f := range p.faces {
		if !seen[f.family] {
			seen[f.family] = true
			out = append(out, f.family)
		}
	}
	sort.Strings(out)
	return out
}

// Family implements onerender.SystemFonts.
func (p *Provider) Family(name string) [][]byte {
	var out [][]byte
	for _, f := range p.FamilyFiles(name) {
		out = append(out, f.Data)
	}
	return out
}

// FamilyFiles implements onerender.SystemFontFiles: the upright and italic
// faces of the family in their regular and bold weights, or whatever it has.
func (p *Provider) FamilyFiles(name string) []onerender.SystemFontFile {
	p.list()
	idx := p.byKey[Key(name)]
	if len(idx) == 0 {
		return nil
	}
	var out []onerender.SystemFontFile
	for _, style := range []struct {
		weight int
		italic bool
	}{{400, false}, {700, false}, {400, true}, {700, true}} {
		best := p.closest(idx, style.weight, style.italic)
		if best < 0 {
			continue
		}
		f := p.faces[best]
		dup := false
		for _, o := range out {
			if o.FaceIndex == f.index && len(o.Data) > 0 && &o.Data[0] == &p.read(f.path)[0] {
				dup = true
			}
		}
		if d := p.read(f.path); d != nil && !dup {
			out = append(out, onerender.SystemFontFile{Data: d, FaceIndex: f.index})
			p.give(f)
		}
	}
	return out
}

func (p *Provider) give(f face) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.given[Key(f.family)] = true
	p.given[Key(f.legacy)] = true
}

// closest returns the face of the wanted slant whose weight is nearest.
func (p *Provider) closest(idx []int, weight int, italic bool) int {
	best, score := -1, 1<<30
	for _, i := range idx {
		f := p.faces[i]
		s := f.weight - weight
		if s < 0 {
			s = -s
		}
		if f.italic != italic {
			s += 10000
		}
		if s < score {
			best, score = i, s
		}
	}
	return best
}

func (p *Provider) read(path string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if d, ok := p.data[path]; ok {
		return d
	}
	var d []byte
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() && st.Size() > 0 && st.Size() <= maxFontFile {
		d, _ = os.ReadFile(path)
	}
	p.data[path] = d
	return d
}

// covers reads the face's character map.
func (p *Provider) covers(f face, r rune) bool {
	d := p.read(f.path)
	if d == nil {
		return false
	}
	key := f.path + "#" + strconv.Itoa(f.index)
	p.mu.Lock()
	pf, ok := p.parsed[key]
	p.mu.Unlock()
	if !ok {
		pf, _ = onefont.Parse(d, onefont.WithFace(f.index), onefont.WithMaxFileSize(maxFontFile))
		p.mu.Lock()
		p.parsed[key] = pf
		p.mu.Unlock()
	}
	return pf != nil && pf.GlyphIndex(r) != 0
}

// Fallback implements onerender.SystemFonts.
func (p *Provider) Fallback(r rune) []byte { return p.FallbackFor(r, "").Data }

// FallbackFor implements onerender.LanguageFallback: the families the
// platform prefers for the character's script and language, then any installed
// face that has it, regular upright faces first.
func (p *Provider) FallbackFor(r rune, lang string) onerender.SystemFontFile {
	p.list()
	for _, name := range preferred(runtime.GOOS, r, lang) {
		if i := p.closest(p.byKey[Key(name)], 400, false); i >= 0 && p.covers(p.faces[i], r) {
			p.give(p.faces[i])
			return onerender.SystemFontFile{Data: p.read(p.faces[i].path), FaceIndex: p.faces[i].index}
		}
	}
	bit := rangeBit(r)
	tried := 0
	for _, pass := range []bool{true, false} {
		for _, f := range p.faces {
			regular := !f.italic && f.weight >= 350 && f.weight <= 500
			claims := bit < 0 || f.ranges[bit/32]&(1<<(bit%32)) != 0
			if !claims || regular != pass || !f.hasOutlines && bit >= 0 {
				continue
			}
			if tried++; tried > maxCandidates {
				return onerender.SystemFontFile{}
			}
			if p.covers(f, r) {
				p.give(f)
				return onerender.SystemFontFile{Data: p.read(f.path), FaceIndex: f.index}
			}
		}
	}
	return onerender.SystemFontFile{}
}

// ColorEmojiFace implements onerender.ColorEmojiFont.
func (p *Provider) ColorEmojiFace() onerender.SystemFontFile {
	p.list()
	for _, name := range []string{"Noto Color Emoji", "Segoe UI Emoji", "Apple Color Emoji"} {
		if i := p.closest(p.byKey[Key(name)], 400, false); i >= 0 {
			if d := p.read(p.faces[i].path); d != nil {
				p.give(p.faces[i])
				return onerender.SystemFontFile{Data: d, FaceIndex: p.faces[i].index}
			}
		}
	}
	return onerender.SystemFontFile{}
}

func (p *Provider) list() {
	p.once.Do(func() {
		seen := map[string]bool{}
		files := 0
		for _, dir := range p.dirs {
			root := filepath.Clean(dir)
			_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					rel, err := filepath.Rel(root, path)
					if err == nil && strings.Count(rel, string(filepath.Separator)) >= maxDepth {
						return filepath.SkipDir
					}
					return nil
				}
				switch strings.ToLower(filepath.Ext(path)) {
				case ".ttf", ".otf", ".ttc", ".otc":
				default:
					return nil
				}
				if seen[path] {
					return nil
				}
				seen[path] = true
				if files++; files > maxFiles {
					return filepath.SkipAll
				}
				f, err := os.Open(path)
				if err != nil {
					return nil
				}
				defer f.Close()
				for _, fc := range readFaces(f) {
					fc.path = path
					p.faces = append(p.faces, fc)
				}
				return nil
			})
		}
		sort.SliceStable(p.faces, func(i, j int) bool { return p.faces[i].path < p.faces[j].path })
		p.byKey = map[string][]int{}
		for i, f := range p.faces {
			k := Key(f.family)
			p.byKey[k] = append(p.byKey[k], i)
			if l := Key(f.legacy); l != k && l != "" {
				p.byKey[l] = append(p.byKey[l], i)
			}
		}
	})
}

// readFaces lists the faces of a font file or collection (OpenType, "Font
// file" and "TTC header"). Anything out of bounds drops the face.
func readFaces(r io.ReaderAt) []face {
	var head [12]byte
	if _, err := r.ReadAt(head[:], 0); err != nil {
		return nil
	}
	offsets := []int64{0}
	if string(head[:4]) == "ttcf" {
		n := int(binary.BigEndian.Uint32(head[8:]))
		if n <= 0 {
			return nil
		}
		n = min(n, maxFaces)
		buf := make([]byte, 4*n)
		if _, err := r.ReadAt(buf, 12); err != nil {
			return nil
		}
		offsets = offsets[:0]
		for i := range n {
			offsets = append(offsets, int64(binary.BigEndian.Uint32(buf[4*i:])))
		}
	}
	var out []face
	for i, off := range offsets {
		if f, ok := readFace(r, off); ok {
			f.index = i
			out = append(out, f)
		}
	}
	return out
}

func readFace(r io.ReaderAt, off int64) (face, bool) {
	var head [12]byte
	if _, err := r.ReadAt(head[:], off); err != nil {
		return face{}, false
	}
	switch string(head[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return face{}, false
	}
	n := int(binary.BigEndian.Uint16(head[4:]))
	if n == 0 || n > maxTables {
		return face{}, false
	}
	dir := make([]byte, 16*n)
	if _, err := r.ReadAt(dir, off+12); err != nil {
		return face{}, false
	}
	table := func(tag string, limit int) []byte {
		for i := 0; i < n; i++ {
			e := dir[16*i:]
			if string(e[:4]) != tag {
				continue
			}
			size := int(binary.BigEndian.Uint32(e[12:]))
			if size <= 0 || size > limit {
				return nil
			}
			b := make([]byte, size)
			if _, err := r.ReadAt(b, int64(binary.BigEndian.Uint32(e[8:]))); err != nil {
				return nil
			}
			return b
		}
		return nil
	}
	has := func(tag string) bool {
		for i := 0; i < n; i++ {
			if string(dir[16*i:16*i+4]) == tag {
				return true
			}
		}
		return false
	}
	names := nameStrings(table("name", maxNameTable))
	f := face{family: names[16], legacy: names[1], weight: 400, hasOutlines: has("glyf") || has("CFF ") || has("CFF2")}
	if f.family == "" {
		f.family = f.legacy
	}
	if f.family == "" {
		return face{}, false
	}
	if os2 := table("OS/2", 4096); len(os2) >= 64 {
		f.weight = int(binary.BigEndian.Uint16(os2[4:]))
		for i := range f.ranges {
			f.ranges[i] = binary.BigEndian.Uint32(os2[42+4*i:])
		}
		f.italic = binary.BigEndian.Uint16(os2[62:])&1 != 0
	}
	return f, true
}

// nameStrings returns the family names (IDs 1 and 16) of a name table,
// preferring US English Windows records (OpenType, "name").
func nameStrings(b []byte) map[int]string {
	out := map[int]string{}
	rank := map[int]int{}
	if len(b) < 6 {
		return out
	}
	count := int(binary.BigEndian.Uint16(b[2:]))
	storage := int(binary.BigEndian.Uint16(b[4:]))
	for i := 0; i < count; i++ {
		at := 6 + 12*i
		if at+12 > len(b) {
			break
		}
		rec := b[at:]
		platform := binary.BigEndian.Uint16(rec)
		lang := binary.BigEndian.Uint16(rec[4:])
		id := int(binary.BigEndian.Uint16(rec[6:]))
		if id != 1 && id != 16 {
			continue
		}
		length := int(binary.BigEndian.Uint16(rec[8:]))
		start := storage + int(binary.BigEndian.Uint16(rec[10:]))
		if length > 512 || start+length > len(b) {
			continue
		}
		s, score := "", 0
		switch platform {
		case 0, 3:
			u := make([]uint16, length/2)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(b[start+2*j:])
			}
			s, score = string(utf16.Decode(u)), 2
			if platform == 3 && lang == 0x409 {
				score = 3
			}
		case 1:
			s, score = string(b[start:start+length]), 1
		}
		if s != "" && score > rank[id] {
			out[id], rank[id] = s, score
		}
	}
	return out
}
