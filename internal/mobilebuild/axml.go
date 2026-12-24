package mobilebuild

import (
	"encoding/binary"
	"unicode/utf16"
)

// The compiled form of AndroidManifest.xml, as android/ResourceTypes.h (the
// Res_value, ResStringPool_header and ResXMLTree_ structures) declares it.

const androidNS = "http://schemas.android.com/apk/res/android"

// Value types of Res_value.
const (
	typeReference = 0x01
	typeString    = 0x03
	typeInt       = 0x10
	typeHex       = 0x11
	typeBool      = 0x12
)

type xmlAttr struct {
	name string
	// id is the android.R.attr constant; 0 for an attribute outside the
	// android namespace. Attributes of an element are given in increasing id
	// order, those without one last, as the platform's lookup expects.
	id    uint32
	typ   uint8
	value uint32
	text  string // the value of a typeString attribute
}

type xmlElement struct {
	name     string
	attrs    []xmlAttr
	children []xmlElement
}

func stringAttr(name string, id uint32, v string) xmlAttr {
	return xmlAttr{name: name, id: id, typ: typeString, text: v}
}

func boolAttr(name string, id uint32, v bool) xmlAttr {
	a := xmlAttr{name: name, id: id, typ: typeBool}
	if v {
		a.value = 0xffffffff
	}
	return a
}

type stringPool struct {
	strings []string
	index   map[string]uint32
}

func (p *stringPool) add(s string) uint32 {
	if i, ok := p.index[s]; ok {
		return i
	}
	i := uint32(len(p.strings))
	p.index[s] = i
	p.strings = append(p.strings, s)
	return i
}

// chunk is a ResChunk_header of type typ around body.
func chunk(typ, headerSize uint16, body []byte) []byte {
	le := binary.LittleEndian
	out := le.AppendUint16(le.AppendUint16(nil, typ), headerSize)
	out = le.AppendUint32(out, uint32(8+len(body)))
	return append(out, body...)
}

// binaryXML encodes the document with root element root.
func binaryXML(root xmlElement) []byte {
	le := binary.LittleEndian
	pool := &stringPool{index: map[string]uint32{}}

	// The names of attributes that have resource ids come first in the pool:
	// the resource map gives the id of each by position.
	var ids []uint32
	var mapNames func(e xmlElement)
	mapNames = func(e xmlElement) {
		for _, a := range e.attrs {
			if a.id != 0 {
				if _, ok := pool.index[a.name]; !ok {
					pool.add(a.name)
					ids = append(ids, a.id)
				}
			}
		}
		for _, c := range e.children {
			mapNames(c)
		}
	}
	mapNames(root)

	const none = 0xffffffff
	node := func(typ uint16, words ...uint32) []byte {
		b := le.AppendUint32(le.AppendUint32(nil, 1), none) // line number, no comment
		for _, w := range words {
			b = le.AppendUint32(b, w)
		}
		return chunk(typ, 16, b)
	}
	var element func(e xmlElement) []byte
	element = func(e xmlElement) []byte {
		b := le.AppendUint32(le.AppendUint32(nil, 1), none)
		b = le.AppendUint32(le.AppendUint32(b, none), pool.add(e.name))
		b = le.AppendUint16(le.AppendUint16(b, 20), 20) // attribute start and size
		b = le.AppendUint16(b, uint16(len(e.attrs)))
		b = append(b, 0, 0, 0, 0, 0, 0) // no id, class or style attribute
		for _, a := range e.attrs {
			ns := uint32(none)
			if a.id != 0 {
				ns = pool.add(androidNS)
			}
			b = le.AppendUint32(le.AppendUint32(b, ns), pool.add(a.name))
			raw, data := uint32(none), a.value
			if a.typ == typeString {
				raw = pool.add(a.text)
				data = raw
			}
			b = le.AppendUint32(b, raw)
			b = append(le.AppendUint16(b, 8), 0, a.typ)
			b = le.AppendUint32(b, data)
		}
		out := chunk(0x0102, 16, b)
		for _, c := range e.children {
			out = append(out, element(c)...)
		}
		return append(out, node(0x0103, none, pool.add(e.name))...)
	}
	prefix, uri := pool.add("android"), pool.add(androidNS)
	body := node(0x0100, prefix, uri)
	body = append(body, element(root)...)
	body = append(body, node(0x0101, prefix, uri)...)

	// The string pool, in UTF-16.
	var offsets, data []byte
	for _, s := range pool.strings {
		offsets = le.AppendUint32(offsets, uint32(len(data)))
		u := utf16.Encode([]rune(s))
		data = le.AppendUint16(data, uint16(len(u)))
		for _, c := range u {
			data = le.AppendUint16(data, c)
		}
		data = le.AppendUint16(data, 0)
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	n := uint32(len(pool.strings))
	var sp []byte
	for _, w := range []uint32{n, 0, 0, 28 + 4*n, 0} { // strings, styles, flags, their starts
		sp = le.AppendUint32(sp, w)
	}
	sp = append(append(sp, offsets...), data...)

	var idBytes []byte
	for _, id := range ids {
		idBytes = le.AppendUint32(idBytes, id)
	}
	doc := chunk(0x0001, 28, sp)
	doc = append(doc, chunk(0x0180, 8, idBytes)...)
	return chunk(0x0003, 8, append(doc, body...))
}
