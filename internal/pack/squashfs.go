package pack

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"strings"
	"time"
)

// SquashFS 4.0 writer: the subset an AppDir needs. Directories, regular files
// and symbolic links; one owner (root); zlib-compressed data blocks; metadata
// stored uncompressed; no fragments, extended attributes or export table.
// The layout follows the SquashFS 4.0 binary format: superblock, data blocks,
// inode table, directory table, id table.

// SquashNode is a file, directory or symbolic link of an image under construction.
type SquashNode struct {
	Name     string
	Mode     uint16 // permission bits
	Data     []byte // regular file content
	Link     string // symbolic link target
	Dir      bool
	Children []*SquashNode
}

// SquashDir returns an empty directory node.
func SquashDir(name string, mode uint16) *SquashNode {
	return &SquashNode{Name: name, Mode: mode, Dir: true}
}

// Add puts n at path (slash separated, relative to the receiver), creating
// missing directories with mode 0755.
func (d *SquashNode) Add(path string, n *SquashNode) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	cur := d
	for _, p := range parts[:len(parts)-1] {
		var next *SquashNode
		for _, c := range cur.Children {
			if c.Name == p && c.Dir {
				next = c
			}
		}
		if next == nil {
			next = SquashDir(p, 0o755)
			cur.Children = append(cur.Children, next)
		}
		cur = next
	}
	n.Name = parts[len(parts)-1]
	cur.Children = append(cur.Children, n)
}

const (
	sqMagic     = 0x73717368
	sqBlockLog  = 17
	sqBlockSize = 1 << sqBlockLog
	sqMetaSize  = 8192
	sqNoFrag    = 0xFFFFFFFF
)

type sqInode struct {
	n      *SquashNode
	num    uint32
	parent *sqInode
	kids   []*sqInode
	typ    uint16 // basic inode type
	pos    int    // offset in the uncompressed inode stream
	size   int    // serialised size
	// files
	start  uint32
	blocks []uint32
	// directories
	dirPos  int // offset in the uncompressed directory stream
	listLen int
}

// WriteSquashFS writes root (a directory) as a SquashFS image.
func WriteSquashFS(w io.Writer, root *SquashNode, mtime time.Time) error {
	if !root.Dir {
		return errors.New("squashfs: the root must be a directory")
	}
	var all []*sqInode
	var build func(n *SquashNode, parent *sqInode) (*sqInode, error)
	build = func(n *SquashNode, parent *sqInode) (*sqInode, error) {
		in := &sqInode{n: n, parent: parent}
		switch {
		case n.Dir:
			in.typ = 1
		case n.Link != "":
			in.typ = 3
		default:
			in.typ = 2
		}
		all = append(all, in)
		if n.Dir {
			kids := append([]*SquashNode(nil), n.Children...)
			sort.Slice(kids, func(i, j int) bool { return kids[i].Name < kids[j].Name })
			for i := 1; i < len(kids); i++ {
				if kids[i].Name == kids[i-1].Name {
					return nil, errors.New("squashfs: duplicate name " + kids[i].Name)
				}
			}
			for _, k := range kids {
				if k.Name == "" || strings.ContainsAny(k.Name, "/\x00") || len(k.Name) > 255 {
					return nil, errors.New("squashfs: invalid name " + k.Name)
				}
				c, err := build(k, in)
				if err != nil {
					return nil, err
				}
				in.kids = append(in.kids, c)
			}
		}
		return in, nil
	}
	rootIn, err := build(root, nil)
	if err != nil {
		return err
	}
	// Directory inodes come after their children, as mksquashfs numbers them;
	// numbers start at 1.
	var number func(in *sqInode)
	next := uint32(1)
	number = func(in *sqInode) {
		for _, k := range in.kids {
			number(k)
		}
		in.num = next
		next++
	}
	number(rootIn)

	var out bytes.Buffer
	out.Write(make([]byte, 96)) // superblock, filled in last

	// Data blocks.
	for _, in := range all {
		if in.typ != 2 {
			continue
		}
		in.start = uint32(out.Len())
		d := in.n.Data
		for len(d) > 0 {
			n := min(len(d), sqBlockSize)
			blk := d[:n]
			d = d[n:]
			var z bytes.Buffer
			zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
			zw.Write(blk)
			zw.Close()
			if z.Len() < len(blk) {
				in.blocks = append(in.blocks, uint32(z.Len()))
				out.Write(z.Bytes())
			} else {
				in.blocks = append(in.blocks, uint32(len(blk))|1<<24)
				out.Write(blk)
			}
		}
		if out.Len() > 1<<31 {
			return errors.New("squashfs: image larger than 2 GiB")
		}
	}

	// Inode sizes and positions (inodes are serialised in the same order).
	pos := 0
	for _, in := range all {
		switch in.typ {
		case 1:
			in.size = 16 + 16
		case 2:
			in.size = 16 + 16 + 4*len(in.blocks)
		case 3:
			in.size = 16 + 8 + len(in.n.Link)
		}
		in.pos = pos
		pos += in.size
	}
	inodeRef := func(in *sqInode) (block, off int) {
		return (in.pos / sqMetaSize) * (sqMetaSize + 2), in.pos % sqMetaSize
	}

	// Directory listings.
	var dirs bytes.Buffer
	for _, in := range all {
		if in.typ != 1 {
			continue
		}
		in.dirPos = dirs.Len()
		start := dirs.Len()
		for i := 0; i < len(in.kids); {
			blk0, _ := inodeRef(in.kids[i])
			j := i
			for j < len(in.kids) && j-i < 256 {
				if b, _ := inodeRef(in.kids[j]); b != blk0 {
					break
				}
				j++
			}
			base := in.kids[i].num
			binary.Write(&dirs, binary.LittleEndian, uint32(j-i-1))
			binary.Write(&dirs, binary.LittleEndian, uint32(blk0))
			binary.Write(&dirs, binary.LittleEndian, base)
			for _, k := range in.kids[i:j] {
				_, off := inodeRef(k)
				binary.Write(&dirs, binary.LittleEndian, uint16(off))
				binary.Write(&dirs, binary.LittleEndian, int16(int64(k.num)-int64(base)))
				binary.Write(&dirs, binary.LittleEndian, k.typ)
				binary.Write(&dirs, binary.LittleEndian, uint16(len(k.n.Name)-1))
				dirs.WriteString(k.n.Name)
			}
			i = j
		}
		in.listLen = dirs.Len() - start
	}
	dirRef := func(in *sqInode) (block, off int) {
		return (in.dirPos / sqMetaSize) * (sqMetaSize + 2), in.dirPos % sqMetaSize
	}

	// Inode table.
	var inodes bytes.Buffer
	le := binary.LittleEndian
	mt := uint32(mtime.Unix())
	for _, in := range all {
		mode := in.n.Mode
		if mode == 0 {
			mode = 0o644
		}
		binary.Write(&inodes, le, in.typ)
		binary.Write(&inodes, le, mode)
		binary.Write(&inodes, le, uint16(0)) // uid index
		binary.Write(&inodes, le, uint16(0)) // gid index
		binary.Write(&inodes, le, mt)
		binary.Write(&inodes, le, in.num)
		switch in.typ {
		case 1:
			b, off := dirRef(in)
			parent := next // the root's parent is a number past the last, as mksquashfs does
			if in.parent != nil {
				parent = in.parent.num
			}
			nlink := uint32(2 + len(in.kids))
			binary.Write(&inodes, le, uint32(b))
			binary.Write(&inodes, le, nlink)
			binary.Write(&inodes, le, uint16(in.listLen+3))
			binary.Write(&inodes, le, uint16(off))
			binary.Write(&inodes, le, parent)
		case 2:
			if len(in.n.Data) > 1<<32-1 {
				return errors.New("squashfs: file larger than 4 GiB")
			}
			binary.Write(&inodes, le, in.start)
			binary.Write(&inodes, le, uint32(sqNoFrag))
			binary.Write(&inodes, le, uint32(0))
			binary.Write(&inodes, le, uint32(len(in.n.Data)))
			for _, b := range in.blocks {
				binary.Write(&inodes, le, b)
			}
		case 3:
			binary.Write(&inodes, le, uint32(1))
			binary.Write(&inodes, le, uint32(len(in.n.Link)))
			inodes.WriteString(in.n.Link)
		}
	}
	if inodes.Len() != pos {
		return errors.New("squashfs: inode size mismatch")
	}

	metadata := func(b []byte) []byte {
		var o bytes.Buffer
		for len(b) > 0 {
			n := min(len(b), sqMetaSize)
			binary.Write(&o, le, uint16(n)|0x8000) // bit 15: stored uncompressed
			o.Write(b[:n])
			b = b[n:]
		}
		return o.Bytes()
	}
	inodeStart := out.Len()
	out.Write(metadata(inodes.Bytes()))
	dirStart := out.Len()
	out.Write(metadata(dirs.Bytes()))
	idMeta := out.Len()
	out.Write(metadata([]byte{0, 0, 0, 0}))
	idStart := out.Len()
	binary.Write(&out, le, uint64(idMeta))
	used := out.Len()
	for out.Len()%4096 != 0 {
		out.WriteByte(0)
	}

	rb, ro := inodeRef(rootIn)
	sb := new(bytes.Buffer)
	const (
		uncompressedInodes = 0x1
		uncompressedFrags  = 0x8
		noFragments        = 0x10
		noXattrs           = 0x200
		uncompressedIDs    = 0x800
	)
	for _, v := range []any{
		uint32(sqMagic), uint32(len(all)), mt, uint32(sqBlockSize), uint32(0), uint16(1), uint16(sqBlockLog),
		uint16(uncompressedInodes | uncompressedFrags | noFragments | noXattrs | uncompressedIDs), uint16(1), uint16(4), uint16(0),
		uint64(rb)<<16 | uint64(ro), uint64(used), uint64(idStart), ^uint64(0), uint64(inodeStart), uint64(dirStart), ^uint64(0), ^uint64(0),
	} {
		binary.Write(sb, le, v)
	}
	img := out.Bytes()
	copy(img, sb.Bytes())
	_, err = w.Write(img)
	return err
}
