package pack

// brotliStore returns data as a Brotli stream (RFC 7932) of uncompressed
// meta-blocks. Every Brotli decoder reads it; it is not smaller than the
// input. The standard library has no Brotli encoder and the module takes no
// dependencies, so a site's .br files are valid and complete but only the
// .gz copies shrink it.
func brotliStore(data []byte) []byte {
	const maxBlock = 1 << 16 // 65536: one meta-block of MLEN-1 in 16 bits
	out := make([]byte, 0, len(data)+len(data)/maxBlock*4+8)
	var w bitWriter
	// Stream header, section 9.1: the single bit 0 is a 16-bit window.
	w.put(0, 1)
	for len(data) > 0 {
		n := min(len(data), maxBlock)
		// Meta-block header, section 9.2: ISLAST=0, MNIBBLES=4 (code 0),
		// MLEN-1 in 16 bits, ISUNCOMPRESSED=1, then padding to a byte.
		w.put(0, 1)
		w.put(0, 2)
		w.put(uint32(n-1), 16)
		w.put(1, 1)
		w.align()
		out = append(out, w.take()...)
		out = append(out, data[:n]...)
		data = data[n:]
	}
	// Last empty meta-block: ISLAST=1, ISLASTEMPTY=1.
	w.put(3, 2)
	w.align()
	return append(out, w.take()...)
}

// bitWriter packs bits least significant first, as Brotli does.
type bitWriter struct {
	buf   []byte
	acc   uint64
	nbits uint
}

func (w *bitWriter) put(v uint32, n uint) {
	w.acc |= uint64(v) << w.nbits
	w.nbits += n
	for w.nbits >= 8 {
		w.buf = append(w.buf, byte(w.acc))
		w.acc >>= 8
		w.nbits -= 8
	}
}

// align pads with zero bits to a byte boundary.
func (w *bitWriter) align() {
	if w.nbits > 0 {
		w.put(0, 8-w.nbits)
	}
}

func (w *bitWriter) take() []byte {
	b := w.buf
	w.buf = nil
	return b
}
